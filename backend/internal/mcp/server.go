package mcp

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/kleveres/NotebyNote/backend/internal/core"
	moderationservice "github.com/kleveres/NotebyNote/backend/internal/service/moderation"
)

// systemModerator — технический актор, от имени которого работает MCP-сервер.
// MCP-сервер работает поверх moderation-service с правами модератора.
var systemModerator = core.User{ID: 0, Nickname: "mcp-agent", Role: core.RoleModerator}

// NewServer создаёт MCP-сервер с инструментами модерации.
func NewServer(mod *moderationservice.Service) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{
		Name:        "notebynote-moderation",
		Title:       "NoteByNote AI Moderation",
		Description: "Инструменты ИИ-модерации публичных заметок NoteByNote",
		Version:     "1.0.0",
	}, nil)

	registerListUnverified(s, mod)
	registerVerify(s, mod)
	registerBlock(s, mod)
	registerUnblock(s, mod)
	registerBan(s, mod)

	return s
}

// errorResult формирует ошибочный ответ инструмента.
func errorResult(err error) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}},
	}
}

// --- list_unverified_notes(limit) ---

type listInput struct {
	Limit int `json:"limit,omitempty" jsonschema:"максимум 20, по умолчанию 10"`
}

type noteItem struct {
	ID          int64   `json:"id"`
	AuthorID    int64   `json:"authorId"`
	Title       string  `json:"title"`
	Content     string  `json:"content"`
	Status      string  `json:"status"`
	BlockReason *string `json:"blockReason,omitempty"`
}

type listOutput struct {
	Notes []noteItem `json:"notes"`
	Total int64      `json:"total"`
}

func registerListUnverified(s *mcp.Server, mod *moderationservice.Service) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_unverified_notes",
		Description: "Получить порцию непроверенных публичных заметок (shared, is_verified=false). По умолчанию 10, максимум 20.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listInput) (*mcp.CallToolResult, listOutput, error) {
		limit := in.Limit
		if limit <= 0 {
			limit = 10
		}
		if limit > 20 {
			limit = 20
		}
		verified := false
		notes, total, err := mod.ListNotes(ctx, systemModerator, &verified, limit, 0)
		if err != nil {
			return errorResult(err), listOutput{}, nil
		}
		// Модели отдаём только реально непроверенные публичные заметки (shared).
		// Заблокированные (blocked) уже решены и в очередь ИИ-модерации не входят.
		items := make([]noteItem, 0, len(notes))
		for _, n := range notes {
			if n.Status != core.StatusShared {
				continue
			}
			items = append(items, noteItem{
				ID: n.ID, AuthorID: n.AuthorID, Title: n.Title,
				Content: n.Content, Status: n.Status, BlockReason: n.BlockReason,
			})
		}
		_ = total
		return nil, listOutput{Notes: items, Total: int64(len(items))}, nil
	})
}

// --- verify_note(note_id) ---

type noteIDInput struct {
	NoteID int64 `json:"note_id" jsonschema:"идентификатор заметки"`
}

type actionOutput struct {
	OK     bool   `json:"ok"`
	NoteID int64  `json:"noteId"`
	Status string `json:"status"`
}

func registerVerify(s *mcp.Server, mod *moderationservice.Service) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "verify_note",
		Description: "Отметить shared-заметку как проверенную и безопасную (is_verified=true).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in noteIDInput) (*mcp.CallToolResult, actionOutput, error) {
		note, err := mod.Verify(ctx, systemModerator, in.NoteID)
		if err != nil {
			return errorResult(err), actionOutput{}, nil
		}
		return nil, actionOutput{OK: true, NoteID: note.ID, Status: note.Status}, nil
	})
}

// --- block_note(note_id, reason) ---

type blockInput struct {
	NoteID int64  `json:"note_id" jsonschema:"идентификатор заметки"`
	Reason string `json:"reason" jsonschema:"причина блокировки"`
}

func registerBlock(s *mcp.Server, mod *moderationservice.Service) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "block_note",
		Description: "Заблокировать shared-заметку-нарушителя с указанием причины и начислением страйка автору.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in blockInput) (*mcp.CallToolResult, actionOutput, error) {
		note, err := mod.Block(ctx, systemModerator, in.NoteID, in.Reason)
		if err != nil {
			return errorResult(err), actionOutput{}, nil
		}
		return nil, actionOutput{OK: true, NoteID: note.ID, Status: note.Status}, nil
	})
}

// --- unblock_note(note_id) ---

func registerUnblock(s *mcp.Server, mod *moderationservice.Service) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "unblock_note",
		Description: "Снять блокировку с заметки, вернуть в shared, установить is_verified=true и списать страйк.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in noteIDInput) (*mcp.CallToolResult, actionOutput, error) {
		note, err := mod.Unblock(ctx, systemModerator, in.NoteID)
		if err != nil {
			return errorResult(err), actionOutput{}, nil
		}
		return nil, actionOutput{OK: true, NoteID: note.ID, Status: note.Status}, nil
	})
}

// --- ban_user(user_id) ---

type banInput struct {
	UserID int64 `json:"user_id" jsonschema:"идентификатор пользователя"`
}

type userOutput struct {
	OK       bool  `json:"ok"`
	UserID   int64 `json:"userId"`
	IsBanned bool  `json:"isBanned"`
}

func registerBan(s *mcp.Server, mod *moderationservice.Service) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ban_user",
		Description: "Заблокировать учётную запись злостного нарушителя (is_banned=true).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in banInput) (*mcp.CallToolResult, userOutput, error) {
		u, err := mod.SetBanned(ctx, systemModerator, in.UserID, true)
		if err != nil {
			return errorResult(err), userOutput{}, nil
		}
		return nil, userOutput{OK: true, UserID: u.ID, IsBanned: u.IsBanned}, nil
	})
}
