package moderation_test

import (
	"context"
	"os"
	"testing"

	"github.com/kleveres/NotebyNote/backend/internal/core"
	"github.com/kleveres/NotebyNote/backend/internal/migrate"
	modstore "github.com/kleveres/NotebyNote/backend/internal/store/moderation"
	notestore "github.com/kleveres/NotebyNote/backend/internal/store/note"
	"github.com/kleveres/NotebyNote/backend/pkg/postgres"
)

func setup(t *testing.T) (*postgres.Postgres, *modstore.Store, *notestore.Store) {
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
	return pg, modstore.New(pg.DB), notestore.New(pg.DB)
}

func mkUser(t *testing.T, pg *postgres.Postgres, nick string) core.User {
	t.Helper()
	u := core.User{Nickname: nick, Email: nick + "@example.com", PasswordHash: "x", Role: core.RoleUser, RegistrationIP: "127.0.0.1"}
	if err := pg.DB.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	return u
}

func sharedNote(t *testing.T, pg *postgres.Postgres, store *notestore.Store, authorID int64, title string) core.Note {
	t.Helper()
	ctx := context.Background()
	n := &core.Note{AuthorID: authorID, Title: title, Content: "c"}
	if err := store.Create(ctx, n, nil); err != nil {
		t.Fatal(err)
	}
	// сделаем shared: добавим коллаборатора
	collab := mkUser(t, pg, title+"-reader")
	if _, err := store.AddCollaborator(ctx, n.ID, authorID, collab.ID, core.PermissionRead); err != nil {
		t.Fatal(err)
	}
	return *n
}

func TestVerifyBlockUnblockAndStrikes(t *testing.T) {
	ctx := context.Background()
	pg, mod, notes := setup(t)
	author := mkUser(t, pg, "author")
	n := sharedNote(t, pg, notes, author.ID, "note1")

	// verify
	v, err := mod.Verify(ctx, n.ID)
	if err != nil || !v.IsVerified {
		t.Fatalf("verify failed: %+v %v", v, err)
	}

	// block -> страйк 1, статус blocked, причина
	b, err := mod.Block(ctx, n.ID, "нарушение")
	if err != nil {
		t.Fatal(err)
	}
	if b.Status != core.StatusBlocked || b.BlockReason == nil || *b.BlockReason != "нарушение" {
		t.Fatalf("block result %+v", b)
	}
	var a core.User
	pg.DB.First(&a, author.ID)
	if a.StrikesCount != 1 {
		t.Fatalf("expected 1 strike, got %d", a.StrikesCount)
	}

	// unblock -> страйк 0, shared, verified
	u, err := mod.Unblock(ctx, n.ID)
	if err != nil {
		t.Fatal(err)
	}
	if u.Status != core.StatusShared || u.BlockReason != nil || !u.IsVerified {
		t.Fatalf("unblock result %+v", u)
	}
	pg.DB.First(&a, author.ID)
	if a.StrikesCount != 0 {
		t.Fatalf("expected 0 strikes after unblock, got %d", a.StrikesCount)
	}
}

func TestAutoBanAtThreeStrikes(t *testing.T) {
	ctx := context.Background()
	pg, mod, notes := setup(t)
	author := mkUser(t, pg, "badguy")

	for i := 0; i < 3; i++ {
		n := sharedNote(t, pg, notes, author.ID, "n"+string(rune('a'+i)))
		if _, err := mod.Block(ctx, n.ID, "reason"); err != nil {
			t.Fatal(err)
		}
	}

	var a core.User
	pg.DB.First(&a, author.ID)
	if a.StrikesCount != 3 {
		t.Fatalf("expected 3 strikes, got %d", a.StrikesCount)
	}
	if !a.IsBanned {
		t.Fatal("author must be auto-banned at 3 strikes")
	}
}

func TestListNotesFilterAndPagination(t *testing.T) {
	ctx := context.Background()
	pg, mod, notes := setup(t)
	author := mkUser(t, pg, "author")
	n1 := sharedNote(t, pg, notes, author.ID, "a1")
	_ = sharedNote(t, pg, notes, author.ID, "a2")

	// оба shared, не проверены
	all, total, err := mod.ListNotes(ctx, nil, 10, 0)
	if err != nil || total != 2 || len(all) != 2 {
		t.Fatalf("list all: total=%d len=%d err=%v", total, len(all), err)
	}

	// пометим n1 проверенной
	if _, err := mod.Verify(ctx, n1.ID); err != nil {
		t.Fatal(err)
	}

	unverified := false
	listU, totalU, _ := mod.ListNotes(ctx, &unverified, 10, 0)
	if totalU != 1 || len(listU) != 1 || listU[0].ID == n1.ID {
		t.Fatalf("unverified filter wrong: %+v", listU)
	}

	verified := true
	_, totalV, _ := mod.ListNotes(ctx, &verified, 10, 0)
	if totalV != 1 {
		t.Fatalf("expected 1 verified, got %d", totalV)
	}

	// пагинация: limit 1
	_, _, _ = mod.ListNotes(ctx, nil, 1, 0)
	page1, _, _ := mod.ListNotes(ctx, nil, 1, 0)
	page2, _, _ := mod.ListNotes(ctx, nil, 1, 1)
	if len(page1) != 1 || len(page2) != 1 || page1[0].ID == page2[0].ID {
		t.Fatalf("pagination broken: p1=%+v p2=%+v", page1, page2)
	}
}

func TestSetBannedAndListUsers(t *testing.T) {
	ctx := context.Background()
	pg, mod, _ := setup(t)
	u := mkUser(t, pg, "target")

	users, err := mod.ListUsers(ctx)
	if err != nil || len(users) != 1 {
		t.Fatalf("list users: %d %v", len(users), err)
	}

	b, err := mod.SetBanned(ctx, u.ID, true)
	if err != nil || !b.IsBanned {
		t.Fatalf("ban failed: %+v %v", b, err)
	}
	ub, err := mod.SetBanned(ctx, u.ID, false)
	if err != nil || ub.IsBanned {
		t.Fatalf("unban failed: %+v %v", ub, err)
	}
}
