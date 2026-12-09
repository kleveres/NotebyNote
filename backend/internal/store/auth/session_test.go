package auth_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/kleveres/NotebyNote/backend/internal/core"
	"github.com/kleveres/NotebyNote/backend/internal/migrate"
	authstore "github.com/kleveres/NotebyNote/backend/internal/store/auth"
	"github.com/kleveres/NotebyNote/backend/pkg/postgres"
)

func setup(t *testing.T) (*postgres.Postgres, *authstore.Store) {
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
	return pg, authstore.New(pg.DB)
}

func mkUser(t *testing.T, pg *postgres.Postgres, nick string) core.User {
	t.Helper()
	u := core.User{Nickname: nick, Email: nick + "@example.com", PasswordHash: "x", Role: core.RoleUser, RegistrationIP: "127.0.0.1"}
	if err := pg.DB.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	return u
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func TestFindUserBySessionRejectsBanned(t *testing.T) {
	ctx := context.Background()
	pg, store := setup(t)
	user := mkUser(t, pg, "alice")

	token := "test-token-1"
	if err := store.CreateSession(ctx, hashToken(token), user.ID, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	got, err := store.FindUserBySession(ctx, hashToken(token))
	if err != nil {
		t.Fatalf("expected valid session, got error: %v", err)
	}
	if got.ID != user.ID {
		t.Fatalf("wrong user: %d", got.ID)
	}

	// Баним пользователя — сессия должна перестать работать (ErrBanned).
	if err := pg.DB.Model(&core.User{}).Where("id = ?", user.ID).Update("is_banned", true).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := store.FindUserBySession(ctx, hashToken(token)); !errors.Is(err, core.ErrBanned) {
		t.Fatalf("expected ErrBanned for banned user, got %v", err)
	}
}

func TestFindUserBySessionExpired(t *testing.T) {
	ctx := context.Background()
	pg, store := setup(t)
	user := mkUser(t, pg, "bob")

	token := "expired-token"
	if err := store.CreateSession(ctx, hashToken(token), user.ID, time.Now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := store.FindUserBySession(ctx, hashToken(token)); !errors.Is(err, core.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized for expired session, got %v", err)
	}
}

func TestDeleteUserSessions(t *testing.T) {
	ctx := context.Background()
	pg, store := setup(t)
	user := mkUser(t, pg, "carol")
	other := mkUser(t, pg, "dave")

	for _, tok := range []string{"tok-a", "tok-b"} {
		if err := store.CreateSession(ctx, hashToken(tok), user.ID, time.Now().Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.CreateSession(ctx, hashToken("tok-c"), other.ID, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	if err := store.DeleteUserSessions(ctx, user.ID); err != nil {
		t.Fatal(err)
	}

	for _, tok := range []string{"tok-a", "tok-b"} {
		if _, err := store.FindUserBySession(ctx, hashToken(tok)); !errors.Is(err, core.ErrUnauthorized) {
			t.Fatalf("session %s must be deleted, got %v", tok, err)
		}
	}
	// Сессия другого пользователя не тронута.
	if _, err := store.FindUserBySession(ctx, hashToken("tok-c")); err != nil {
		t.Fatalf("other user's session must remain, got %v", err)
	}
}