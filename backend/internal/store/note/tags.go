package note

import (
	"context"

	"github.com/kleveres/NotebyNote/backend/internal/core"
	"gorm.io/gorm"
)

// ReplaceNoteTags заменяет набор тегов заметки на переданный список tagID.
// Выполняется в транзакции: старые привязки удаляются, новые вставляются.
// Если tagID пуст — все теги заметки снимаются.
func (s *Store) ReplaceNoteTags(ctx context.Context, noteID int64, tagIDs []int64) error {
	if len(tagIDs) > core.MaxTagsPerNote {
		return core.ValidationError{Message: "не более 10 тегов на заметку"}
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("note_id = ?", noteID).Delete(&core.NoteTag{}).Error; err != nil {
			return err
		}
		// Дедуп идентификаторов тегов, чтобы не упасть на PK (note_id, tag_id).
		seen := make(map[int64]struct{}, len(tagIDs))
		for _, tagID := range tagIDs {
			if _, dup := seen[tagID]; dup {
				continue
			}
			seen[tagID] = struct{}{}
			if err := tx.Create(&core.NoteTag{NoteID: noteID, TagID: tagID}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
