package note

import (
	"context"
	"errors"
	"time"

	"github.com/kleveres/NotebyNote/backend/internal/core"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// GetCollaborator возвращает запись о доступе пользователя к заметке.
// Если доступа нет — core.ErrNotFound.
func (s *Store) GetCollaborator(ctx context.Context, noteID, userID int64) (core.Collaborator, error) {
	var c core.Collaborator
	err := s.db.WithContext(ctx).
		Where("note_id = ? AND user_id = ?", noteID, userID).
		First(&c).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return core.Collaborator{}, core.ErrNotFound
	}
	return c, err
}

// ListCollaborators возвращает приглашённых пользователей заметки.
func (s *Store) ListCollaborators(ctx context.Context, noteID int64) ([]core.Collaborator, error) {
	var list []core.Collaborator
	err := s.db.WithContext(ctx).
		Where("note_id = ?", noteID).
		Order("granted_at ASC").
		Find(&list).Error
	return list, err
}

// AddCollaborator выполняет транзакцию T5 (выдача доступа):
// блокировка заметки, проверки прав/статуса/лимита, upsert доступа,
// перевод private → shared.
func (s *Store) AddCollaborator(ctx context.Context, noteID, authorID, targetUserID int64, permission string) (core.Note, error) {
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
			return core.ErrForbidden
		}
		if targetUserID == note.AuthorID {
			return core.ErrSelfCollaborator
		}

		// Целевой пользователь должен существовать.
		var exists int64
		if err := tx.Model(&core.User{}).Where("id = ?", targetUserID).Count(&exists).Error; err != nil {
			return err
		}
		if exists == 0 {
			return core.ErrNotFound
		}

		// Уже есть доступ? Тогда просто обновим право.
		var current core.Collaborator
		err := tx.Where("note_id = ? AND user_id = ?", noteID, targetUserID).First(&current).Error
		switch {
		case err == nil:
			if err := tx.Model(&core.Collaborator{}).
				Where("note_id = ? AND user_id = ?", noteID, targetUserID).
				Update("permission", permission).Error; err != nil {
				return err
			}
		case errors.Is(err, gorm.ErrRecordNotFound):
			var count int64
			if err := tx.Model(&core.Collaborator{}).Where("note_id = ?", noteID).Count(&count).Error; err != nil {
				return err
			}
			if count >= int64(core.MaxCollaborators) {
				return core.ErrCollaboratorLimit
			}
			if err := tx.Create(&core.Collaborator{
				NoteID:     noteID,
				UserID:     targetUserID,
				Permission: permission,
				GrantedAt:  time.Now(),
			}).Error; err != nil {
				return err
			}
		default:
			return err
		}

		// private → shared: заметка становится непроверенной и попадает в очередь модерации.
		now := time.Now()
		if note.Status == core.StatusPrivate {
			if err := tx.Model(&core.Note{}).Where("id = ?", note.ID).
				Updates(map[string]any{
					"status":      core.StatusShared,
					"is_verified": false,
					"updated_at":  now,
				}).Error; err != nil {
				return err
			}
			note.Status = core.StatusShared
			note.IsVerified = false
			note.UpdatedAt = now
		}
		updated = note
		return nil
	})
	return updated, err
}

// RemoveCollaborator выполняет транзакцию T5 (отзыв доступа конкретного участника).
// Если участников не осталось — заметка возвращается в private.
func (s *Store) RemoveCollaborator(ctx context.Context, noteID, authorID, targetUserID int64) (core.Note, error) {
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
		res := tx.Where("note_id = ? AND user_id = ?", noteID, targetUserID).
			Delete(&core.Collaborator{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return core.ErrNotFound
		}
		if err := demoteIfEmpty(tx, &note); err != nil {
			return err
		}
		updated = note
		return nil
	})
	return updated, err
}

// RemoveAllCollaborators выполняет транзакцию T5 (полное закрытие доступа → private).
func (s *Store) RemoveAllCollaborators(ctx context.Context, noteID, authorID int64) (core.Note, error) {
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
			return core.ErrForbidden
		}
		if err := tx.Where("note_id = ?", noteID).Delete(&core.Collaborator{}).Error; err != nil {
			return err
		}
		now := time.Now()
		if err := tx.Model(&core.Note{}).Where("id = ?", note.ID).
			Updates(map[string]any{
				"status":      core.StatusPrivate,
				"is_verified": false,
				"updated_at":  now,
			}).Error; err != nil {
			return err
		}
		note.Status = core.StatusPrivate
		note.IsVerified = false
		note.UpdatedAt = now
		updated = note
		return nil
	})
	return updated, err
}

// demoteIfEmpty переводит shared-заметку в private, если у неё не осталось участников.
func demoteIfEmpty(tx *gorm.DB, note *core.Note) error {
	var remaining int64
	if err := tx.Model(&core.Collaborator{}).Where("note_id = ?", note.ID).Count(&remaining).Error; err != nil {
		return err
	}
	if remaining > 0 || note.Status != core.StatusShared {
		return nil
	}
	now := time.Now()
	if err := tx.Model(&core.Note{}).Where("id = ?", note.ID).
		Updates(map[string]any{
			"status":      core.StatusPrivate,
			"is_verified": false,
			"updated_at":  now,
		}).Error; err != nil {
		return err
	}
	note.Status = core.StatusPrivate
	note.IsVerified = false
	note.UpdatedAt = now
	return nil
}
