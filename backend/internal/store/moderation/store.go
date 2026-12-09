package moderation

import (
	"context"
	"time"

	"github.com/kleveres/NotebyNote/backend/internal/core"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Store — доступ к данным для модерации.
type Store struct {
	db *gorm.DB
}

func New(db *gorm.DB) *Store {
	return &Store{db: db}
}

// ListNotes возвращает заметки в статусах shared и blocked (очередь модератора).
// filterVerified: nil — все, true — только проверенные, false — только непроверенные.
func (s *Store) ListNotes(ctx context.Context, filterVerified *bool, limit, offset int) ([]core.Note, int64, error) {
	q := s.db.WithContext(ctx).Model(&core.Note{}).
		Where("status IN ?", []string{core.StatusShared, core.StatusBlocked})
	if filterVerified != nil {
		q = q.Where("is_verified = ?", *filterVerified)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var notes []core.Note
	err := q.Order("updated_at DESC").Limit(limit).Offset(offset).Find(&notes).Error
	return notes, total, err
}

// Verify ставит is_verified = TRUE для shared-заметки.
func (s *Store) Verify(ctx context.Context, noteID int64) (core.Note, error) {
	var updated core.Note
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var note core.Note
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ?", noteID).First(&note).Error; err != nil {
			return core.ErrNotFound
		}
		if note.Status != core.StatusShared {
			return core.ErrInvalidState
		}
		if err := tx.Model(&core.Note{}).Where("id = ?", noteID).
			Updates(map[string]any{"is_verified": true, "updated_at": time.Now()}).Error; err != nil {
			return err
		}
		note.IsVerified = true
		updated = note
		return nil
	})
	return updated, err
}

// Block переводит shared-заметку в blocked, ставит причину и начисляет страйк автору.
// При strikes_count >= 3 автор блокируется (is_banned = TRUE), а его сессии удаляются.
func (s *Store) Block(ctx context.Context, noteID int64, reason string) (core.Note, error) {
	var updated core.Note
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var note core.Note
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ?", noteID).First(&note).Error; err != nil {
			return core.ErrNotFound
		}
		if note.Status != core.StatusShared {
			return core.ErrInvalidState
		}
		var author core.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ?", note.AuthorID).First(&author).Error; err != nil {
			return err
		}
		now := time.Now()
		if err := tx.Model(&core.Note{}).Where("id = ?", noteID).
			Updates(map[string]any{
				"status":       core.StatusBlocked,
				"block_reason": reason,
				"updated_at":   now,
			}).Error; err != nil {
			return err
		}
		strikes := author.StrikesCount + 1
		updates := map[string]any{"strikes_count": strikes}
		bannedNow := strikes >= 3
		if bannedNow {
			updates["is_banned"] = true
		}
		if err := tx.Model(&core.User{}).Where("id = ?", author.ID).Updates(updates).Error; err != nil {
			return err
		}
		if bannedNow {
			if err := tx.Where("user_id = ?", author.ID).Delete(&core.Session{}).Error; err != nil {
				return err
			}
		}
		note.Status = core.StatusBlocked
		note.BlockReason = &reason
		note.UpdatedAt = now
		updated = note
		return nil
	})
	return updated, err
}

// Unblock возвращает blocked-заметку в shared, очищает причину,
// ставит is_verified = TRUE и снимает страйк с автора (не ниже 0).
func (s *Store) Unblock(ctx context.Context, noteID int64) (core.Note, error) {
	var updated core.Note
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var note core.Note
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ?", noteID).First(&note).Error; err != nil {
			return core.ErrNotFound
		}
		if note.Status != core.StatusBlocked {
			return core.ErrInvalidState
		}
		var author core.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ?", note.AuthorID).First(&author).Error; err != nil {
			return err
		}
		now := time.Now()
		if err := tx.Model(&core.Note{}).Where("id = ?", noteID).
			Updates(map[string]any{
				"status":       core.StatusShared,
				"block_reason": nil,
				"is_verified":  true,
				"updated_at":   now,
			}).Error; err != nil {
			return err
		}
		strikes := author.StrikesCount - 1
		if strikes < 0 {
			strikes = 0
		}
		if err := tx.Model(&core.User{}).Where("id = ?", author.ID).
			Update("strikes_count", strikes).Error; err != nil {
			return err
		}
		note.Status = core.StatusShared
		note.BlockReason = nil
		note.IsVerified = true
		note.UpdatedAt = now
		updated = note
		return nil
	})
	return updated, err
}

// ListUsers возвращает всех пользователей (для панели модератора).
func (s *Store) ListUsers(ctx context.Context) ([]core.User, error) {
	var users []core.User
	err := s.db.WithContext(ctx).Order("id ASC").Find(&users).Error
	return users, err
}

// SetBanned ставит/снимает бан пользователя.
// При бане удаляются все активные сессии пользователя.
func (s *Store) SetBanned(ctx context.Context, userID int64, banned bool) (core.User, error) {
	var user core.User
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ?", userID).First(&user).Error; err != nil {
			return core.ErrNotFound
		}
		if err := tx.Model(&core.User{}).Where("id = ?", userID).
			Update("is_banned", banned).Error; err != nil {
			return err
		}
		if banned {
			if err := tx.Where("user_id = ?", userID).Delete(&core.Session{}).Error; err != nil {
				return err
			}
		}
		user.IsBanned = banned
		return nil
	})
	return user, err
}
