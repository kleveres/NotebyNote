package note_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/kleveres/NotebyNote/backend/internal/core"
	"github.com/kleveres/NotebyNote/backend/internal/migrate"
	notestore "github.com/kleveres/NotebyNote/backend/internal/store/note"
	"github.com/kleveres/NotebyNote/backend/pkg/postgres"
)

func setup(t *testing.T) (*postgres.Postgres, *notestore.Store) {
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
	// чистая БД на каждый запуск
	pg.DB.Exec("TRUNCATE users, folders, tags, notes, note_versions, note_collaborators, note_tags, sessions RESTART IDENTITY CASCADE")
	return pg, notestore.New(pg.DB)
}

func mkUser(t *testing.T, pg *postgres.Postgres, nick string) core.User {
	t.Helper()
	u := core.User{Nickname: nick, Email: nick + "@example.com", PasswordHash: "x", Role: core.RoleUser, RegistrationIP: "127.0.0.1"}
	if err := pg.DB.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	return u
}

func TestCollaboratorLifecycle(t *testing.T) {
	ctx := context.Background()
	pg, store := setup(t)
	author := mkUser(t, pg, "author")
	alice := mkUser(t, pg, "alice")
	bob := mkUser(t, pg, "bob")

	n := &core.Note{AuthorID: author.ID, Title: "t", Content: "c"}
	if err := store.Create(ctx, n, nil); err != nil {
		t.Fatal(err)
	}
	if n.Status != core.StatusPrivate {
		t.Fatalf("new note must be private, got %s", n.Status)
	}

	// Добавление участника переводит в shared.
	updated, err := store.AddCollaborator(ctx, n.ID, author.ID, alice.ID, core.PermissionEdit)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Status != core.StatusShared {
		t.Fatalf("expected shared after add, got %s", updated.Status)
	}

	// Нельзя добавить автора.
	if _, err := store.AddCollaborator(ctx, n.ID, author.ID, author.ID, core.PermissionRead); !errors.Is(err, core.ErrSelfCollaborator) {
		t.Fatalf("expected ErrSelfCollaborator, got %v", err)
	}

	// Обновление права существующего участника.
	if _, err := store.AddCollaborator(ctx, n.ID, author.ID, alice.ID, core.PermissionRead); err != nil {
		t.Fatal(err)
	}
	c, err := store.GetCollaborator(ctx, n.ID, alice.ID)
	if err != nil || c.Permission != core.PermissionRead {
		t.Fatalf("expected read permission, got %+v (%v)", c, err)
	}

	// Добавим второго.
	if _, err := store.AddCollaborator(ctx, n.ID, author.ID, bob.ID, core.PermissionRead); err != nil {
		t.Fatal(err)
	}

	// Лимит 15: добавляем ещё 13 (итого 15), следующий должен упасть.
	for i := 0; i < 13; i++ {
		u := mkUser(t, pg, "extra"+string(rune('a'+i)))
		if _, err := store.AddCollaborator(ctx, n.ID, author.ID, u.ID, core.PermissionRead); err != nil {
			t.Fatalf("add extra %d: %v", i, err)
		}
	}
	over := mkUser(t, pg, "over")
	if _, err := store.AddCollaborator(ctx, n.ID, author.ID, over.ID, core.PermissionRead); !errors.Is(err, core.ErrCollaboratorLimit) {
		t.Fatalf("expected ErrCollaboratorLimit, got %v", err)
	}

	// Удаление одного участника не возвращает в private (остались другие).
	if _, err := store.RemoveCollaborator(ctx, n.ID, author.ID, alice.ID); err != nil {
		t.Fatal(err)
	}
	n2, _ := store.FindByID(ctx, n.ID)
	if n2.Status != core.StatusShared {
		t.Fatalf("expected still shared, got %s", n2.Status)
	}

	// make-private: все удалены -> private.
	n3, err := store.RemoveAllCollaborators(ctx, n.ID, author.ID)
	if err != nil {
		t.Fatal(err)
	}
	if n3.Status != core.StatusPrivate {
		t.Fatalf("expected private after make-private, got %s", n3.Status)
	}
	list, _ := store.ListCollaborators(ctx, n.ID)
	if len(list) != 0 {
		t.Fatalf("expected no collaborators, got %d", len(list))
	}

	// Отзыв доступа не-автором запрещён.
	if _, err := store.AddCollaborator(ctx, n.ID, alice.ID, bob.ID, core.PermissionRead); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("expected forbidden for non-author, got %v", err)
	}
}

func TestRemoveLastCollaboratorDemotes(t *testing.T) {
	ctx := context.Background()
	pg, store := setup(t)
	author := mkUser(t, pg, "author2")
	alice := mkUser(t, pg, "alice2")
	n := &core.Note{AuthorID: author.ID, Title: "t", Content: "c"}
	if err := store.Create(ctx, n, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AddCollaborator(ctx, n.ID, author.ID, alice.ID, core.PermissionRead); err != nil {
		t.Fatal(err)
	}
	n2, err := store.RemoveCollaborator(ctx, n.ID, author.ID, alice.ID)
	if err != nil {
		t.Fatal(err)
	}
	if n2.Status != core.StatusPrivate {
		t.Fatalf("removing last collaborator must demote to private, got %s", n2.Status)
	}
}
