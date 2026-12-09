package note

import (
	"context"
	"time"

	"github.com/kleveres/NotebyNote/backend/internal/core"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Create выполняет транзакцию T2: блокировка автора, лимит заметок, проверка папки, вставка.
func (s *Store) Create(ctx context.Context, note *core.Note, tagIDs []int64) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 0) Блокировка строки автора (users FOR UPDATE) — сериализует проверку лимита.
		var author core.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ?", note.AuthorID).First(&author).Error; err != nil {
			return err
		}

		// 1) Лимит: не больше 100 заметок у автора.
		var count int64
		if err := tx.Model(&core.Note{}).Where("author_id = ?", note.AuthorID).Count(&count).Error; err != nil {
			return err
		}
		if count >= core.MaxNotesPerUser {
			return core.ErrLimitExceeded
		}

		// 2) Если указана папка — она должна принадлежать автору.
		if note.FolderID != nil {
			var folders int64
			if err := tx.Model(&core.Folder{}).
				Where("id = ? AND owner_id = ?", *note.FolderID, note.AuthorID).
				Count(&folders).Error; err != nil {
				return err
			}
			if folders == 0 {
				return core.ValidationError{Message: "папка не найдена или чужая"}
			}
		}

		// 3) Вставка заметки (private, версия 1).
		now := time.Now()
		note.Status = core.StatusPrivate
		note.IsVerified = false
		note.CurrentVersion = 1
		note.CreatedAt = now
		note.UpdatedAt = now
		if err := tx.Create(note).Error; err != nil {
			return err
		}

		// 4) Привязать теги (не более 10).
		if len(tagIDs) > core.MaxTagsPerNote {
			return core.ValidationError{Message: "не более 10 тегов"}
		}
		for _, tagID := range tagIDs {
			if err := tx.Create(&core.NoteTag{NoteID: note.ID, TagID: tagID}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
