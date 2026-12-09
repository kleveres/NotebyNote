package note

import (
	"context"
	"time"

	"github.com/kleveres/NotebyNote/backend/internal/core"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Update выполняет транзакцию T3: сохранить старую версию, обновить, обрезать историю
// и (при replaceTags=true) заменить теги — всё в одной транзакции.
func (s *Store) Update(ctx context.Context, noteID, editorID int64, title, content string, replaceTags bool, tagIDs []int64) (core.Note, error) {
	if replaceTags && len(tagIDs) > core.MaxTagsPerNote {
		return core.Note{}, core.ValidationError{Message: "не более 10 тегов на заметку"}
	}
	var updated core.Note
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 1) Блокировка строки заметки.
		var note core.Note
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ?", noteID).First(&note).Error; err != nil {
			return core.ErrNotFound
		}

		// 2) Заблокированную редактировать нельзя.
		if note.Status == core.StatusBlocked {
			return core.ErrNoteBlocked
		}

		// 3) Сохранить текущее состояние в историю.
		version := core.NoteVersion{
			NoteID:        note.ID,
			EditorID:      &editorID,
			VersionNumber: note.CurrentVersion,
			TitlePrev:     note.Title,
			ContentPrev:   note.Content,
			CreatedAt:     time.Now(),
		}
		if err := tx.Create(&version).Error; err != nil {
			return err
		}

		// 4) Обновить заметку: новый текст, is_verified=FALSE, version+1.
		now := time.Now()
		if err := tx.Model(&core.Note{}).Where("id = ?", note.ID).Updates(map[string]any{
			"title":           title,
			"content":         content,
			"is_verified":     false,
			"current_version": note.CurrentVersion + 1,
			"updated_at":      now,
		}).Error; err != nil {
			return err
		}

		// 5) При необходимости — заменить теги в той же транзакции.
		if replaceTags {
			if err := replaceNoteTagsTx(tx, note.ID, tagIDs); err != nil {
				return err
			}
		}

		// 6) Обрезать историю до 20.
		if err := trimVersions(tx, note.ID); err != nil {
			return err
		}

		note.Title, note.Content = title, content
		note.IsVerified = false
		note.CurrentVersion++
		note.UpdatedAt = now
		updated = note
		return nil
	})
	return updated, err
}

// replaceNoteTagsTx заменяет набор тегов заметки внутри переданной транзакции:
// удаляет старые привязки, вставляет новые (с дедупликацией).
func replaceNoteTagsTx(tx *gorm.DB, noteID int64, tagIDs []int64) error {
	if err := tx.Where("note_id = ?", noteID).Delete(&core.NoteTag{}).Error; err != nil {
		return err
	}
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
}

// trimVersions удаляет самые старые версии, оставляя 20 последних.
func trimVersions(tx *gorm.DB, noteID int64) error {
	var count int64
	if err := tx.Model(&core.NoteVersion{}).Where("note_id = ?", noteID).Count(&count).Error; err != nil {
		return err
	}
	excess := count - int64(core.MaxVersionsPerNote)
	if excess <= 0 {
		return nil
	}
	var oldIDs []int64
	if err := tx.Model(&core.NoteVersion{}).
		Where("note_id = ?", noteID).
		Order("version_number ASC").
		Limit(int(excess)).
		Pluck("id", &oldIDs).Error; err != nil {
		return err
	}
	if len(oldIDs) == 0 {
		return nil
	}
	return tx.Where("id IN ?", oldIDs).Delete(&core.NoteVersion{}).Error
}
