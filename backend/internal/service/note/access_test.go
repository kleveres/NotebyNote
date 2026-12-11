package note_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/kleveres/NotebyNote/backend/internal/core"
	"github.com/kleveres/NotebyNote/backend/internal/migrate"
	noteservice "github.com/kleveres/NotebyNote/backend/internal/service/note"
	notestore "github.com/kleveres/NotebyNote/backend/internal/store/note"
	"github.com/kleveres/NotebyNote/backend/pkg/postgres"
)

// noTags — заглушка TagResolver для тестов прав доступа (теги не проверяем).
type noTags struct{}

func (noTags) Resolve(ctx context.Context, names []string) ([]int64, error) { return nil, nil }
func (noTags) ListByNote(ctx context.Context, noteID int64) ([]core.Tag, error) { return nil, nil }

func accessSetup(t *testing.T) (*postgres.Postgres, *notestore.Store, *noteservice.Service) {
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
	store := notestore.New(pg.DB)
	return pg, store, noteservice.New(store, noTags{})
}

func accessUser(t *testing.T, pg *postgres.Postgres, nick, role string) core.User {
	t.Helper()
	u := core.User{Nickname: nick, Email: nick + "@example.com", PasswordHash: "x", Role: role, RegistrationIP: "127.0.0.1"}
	if err := pg.DB.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	return u
}

func TestAccessReadEditAndModerator(t *testing.T) {
	ctx := context.Background()
	pg, store, svc := accessSetup(t)
	author := accessUser(t, pg, "author", core.RoleUser)
	reader := accessUser(t, pg, "reader", core.RoleUser)
	editor := accessUser(t, pg, "editor", core.RoleUser)
	stranger := accessUser(t, pg, "stranger", core.RoleUser)
	moder := accessUser(t, pg, "moder", core.RoleModerator)

	n, err := svc.Create(ctx, author, "Заголовок", "Текст", nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := svc.Get(ctx, stranger, n.ID); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("stranger must not read private note, got %v", err)
	}
	if _, err := svc.Get(ctx, moder, n.ID); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("moderator must not read private note, got %v", err)
	}
	if _, err := svc.Get(ctx, author, n.ID); err != nil {
		t.Fatalf("author must read own note, got %v", err)
	}

	if _, err := store.AddCollaborator(ctx, n.ID, author.ID, reader.ID, core.PermissionRead); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AddCollaborator(ctx, n.ID, author.ID, editor.ID, core.PermissionEdit); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.Get(ctx, stranger, n.ID); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("stranger must not read shared note without access, got %v", err)
	}
	if _, err := svc.Get(ctx, moder, n.ID); err != nil {
		t.Fatalf("moderator must read shared note, got %v", err)
	}
	if _, err := svc.Get(ctx, reader, n.ID); err != nil {
		t.Fatalf("reader must read shared note, got %v", err)
	}
	if _, err := svc.Update(ctx, reader, n.ID, "новый", "текст", nil); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("reader must not edit, got %v", err)
	}
	updated, err := svc.Update(ctx, editor, n.ID, "От редактора", "Изменено участником", nil)
	if err != nil {
		t.Fatalf("editor must edit, got %v", err)
	}
	if updated.Title != "От редактора" {
		t.Fatalf("unexpected title %q", updated.Title)
	}
	if updated.IsVerified {
		t.Fatal("edit must reset is_verified")
	}
	if _, err := svc.ListVersions(ctx, reader, n.ID); err != nil {
		t.Fatalf("reader must see versions, got %v", err)
	}
	if _, err := svc.ListVersions(ctx, stranger, n.ID); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("stranger must not see versions, got %v", err)
	}
}
