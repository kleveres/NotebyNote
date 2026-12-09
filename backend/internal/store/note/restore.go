package note

import (
	"context"
	"time"

	"github.com/kleveres/NotebyNote/backend/internal/core"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Restore выполняет транзакцию T4: сохранить текущее в историю, применить выбранную версию.
func (s *Store) Restore(ctx context.Context, noteID, authorID int64, versionNumber int) (core.Note, error) {
	var updated core.Note
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var note core.Note
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ?", noteID).First(&note).Error; err != nil {
			return core.ErrNotFound
		}
		if note.AuthorID != authorID {
			return core.ErrForbidden
		}
		if note.Status == core.StatusBlocked {
			return core.ErrNoteBlocked
		}

		var target core.NoteVersion
		if err := tx.Where("note_id = ? AND version_number = ?", noteID, versionNumber).
			First(&target).Error; err != nil {
			return core.ErrNotFound
		}

		backup := core.NoteVersion{
			NoteID:        note.ID,
			EditorID:      &authorID,
			VersionNumber: note.CurrentVersion,
			TitlePrev:     note.Title,
			ContentPrev:   note.Content,
			CreatedAt:     time.Now(),
		}
		if err := tx.Create(&backup).Error; err != nil {
			return err
		}

		now := time.Now()
		if err := tx.Model(&core.Note{}).Where("id = ?", note.ID).Updates(map[string]any{
			"title":           target.TitlePrev,
			"content":         target.ContentPrev,
			"is_verified":     false,
			"current_version": note.CurrentVersion + 1,
			"updated_at":      now,
		}).Error; err != nil {
			return err
		}
		if err := trimVersions(tx, note.ID); err != nil {
			return err
		}

		note.Title, note.Content = target.TitlePrev, target.ContentPrev
		note.IsVerified = false
		note.CurrentVersion++
		note.UpdatedAt = now
		updated = note
		return nil
	})
	return updated, err
}