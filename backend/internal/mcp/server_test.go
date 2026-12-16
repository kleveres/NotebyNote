package mcp_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	mcpmod "github.com/kleveres/NotebyNote/backend/internal/mcp"
	"github.com/kleveres/NotebyNote/backend/internal/core"
	"github.com/kleveres/NotebyNote/backend/internal/migrate"
	moderationservice "github.com/kleveres/NotebyNote/backend/internal/service/moderation"
	modstore "github.com/kleveres/NotebyNote/backend/internal/store/moderation"
	notestore "github.com/kleveres/NotebyNote/backend/internal/store/note"
	"github.com/kleveres/NotebyNote/backend/pkg/postgres"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type testEnv struct {
	pg     *postgres.Postgres
	notes  *notestore.Store
	server *mcp.Server
	ctx    context.Context
}

func setup(t *testing.T) *testEnv {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL")
	}
	ctx := context.Background()
	pg, err := postgres.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.Close() })
	if err := migrate.Up(ctx, pg.DB); err != nil {
		t.Fatal(err)
	}
	pg.DB.Exec("TRUNCATE users, folders, tags, notes, note_versions, note_collaborators, note_tags, sessions RESTART IDENTITY CASCADE")

	modSvc := moderationservice.New(modstore.New(pg.DB))
	srv := mcpmod.NewServer(modSvc)
	return &testEnv{pg: pg, notes: notestore.New(pg.DB), server: srv, ctx: ctx}
}

// connect открывает in-memory MCP-сессию клиента к серверу.
func (e *testEnv) connect(t *testing.T) *mcp.ClientSession {
	t.Helper()
	clientTransport, serverTransport := mcp.NewInMemoryTransports()

	serverCtx, serverCancel := context.WithCancel(e.ctx)
	t.Cleanup(serverCancel)
	go func() {
		_ = e.server.Run(serverCtx, serverTransport)
	}()

	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
	session, err := client.Connect(e.ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func (e *testEnv) mkUser(t *testing.T, nick string) core.User {
	t.Helper()
	u := core.User{Nickname: nick, Email: nick + "@example.com", PasswordHash: "x", Role: core.RoleUser, RegistrationIP: "127.0.0.1"}
	if err := e.pg.DB.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	return u
}

func (e *testEnv) sharedNote(t *testing.T, authorID int64, title string) core.Note {
	t.Helper()
	n := &core.Note{AuthorID: authorID, Title: title, Content: "content of " + title}
	if err := e.notes.Create(e.ctx, n, nil); err != nil {
		t.Fatal(err)
	}
	collab := e.mkUser(t, title+"-reader")
	if _, err := e.notes.AddCollaborator(e.ctx, n.ID, authorID, collab.ID, core.PermissionRead); err != nil {
		t.Fatal(err)
	}
	return *n
}

func (e *testEnv) privateNote(t *testing.T, authorID int64, title string) core.Note {
	t.Helper()
	n := &core.Note{AuthorID: authorID, Title: title, Content: "private content"}
	if err := e.notes.Create(e.ctx, n, nil); err != nil {
		t.Fatal(err)
	}
	return *n
}

// call вызывает MCP-инструмент и возвращает текст результата + флаг ошибки.
func call(t *testing.T, session *mcp.ClientSession, name string, args map[string]any) (string, bool) {
	t.Helper()
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("CallTool(%s) transport error: %v", name, err)
	}
	var parts []string
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			parts = append(parts, tc.Text)
		}
	}
	text := ""
	if len(parts) > 0 {
		text = parts[0]
	}
	return text, res.IsError
}

func TestListTools(t *testing.T) {
	e := setup(t)
	session := e.connect(t)

	res, err := session.ListTools(context.Background(), &mcp.ListToolsParams{})
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(res.Tools) != 5 {
		t.Fatalf("expected 5 tools, got %d", len(res.Tools))
	}
	want := map[string]bool{
		"list_unverified_notes": true, "verify_note": true, "block_note": true,
		"unblock_note": true, "ban_user": true,
	}
	for _, tool := range res.Tools {
		if !want[tool.Name] {
			t.Errorf("unexpected tool: %s", tool.Name)
		}
		delete(want, tool.Name)
	}
	if len(want) != 0 {
		t.Errorf("missing tools: %v", want)
	}
}

func TestListUnverifiedNotesOnlyShared(t *testing.T) {
	e := setup(t)
	session := e.connect(t)
	author := e.mkUser(t, "author")

	_ = e.privateNote(t, author.ID, "private1")
	shared := e.sharedNote(t, author.ID, "shared1")

	text, isErr := call(t, session, "list_unverified_notes", map[string]any{"limit": 10})
	if isErr {
		t.Fatalf("unexpected error: %s", text)
	}
	var out struct {
		Notes []struct {
			ID     int64  `json:"id"`
			Status string `json:"status"`
		} `json:"notes"`
		Total int64 `json:"total"`
	}
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatalf("bad json: %v (%s)", err, text)
	}
	// private не попадает, blocked не попадает -> только shared
	if len(out.Notes) != 1 || out.Notes[0].ID != shared.ID {
		t.Fatalf("expected only shared note %d, got %+v", shared.ID, out.Notes)
	}
	if out.Notes[0].Status != core.StatusShared {
		t.Fatalf("expected status shared, got %s", out.Notes[0].Status)
	}
}

func TestVerifyNote(t *testing.T) {
	e := setup(t)
	session := e.connect(t)
	author := e.mkUser(t, "author")
	n := e.sharedNote(t, author.ID, "n1")

	text, isErr := call(t, session, "verify_note", map[string]any{"note_id": n.ID})
	if isErr {
		t.Fatalf("verify_note error: %s", text)
	}

	var got core.Note
	e.pg.DB.First(&got, n.ID)
	if !got.IsVerified {
		t.Fatal("note must be verified")
	}
}

func TestBlockNoteAndEmptyReason(t *testing.T) {
	e := setup(t)
	session := e.connect(t)
	author := e.mkUser(t, "author")
	n := e.sharedNote(t, author.ID, "n1")

	// пустая причина -> ошибка валидации (isError=true)
	if _, isErr := call(t, session, "block_note", map[string]any{"note_id": n.ID, "reason": "  "}); !isErr {
		t.Fatal("expected validation error for empty reason")
	}

	// нормальная блокировка
	text, isErr := call(t, session, "block_note", map[string]any{"note_id": n.ID, "reason": "спам"})
	if isErr {
		t.Fatalf("block_note error: %s", text)
	}

	var got core.Note
	e.pg.DB.First(&got, n.ID)
	if got.Status != core.StatusBlocked || got.BlockReason == nil || *got.BlockReason != "спам" {
		t.Fatalf("unexpected note after block: %+v", got)
	}
	var u core.User
	e.pg.DB.First(&u, author.ID)
	if u.StrikesCount != 1 {
		t.Fatalf("expected 1 strike, got %d", u.StrikesCount)
	}
}

func TestUnblockNote(t *testing.T) {
	e := setup(t)
	session := e.connect(t)
	author := e.mkUser(t, "author")
	n := e.sharedNote(t, author.ID, "n1")

	if text, isErr := call(t, session, "block_note", map[string]any{"note_id": n.ID, "reason": "bad"}); isErr {
		t.Fatalf("block failed: %s", text)
	}
	text, isErr := call(t, session, "unblock_note", map[string]any{"note_id": n.ID})
	if isErr {
		t.Fatalf("unblock_note error: %s", text)
	}

	var got core.Note
	e.pg.DB.First(&got, n.ID)
	if got.Status != core.StatusShared || !got.IsVerified || got.BlockReason != nil {
		t.Fatalf("unexpected note after unblock: %+v", got)
	}
	var u core.User
	e.pg.DB.First(&u, author.ID)
	if u.StrikesCount != 0 {
		t.Fatalf("expected 0 strikes after unblock, got %d", u.StrikesCount)
	}
}

func TestBanUser(t *testing.T) {
	e := setup(t)
	session := e.connect(t)
	u := e.mkUser(t, "target")

	text, isErr := call(t, session, "ban_user", map[string]any{"user_id": u.ID})
	if isErr {
		t.Fatalf("ban_user error: %s", text)
	}
	var got core.User
	e.pg.DB.First(&got, u.ID)
	if !got.IsBanned {
		t.Fatal("user must be banned")
	}
}

func TestVerifyBlockedNoteReturnsError(t *testing.T) {
	e := setup(t)
	session := e.connect(t)
	author := e.mkUser(t, "author")
	n := e.sharedNote(t, author.ID, "n1")

	if text, isErr := call(t, session, "block_note", map[string]any{"note_id": n.ID, "reason": "bad"}); isErr {
		t.Fatalf("block failed: %s", text)
	}
	// verify над blocked -> invalid_state (isError=true)
	if _, isErr := call(t, session, "verify_note", map[string]any{"note_id": n.ID}); !isErr {
		t.Fatal("expected error verifying a blocked note")
	}
}