package note

import (
	"context"

	"github.com/kleveres/NotebyNote/backend/internal/core"
)

// Delete удаляет заметку (версии, теги, доступ — каскадно).
func (s *Store) Delete(ctx context.Context, id int64) error {
	return s.db.WithContext(ctx).Where("id = ?", id).Delete(&core.Note{}).Error
}
