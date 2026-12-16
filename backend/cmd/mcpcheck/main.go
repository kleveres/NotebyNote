// Command mcpcheck — маленький отладочный клиент к MCP-серверу NoteByNote.
//
// Подключается к MCP-серверу (StreamableHTTP), печатает список инструментов
// и по умолчанию вызывает list_unverified_notes (read-only).
//
// Использование:
//   MCP_ADDR=127.0.0.1:8082 go run ./cmd/mcpcheck
//   go run ./cmd/mcpcheck -call verify_note -args '{"note_id":1}'
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func main() {
	addr := os.Getenv("MCP_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8082"
	}
	endpoint := "http://" + addr

	callName := flag.String("call", "list_unverified_notes", "имя инструмента для вызова (пусто — только список)")
	callArgs := flag.String("args", `{"limit":5}`, "JSON-аргументы для -call")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	client := mcp.NewClient(&mcp.Implementation{Name: "mcpcheck", Version: "1.0.0"}, nil)
	transport := &mcp.StreamableClientTransport{Endpoint: endpoint}

	fmt.Printf("Connecting to MCP at %s ...\n", endpoint)
	session, err := client.Connect(ctx, transport, nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "connect failed: %v\n", err)
		os.Exit(1)
	}
	defer session.Close()

	// 1) Список инструментов.
	tools, err := session.ListTools(ctx, &mcp.ListToolsParams{})
	if err != nil {
		fmt.Fprintf(os.Stderr, "ListTools failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("\nTools (%d):\n", len(tools.Tools))
	for _, t := range tools.Tools {
		fmt.Printf("  - %s — %s\n", t.Name, t.Description)
	}

	if *callName == "" {
		return
	}

	// 2) Вызов инструмента.
	var args map[string]any
	if *callArgs != "" {
		if err := json.Unmarshal([]byte(*callArgs), &args); err != nil {
			fmt.Fprintf(os.Stderr, "bad -args JSON: %v\n", err)
			os.Exit(1)
		}
	}

	res, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      *callName,
		Arguments: args,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "CallTool(%s) failed: %v\n", *callName, err)
		os.Exit(1)
	}

	fmt.Printf("\nCallTool(%s) result (isError=%v):\n", *callName, res.IsError)
	for _, c := range res.Content {
		switch v := c.(type) {
		case *mcp.TextContent:
			fmt.Println(v.Text)
		default:
			fmt.Printf("%+v\n", v)
		}
	}
}