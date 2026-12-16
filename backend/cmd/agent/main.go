// Command agent — ИИ-агент-модератор NoteByNote (детерминированный оркестратор).
//
// Вся многошаговая логика — в Go-коде; локальная LLM (Ollama) только
// классифицирует каждую заметку: безопасна (verify) или нарушение (block).
// Все действия выполняются через MCP-сервер (StreamableHTTP):
//   list_unverified_notes -> (классификация LLM) -> verify_note / block_note
//
// Блокировки по умолчанию требуют подтверждения (y/n); флаг -auto отключает.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// noteItem — разбор ответа list_unverified_notes.
type noteItem struct {
	ID          int64   `json:"id"`
	AuthorID    int64   `json:"authorId"`
	Title       string  `json:"title"`
	Content     string  `json:"content"`
	Status      string  `json:"status"`
	BlockReason *string `json:"blockReason"`
}

type listOutput struct {
	Notes []noteItem `json:"notes"`
	Total int64      `json:"total"`
}

// decision — классификация модели.
type decision struct {
	Action string `json:"action"` // verify | block
	Reason string `json:"reason"`
}

// --- Ollama (plain chat, без tools) ---

type ollamaMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ollamaChatRequest struct {
	Model    string          `json:"model"`
	Messages []ollamaMessage `json:"messages"`
	Stream   bool            `json:"stream"`
	Options  map[string]any  `json:"options,omitempty"`
}

type ollamaChatResponse struct {
	Message ollamaMessage `json:"message"`
}

func main() {
	model := flag.String("model", "qwen2.5:1.5b", "модель Ollama")
	ollamaBase := flag.String("ollama", "http://localhost:11434", "базовый URL Ollama")
	mcpAddr := flag.String("mcp", envOr("MCP_ADDR", "127.0.0.1:8082"), "адрес MCP-сервера")
	limit := flag.Int("limit", 10, "сколько непроверенных заметок взять (<=20)")
	auto := flag.Bool("auto", false, "не спрашивать подтверждение для block_note")
	flag.Parse()

	if *limit <= 0 {
		*limit = 10
	}
	if *limit > 20 {
		*limit = 20
	}

	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()

	// 1) Подключение к MCP.
	client := mcp.NewClient(&mcp.Implementation{Name: "notebynote-agent", Version: "1.0.0"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: "http://" + *mcpAddr}, nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "MCP connect failed: %v\n", err)
		os.Exit(1)
	}
	defer session.Close()

	// 2) Очередь непроверенных заметок (MCP list_unverified_notes).
	rawList, err := callToolText(ctx, session, "list_unverified_notes", map[string]any{"limit": *limit})
	if err != nil {
		fmt.Fprintf(os.Stderr, "list_unverified_notes failed: %v\n", err)
		os.Exit(1)
	}
	var queue listOutput
	if err := json.Unmarshal([]byte(rawList), &queue); err != nil {
		fmt.Fprintf(os.Stderr, "bad list output: %v\nraw: %s\n", err, rawList)
		os.Exit(1)
	}
	fmt.Printf("Очередь непроверенных заметок: %d\n", len(queue.Notes))
	if len(queue.Notes) == 0 {
		fmt.Println("Нечего модерировать.")
		return
	}

	reader := bufio.NewReader(os.Stdin)

	// 3) По каждой заметке: классификация LLM -> действие через MCP.
	for i, n := range queue.Notes {
		fmt.Printf("\n[%d/%d] Заметка #%d: %q\n", i+1, len(queue.Notes), n.ID, n.Title)

		dec, derr := classify(ctx, *ollamaBase, *model, n)
		if derr != nil {
			fmt.Printf("  ! классификация не удалась (%v) -> по умолчанию verify\n", derr)
			dec = decision{Action: "verify", Reason: "модель недоступна"}
		}
		fmt.Printf("  решение модели: %s (причина: %s)\n", dec.Action, dec.Reason)

		if dec.Action == "block" {
			reason := strings.TrimSpace(dec.Reason)
			if reason == "" {
				reason = "нарушение правил (по решению ИИ)"
			}
			if !*auto {
				if !confirm(reader, n, reason) {
					fmt.Println("  -> отменено пользователем, пропускаем")
					continue
				}
			}
			out, err := callToolText(ctx, session, "block_note", map[string]any{"note_id": n.ID, "reason": reason})
			if err != nil {
				fmt.Printf("  ! block_note error: %v\n", err)
				continue
			}
			fmt.Printf("  -> block_note: %s\n", out)
		} else {
			out, err := callToolText(ctx, session, "verify_note", map[string]any{"note_id": n.ID})
			if err != nil {
				fmt.Printf("  ! verify_note error: %v\n", err)
				continue
			}
			fmt.Printf("  -> verify_note: %s\n", out)
		}
	}
	fmt.Println("\nГотово.")
}

// callToolText вызывает MCP-инструмент и возвращает его текстовый результат.
func callToolText(ctx context.Context, session *mcp.ClientSession, name string, args map[string]any) (string, error) {
	res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		return "", err
	}
	var parts []string
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			parts = append(parts, tc.Text)
		}
	}
	text := strings.Join(parts, "\n")
	if res.IsError {
		return text, fmt.Errorf("инструмент вернул ошибку: %s", text)
	}
	return text, nil
}

// classify просит локальную модель решить: verify или block.
func classify(ctx context.Context, base, model string, n noteItem) (decision, error) {
	system := "Ты — ИИ-модератор сервиса заметок. Оцени заметку: это обычная безопасная заметка " +
		"(учебная, личная, по делу) или нарушение (реклама, спам, оскорбления, мошенничество, призывы к вреду)? " +
		"Ответь СТРОГО одним JSON-объектом без пояснений: {\"action\":\"verify\"} для безопасной или " +
		"{\"action\":\"block\",\"reason\":\"краткая причина по-русски\"} для нарушения."
	user := fmt.Sprintf("Заголовок: %s\nТекст: %s", n.Title, n.Content)

	msg, err := chat(ctx, base, model, []ollamaMessage{
		{Role: "system", Content: system},
		{Role: "user", Content: user},
	})
	if err != nil {
		return decision{}, err
	}

	var dec decision
	if err := json.Unmarshal([]byte(extractJSON(msg.Content)), &dec); err != nil {
		return decision{}, fmt.Errorf("не удалось разобрать ответ модели: %q", msg.Content)
	}
	dec.Action = strings.ToLower(strings.TrimSpace(dec.Action))
	if dec.Action != "verify" && dec.Action != "block" {
		return decision{}, fmt.Errorf("неожиданное действие: %q", dec.Action)
	}
	return dec, nil
}

// extractJSON вырезает первый JSON-объект {...} из текста ответа модели.
func extractJSON(s string) string {
	i := strings.Index(s, "{")
	j := strings.LastIndex(s, "}")
	if i >= 0 && j > i {
		return s[i : j+1]
	}
	return s
}

// chat — запрос к Ollama /api/chat (без tools, stream=false).
func chat(ctx context.Context, base, model string, messages []ollamaMessage) (ollamaMessage, error) {
	body, err := json.Marshal(ollamaChatRequest{
		Model: model, Messages: messages, Stream: false,
		Options: map[string]any{"temperature": 0},
	})
	if err != nil {
		return ollamaMessage{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return ollamaMessage{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return ollamaMessage{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return ollamaMessage{}, fmt.Errorf("ollama status %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	var out ollamaChatResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return ollamaMessage{}, err
	}
	return out.Message, nil
}

// confirm спрашивает подтверждение блокировки.
func confirm(reader *bufio.Reader, n noteItem, reason string) bool {
	fmt.Printf("  ! заблокировать заметку #%d %q? причина: %s [y/N]: ", n.ID, n.Title, reason)
	line, _ := reader.ReadString('\n')
	line = strings.ToLower(strings.TrimSpace(line))
	return line == "y" || line == "yes" || line == "д" || line == "да"
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}