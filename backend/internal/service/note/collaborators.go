package note

import (
	"context"
	"errors"
	"strings"

	"github.com/kleveres/NotebyNote/backend/internal/core"
	notestore "github.com/kleveres/NotebyNote/backend/internal/store/note"
)

// UserResolver находит пользователя по никнейму (для приглашения в заметку).
type UserResolver interface {
	FindByNickname(ctx context.Context, nickname string) (core.User, error)
}

// CollaboratorService — бизнес-логика совместного доступа.
type CollaboratorService struct {
	store *notestore.Store
	users UserResolver
}

func NewCollaboratorService(store *notestore.Store, users UserResolver) *CollaboratorService {
	return &CollaboratorService{store: store, users: users}
}

// List возвращает приглашённых пользователей заметки (доступно автору и участникам).
func (s *CollaboratorService) List(ctx context.Context, user core.User, noteID int64) ([]core.Collaborator, error) {
	n, err := s.store.FindByID(ctx, noteID)
	if err != nil {
		return nil, err
	}
	if err := s.ensureCanView(ctx, user, n); err != nil {
		return nil, err
	}
	return s.store.ListCollaborators(ctx, noteID)
}

// Add приглашает пользователя по никнейму с правом read/edit (только автор).
func (s *CollaboratorService) Add(ctx context.Context, user core.User, noteID int64, nickname, permission string) (core.Note, error) {
	permission = strings.TrimSpace(strings.ToLower(permission))
	if permission != core.PermissionRead && permission != core.PermissionEdit {
		return core.Note{}, core.ValidationError{Message: "право доступа должно быть read или edit"}
	}
	nickname = strings.TrimSpace(nickname)
	if nickname == "" {
		return core.Note{}, core.ValidationError{Message: "укажите никнейм пользователя"}
	}
	target, err := s.users.FindByNickname(ctx, nickname)
	if err != nil {
		if errors.Is(err, core.ErrNotFound) {
			return core.Note{}, core.ValidationError{Message: "пользователь не найден"}
		}
		return core.Note{}, err
	}
	return s.store.AddCollaborator(ctx, noteID, user.ID, target.ID, permission)
}

// Remove отзывает доступ конкретного пользователя (только автор).
func (s *CollaboratorService) Remove(ctx context.Context, user core.User, noteID, targetUserID int64) (core.Note, error) {
	return s.store.RemoveCollaborator(ctx, noteID, user.ID, targetUserID)
}

// MakePrivate закрывает доступ у всех участников и переводит заметку в private (только автор).
func (s *CollaboratorService) MakePrivate(ctx context.Context, user core.User, noteID int64) (core.Note, error) {
	return s.store.RemoveAllCollaborators(ctx, noteID, user.ID)
}

// ensureCanView проверяет, что пользователь автор, участник или модератор (для не-private).
func (s *CollaboratorService) ensureCanView(ctx context.Context, user core.User, n core.Note) error {
	if n.AuthorID == user.ID {
		return nil
	}
	if n.Status == core.StatusPrivate {
		return core.ErrForbidden
	}
	if user.IsModerator() {
		return nil
	}
	if _, err := s.store.GetCollaborator(ctx, n.ID, user.ID); err != nil {
		if errors.Is(err, core.ErrNotFound) {
			return core.ErrForbidden
		}
		return err
	}
	return nil
}