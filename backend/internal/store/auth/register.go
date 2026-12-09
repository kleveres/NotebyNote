package auth

import (
	"context"
	"errors"
	"time"

	"github.com/kleveres/NotebyNote/backend/internal/core"
	"gorm.io/gorm"
)

// Конфликты регистрации.
var (
	ErrNicknameTaken = errors.New("nickname already taken")
	ErrEmailTaken    = errors.New("email already taken")
	ErrTooManyIP     = errors.New("too many registrations from this ip")
)

const (
	registrationWindow   = 24 * time.Hour
	maxRegistrationsPerIP = 3
)

// RegisterUser выполняет транзакцию T1: лимит IP, уникальность, вставка — атомарно.
func (s *Store) RegisterUser(ctx context.Context, user *core.User) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var recent int64
		if err := tx.Model(&core.User{}).
			Where("registration_ip = ? AND created_at > ?", user.RegistrationIP, time.Now().Add(-registrationWindow)).
			Count(&recent).Error; err != nil {
			return err
		}
		if recent >= maxRegistrationsPerIP {
			return ErrTooManyIP
		}

		if err := tx.Model(&core.User{}).Where("nickname = ?", user.Nickname).Count(&recent).Error; err != nil {
			return err
		}
		if recent > 0 {
			return ErrNicknameTaken
		}

		if err := tx.Model(&core.User{}).Where("email = ?", user.Email).Count(&recent).Error; err != nil {
			return err
		}
		if recent > 0 {
			return ErrEmailTaken
		}

		user.CreatedAt = time.Now()
		return tx.Create(user).Error
	})
}