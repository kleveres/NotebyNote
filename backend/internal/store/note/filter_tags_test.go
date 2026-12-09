package note_test

import (
	"context"
	"testing"

	"github.com/kleveres/NotebyNote/backend/internal/core"
	notestore "github.com/kleveres/NotebyNote/backend/internal/store/note"
	tagstore "github.com/kleveres/NotebyNote/backend/internal/store/tag"
)

func TestListFilterByTag(t *testing.T) {
	ctx := context.Background()
	pg, store := setup(t)
	author := mkUser(t, pg, "author")
	tags := tagstore.New(pg.DB)

	stressIDs, err := tags.EnsureByNames(ctx, []string{"stress"})
	if err != nil || len(stressIDs) != 1 {
		t.Fatalf("ensure tags: %v", err)
	}
	sleepIDs, err := tags.EnsureByNames(ctx, []string{"sleep"})
	if err != nil || len(sleepIDs) != 1 {
		t.Fatalf("ensure tags: %v", err)
	}

	n1 := &core.Note{AuthorID: author.ID, Title: "stress note", Content: "c"}
	if err := store.Create(ctx, n1, stressIDs); err != nil {
		t.Fatal(err)
	}
	n2 := &core.Note{AuthorID: author.ID, Title: "sleep note", Content: "c"}
	if err := store.Create(ctx, n2, sleepIDs); err != nil {
		t.Fatal(err)
	}

	// фильтр по тегу + нормализация регистра/пробелов
	res, err := store.List(ctx, author.ID, notestore.ListFilter{Tag: "  STRESS "})
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 1 || res[0].ID != n1.ID {
		t.Fatalf("expected only stress note (%d), got %+v", n1.ID, res)
	}
}

func TestListSearchEscapesLikeWildcards(t *testing.T) {
	ctx := context.Background()
	pg, store := setup(t)
	author := mkUser(t, pg, "author")

	n1 := &core.Note{AuthorID: author.ID, Title: "ordinary note", Content: "c"}
	if err := store.Create(ctx, n1, nil); err != nil {
		t.Fatal(err)
	}
	n2 := &core.Note{AuthorID: author.ID, Title: "100% done", Content: "c"}
	if err := store.Create(ctx, n2, nil); err != nil {
		t.Fatal(err)
	}

	// '%' не должен работать как «любая строка» — только literal '%'.
	res, err := store.List(ctx, author.ID, notestore.ListFilter{Query: "%"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 1 || res[0].ID != n2.ID {
		t.Fatalf("expected only '100%% done' note (%d), got %+v", n2.ID, res)
	}
}

func TestIsVerifiedResetOnShareAfterMakePrivate(t *testing.T) {
	ctx := context.Background()
	pg, store := setup(t)
	author := mkUser(t, pg, "author")
	alice := mkUser(t, pg, "alice")

	n := &core.Note{AuthorID: author.ID, Title: "t", Content: "c"}
	if err := store.Create(ctx, n, nil); err != nil {
		t.Fatal(err)
	}
	// private -> shared
	if _, err := store.AddCollaborator(ctx, n.ID, author.ID, alice.ID, core.PermissionRead); err != nil {
		t.Fatal(err)
	}
	// «модератор проверил» — ставим is_verified=true напрямую в БД
	if err := pg.DB.Model(&core.Note{}).Where("id = ?", n.ID).Update("is_verified", true).Error; err != nil {
		t.Fatal(err)
	}
	// make-private
	if _, err := store.RemoveAllCollaborators(ctx, n.ID, author.ID); err != nil {
		t.Fatal(err)
	}
	// снова shared
	updated, err := store.AddCollaborator(ctx, n.ID, author.ID, alice.ID, core.PermissionRead)
	if err != nil {
		t.Fatal(err)
	}
	if updated.IsVerified {
		t.Fatal("is_verified must be reset to false when a note becomes shared again")
	}
	var got core.Note
	pg.DB.First(&got, n.ID)
	if got.IsVerified {
		t.Fatal("is_verified in DB must be false after re-sharing")
	}
}

func TestReplaceNoteTags(t *testing.T) {
	ctx := context.Background()
	pg, store := setup(t)
	author := mkUser(t, pg, "author")
	tags := tagstore.New(pg.DB)

	t1, _ := tags.EnsureByNames(ctx, []string{"a"})
	t2, _ := tags.EnsureByNames(ctx, []string{"b"})
	t3, _ := tags.EnsureByNames(ctx, []string{"c"})

	n := &core.Note{AuthorID: author.ID, Title: "t", Content: "c"}
	if err := store.Create(ctx, n, t1); err != nil {
		t.Fatal(err)
	}

	// заменить на b,c (с дублем c — дедуп)
	if err := store.ReplaceNoteTags(ctx, n.ID, append(append([]int64{}, t2...), append(t3, t3...)...)); err != nil {
		t.Fatal(err)
	}
	got, err := tags.ListByNote(ctx, n.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 tags after replace, got %d (%+v)", len(got), got)
	}

	// снять все теги
	if err := store.ReplaceNoteTags(ctx, n.ID, nil); err != nil {
		t.Fatal(err)
	}
	got, _ = tags.ListByNote(ctx, n.ID)
	if len(got) != 0 {
		t.Fatalf("expected no tags after clearing, got %d", len(got))
	}

	// лимит 10 — 11 id -> ошибка валидации
	tooMany := make([]int64, 0, core.MaxTagsPerNote+1)
	for i := 0; i <= core.MaxTagsPerNote; i++ {
		tooMany = append(tooMany, int64(i+1))
	}
	if err := store.ReplaceNoteTags(ctx, n.ID, tooMany); err == nil {
		t.Fatal("expected validation error for more than 10 tags")
	}
}