package note

import (
	"context"
	"errors"
	"strings"

	"github.com/kleveres/NotebyNote/backend/internal/core"
	notestore "github.com/kleveres/NotebyNote/backend/internal/store/note"
)

// TagResolver превращает имена тегов в их id (создавая недостающие).
type TagResolver interface {
	Resolve(ctx context.Context, names []string) ([]int64, error)
	ListByNote(ctx context.Context, noteID int64) ([]core.Tag, error)
}

// Service — бизнес-логика заметок.
type Service struct {
	store *notestore.Store
	tags  TagResolver
}

func New(store *notestore.Store, tags TagResolver) *Service {
	return &Service{store: store, tags: tags}
}

func (s *Service) List(ctx context.Context, user core.User, f notestore.ListFilter) ([]core.Note, error) {
	return s.store.List(ctx, user.ID, f)
}

func (s *Service) Create(ctx context.Context, user core.User, title, content string, folderID *int64, tags []string) (core.Note, error) {
	title = strings.TrimSpace(title)
	if title == "" || len(title) > core.MaxTitleLen {
		return core.Note{}, core.ValidationError{Message: "заголовок от 1 до 200 символов"}
	}
	if len(content) > core.MaxContentLen {
		return core.Note{}, core.ValidationError{Message: "текст не более 50000 символов"}
	}
	tagIDs, err := s.tags.Resolve(ctx, tags)
	if err != nil {
		return core.Note{}, err
	}
	note := &core.Note{
		AuthorID: user.ID,
		FolderID: folderID,
		Title:    title,
		Content:  content,
	}
	if err := s.store.Create(ctx, note, tagIDs); err != nil {
		return core.Note{}, err
	}
	return *note, nil
}

func (s *Service) Get(ctx context.Context, user core.User, id int64) (core.Note, error) {
	note, err := s.store.FindByID(ctx, id)
	if err != nil {
		return core.Note{}, err
	}
	ok, err := s.canRead(ctx, user, note)
	if err != nil {
		return core.Note{}, err
	}
	if !ok {
		return core.Note{}, core.ErrForbidden
	}
	return note, nil
}

// Update сохраняет предыдущую версию и обновляет текст в транзакции T3.
// Теги заменяются в той же транзакции, если поле tags присутствует в запросе (не nil).
// Менять теги может только автор (ТЗ).
func (s *Service) Update(ctx context.Context, user core.User, id int64, title, content string, tags []string) (core.Note, error) {
	note, err := s.store.FindByID(ctx, id)
	if err != nil {
		return core.Note{}, err
	}
	// Заблокированную редактировать нельзя. Если у пользователя есть доступ
	// (автор или edit-участник) — это конфликт статуса (409), иначе нет прав (403).
	if note.Status == core.StatusBlocked {
		if note.AuthorID == user.ID {
			return core.Note{}, core.ErrNoteBlocked
		}
		if c, cerr := s.store.GetCollaborator(ctx, note.ID, user.ID); cerr == nil && c.Permission == core.PermissionEdit {
			return core.Note{}, core.ErrNoteBlocked
		}
		return core.Note{}, core.ErrForbidden
	}
	ok, err := s.canEdit(ctx, user, note)
	if err != nil {
		return core.Note{}, err
	}
	if !ok {
		return core.Note{}, core.ErrForbidden
	}
	title = strings.TrimSpace(title)
	if title == "" || len(title) > core.MaxTitleLen {
		return core.Note{}, core.ValidationError{Message: "заголовок от 1 до 200 символов"}
	}
	if len(content) > core.MaxContentLen {
		return core.Note{}, core.ValidationError{Message: "текст не более 50000 символов"}
	}

	// tags == nil — поле не передано, теги не меняем.
	// tags != nil — заменяем набор (пустой список снимает все теги); это может только автор.
	replaceTags := tags != nil
	var tagIDs []int64
	if replaceTags {
		if note.AuthorID != user.ID {
			return core.Note{}, core.ErrForbidden
		}
		ids, err := s.tags.Resolve(ctx, tags)
		if err != nil {
			return core.Note{}, err
		}
		tagIDs = ids
	}

	return s.store.Update(ctx, id, user.ID, title, content, replaceTags, tagIDs)
}

func (s *Service) Delete(ctx context.Context, user core.User, id int64) error {
	note, err := s.store.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if note.AuthorID != user.ID {
		return core.ErrForbidden
	}
	return s.store.Delete(ctx, id)
}

func (s *Service) ListVersions(ctx context.Context, user core.User, id int64) ([]core.NoteVersion, error) {
	note, err := s.store.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	ok, err := s.canRead(ctx, user, note)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, core.ErrForbidden
	}
	return s.store.ListVersions(ctx, id)
}

func (s *Service) Restore(ctx context.Context, user core.User, id int64, version int) (core.Note, error) {
	return s.store.Restore(ctx, id, user.ID, version)
}

// Tags возвращает теги заметки (после проверки права на чтение).
func (s *Service) Tags(ctx context.Context, user core.User, id int64) ([]core.Tag, error) {
	note, err := s.store.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	ok, err := s.canRead(ctx, user, note)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, core.ErrForbidden
	}
	return s.tags.ListByNote(ctx, id)
}

// canRead: автор, модератор (для не-private) или участник (любое право).
func (s *Service) canRead(ctx context.Context, user core.User, n core.Note) (bool, error) {
	if n.AuthorID == user.ID {
		return true, nil
	}
	if n.Status == core.StatusPrivate {
		return false, nil
	}
	if user.IsModerator() {
		return true, nil
	}
	if _, err := s.store.GetCollaborator(ctx, n.ID, user.ID); err != nil {
		if errors.Is(err, core.ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// canEdit: автор или участник с правом edit (модератор не редактирует текст).
func (s *Service) canEdit(ctx context.Context, user core.User, n core.Note) (bool, error) {
	if n.AuthorID == user.ID {
		return true, nil
	}
	if n.Status == core.StatusPrivate || n.Status == core.StatusBlocked {
		return false, nil
	}
	c, err := s.store.GetCollaborator(ctx, n.ID, user.ID)
	if err != nil {
		if errors.Is(err, core.ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	return c.Permission == core.PermissionEdit, nil
}
