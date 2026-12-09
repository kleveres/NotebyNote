package note

import (
	"context"
	"errors"
	"strings"

	"github.com/kleveres/NotebyNote/backend/internal/core"
	"gorm.io/gorm"
)

// ListFilter — параметры фильтрации списка заметок.
type ListFilter struct {
	Scope    string // "own" | "shared" | ""
	FolderID *int64
	Status   string
	Query    string
	Tag      string
}

// escapeLike экранирует спецсимволы LIKE (% _ \) в пользовательском вводе.
func escapeLike(s string) string {
	r := strings.NewReplacer("\\", "\\\\", "%", "\\%", "_", "\\_")
	return r.Replace(s)
}

// List возвращает доступные пользователю заметки по фильтру.
func (s *Store) List(ctx context.Context, userID int64, f ListFilter) ([]core.Note, error) {
	q := s.db.WithContext(ctx).Model(&core.Note{})

	switch f.Scope {
	case "own":
		q = q.Where("author_id = ?", userID)
	case "shared":
		q = q.Where("author_id <> ? AND id IN (?)",
			userID,
			s.db.Model(&core.Collaborator{}).Select("note_id").Where("user_id = ?", userID),
		)
	default:
		q = q.Where("author_id = ? OR id IN (?)",
			userID,
			s.db.Model(&core.Collaborator{}).Select("note_id").Where("user_id = ?", userID),
		)
	}
	if f.FolderID != nil {
		q = q.Where("folder_id = ?", *f.FolderID)
	}
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	if f.Query != "" {
		q = q.Where("title ILIKE ? ESCAPE '\\'", "%"+escapeLike(f.Query)+"%")
	}
	if tagName := strings.ToLower(strings.TrimSpace(f.Tag)); tagName != "" {
		q = q.Where("EXISTS (SELECT 1 FROM note_tags nt JOIN tags t ON t.id = nt.tag_id WHERE nt.note_id = notes.id AND t.name = ?)", tagName)
	}

	var notes []core.Note
	err := q.Order("updated_at DESC").Find(&notes).Error
	return notes, err
}

// FindByID возвращает заметку по id.
func (s *Store) FindByID(ctx context.Context, id int64) (core.Note, error) {
	var note core.Note
	err := s.db.WithContext(ctx).Where("id = ?", id).First(&note).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return core.Note{}, core.ErrNotFound
	}
	return note, err
}

// ListVersions возвращает историю заметки (новые сверху).
func (s *Store) ListVersions(ctx context.Context, noteID int64) ([]core.NoteVersion, error) {
	var versions []core.NoteVersion
	err := s.db.WithContext(ctx).Where("note_id = ?", noteID).
		Order("version_number DESC").Find(&versions).Error
	return versions, err
}
