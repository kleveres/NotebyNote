package moderation

import (
	"context"
	"strings"

	"github.com/kleveres/NotebyNote/backend/internal/core"
	modstore "github.com/kleveres/NotebyNote/backend/internal/store/moderation"
)

// maxBlockReasonLen — предел длины причины блокировки (по ТЗ block_reason VARCHAR(500)).
const maxBlockReasonLen = 500

// Service — бизнес-логика модерации.
type Service struct {
	store *modstore.Store
}

func New(store *modstore.Store) *Service {
	return &Service{store: store}
}

// ensureModerator проверяет роль.
func ensureModerator(user core.User) error {
	if !user.IsModerator() {
		return core.ErrForbidden
	}
	return nil
}

func (s *Service) ListNotes(ctx context.Context, user core.User, verified *bool, limit, offset int) ([]core.Note, int64, error) {
	if err := ensureModerator(user); err != nil {
		return nil, 0, err
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	return s.store.ListNotes(ctx, verified, limit, offset)
}

func (s *Service) Verify(ctx context.Context, user core.User, noteID int64) (core.Note, error) {
	if err := ensureModerator(user); err != nil {
		return core.Note{}, err
	}
	return s.store.Verify(ctx, noteID)
}

func (s *Service) Block(ctx context.Context, user core.User, noteID int64, reason string) (core.Note, error) {
	if err := ensureModerator(user); err != nil {
		return core.Note{}, err
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return core.Note{}, core.ValidationError{Message: "укажите причину блокировки"}
	}
	if len([]rune(reason)) > maxBlockReasonLen {
		return core.Note{}, core.ValidationError{Message: "причина не более 500 символов"}
	}
	return s.store.Block(ctx, noteID, reason)
}

func (s *Service) Unblock(ctx context.Context, user core.User, noteID int64) (core.Note, error) {
	if err := ensureModerator(user); err != nil {
		return core.Note{}, err
	}
	return s.store.Unblock(ctx, noteID)
}

func (s *Service) ListUsers(ctx context.Context, user core.User) ([]core.User, error) {
	if err := ensureModerator(user); err != nil {
		return nil, err
	}
	return s.store.ListUsers(ctx)
}

func (s *Service) SetBanned(ctx context.Context, user core.User, targetID int64, banned bool) (core.User, error) {
	if err := ensureModerator(user); err != nil {
		return core.User{}, err
	}
	return s.store.SetBanned(ctx, targetID, banned)
}
