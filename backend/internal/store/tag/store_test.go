package tag_test

import (
	"context"
	"os"
	"testing"

	"github.com/kleveres/NotebyNote/backend/internal/core"
	"github.com/kleveres/NotebyNote/backend/internal/migrate"
	tagservice "github.com/kleveres/NotebyNote/backend/internal/service/tag"
	notestore "github.com/kleveres/NotebyNote/backend/internal/store/note"
	tagstore "github.com/kleveres/NotebyNote/backend/internal/store/tag"
	"github.com/kleveres/NotebyNote/backend/pkg/postgres"
)

func setup(t *testing.T) (*postgres.Postgres, *tagstore.Store) {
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
	return pg, tagstore.New(pg.DB)
}

func TestEnsureByNamesNormalizesAndDeduplicates(t *testing.T) {
	ctx := context.Background()
	_, store := setup(t)

	ids, err := store.EnsureByNames(ctx, []string{"  Работа ", "работа", "Учёба"})
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 2 {
		t.Fatalf("expected 2 unique tags, got %d", len(ids))
	}

	// Повторный вызов не создаёт дубликаты.
	ids2, err := store.EnsureByNames(ctx, []string{"РАБОТА", "учёба"})
	if err != nil {
		t.Fatal(err)
	}
	if len(ids2) != 2 || ids2[0] != ids[0] || ids2[1] != ids[1] {
		t.Fatalf("ids changed between calls: %v vs %v", ids, ids2)
	}

	all, err := store.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Fatalf("expected 2 tags total, got %d", len(all))
	}
	// Проверяем нормализацию в нижний регистр.
	for _, tag := range all {
		if tag.Name != "работа" && tag.Name != "учёба" {
			t.Fatalf("unexpected tag name %q", tag.Name)
		}
	}
}

func TestServiceRejectsTooManyTagsAndLongName(t *testing.T) {
	ctx := context.Background()
	_, store := setup(t)
	svc := tagservice.New(store)

	tooMany := make([]string, 11)
	for i := range tooMany {
		tooMany[i] = "tag" + string(rune('a'+i))
	}
	if _, err := svc.Resolve(ctx, tooMany); err == nil {
		t.Fatal("expected error for more than 10 tags")
	}

	longName := make([]rune, 41)
	for i := range longName {
		longName[i] = 'а'
	}
	if _, err := svc.Resolve(ctx, []string{string(longName)}); err == nil {
		t.Fatal("expected error for tag name > 40 chars")
	}

	if ids, err := svc.Resolve(ctx, []string{"  ", ""}); err != nil || len(ids) != 0 {
		t.Fatalf("empty names must be ignored, got %v %v", ids, err)
	}
}

func TestListByNoteAndReplace(t *testing.T) {
	ctx := context.Background()
	pg, store := setup(t)

	// нужен пользователь и заметка (FK note_tags -> notes)
	u := core.User{Nickname: "u", Email: "u@e.com", PasswordHash: "x", Role: core.RoleUser, RegistrationIP: "1.1.1.1"}
	if err := pg.DB.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	n := core.Note{AuthorID: u.ID, Title: "t", Content: "c", Status: core.StatusPrivate, CurrentVersion: 1}
	if err := pg.DB.Create(&n).Error; err != nil {
		t.Fatal(err)
	}

	ids, err := store.EnsureByNames(ctx, []string{"alpha", "beta"})
	if err != nil {
		t.Fatal(err)
	}
	noteStore := notestore.New(pg.DB)
	if err := noteStore.ReplaceNoteTags(ctx, n.ID, ids); err != nil {
		t.Fatal(err)
	}
	list, err := store.ListByNote(ctx, n.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].Name != "alpha" || list[1].Name != "beta" {
		t.Fatalf("unexpected tags %+v", list)
	}

	// Замена на один тег.
	one, _ := store.EnsureByNames(ctx, []string{"gamma"})
	if err := noteStore.ReplaceNoteTags(ctx, n.ID, one); err != nil {
		t.Fatal(err)
	}
	list, _ = store.ListByNote(ctx, n.ID)
	if len(list) != 1 || list[0].Name != "gamma" {
		t.Fatalf("unexpected tags after replace %+v", list)
	}
}
