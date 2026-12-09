package auth

import (
	"context"
	"errors"
	"time"

	"github.com/kleveres/NotebyNote/backend/internal/core"
	"gorm.io/gorm"
)

// CreateSession сохраняет сессию (хеш токена уже посчитан в сервисе).
func (s *Store) CreateSession(ctx context.Context, tokenHash string, userID int64, expiresAt time.Time) error {
	return s.db.WithContext(ctx).Create(&core.Session{
		TokenHash: tokenHash,
		UserID:    userID,
		ExpiresAt: expiresAt,
	}).Error
}

// FindUserBySession ищет пользователя по хешу токена (только неистёкшие).
// Заблокированный пользователь не допускается: возвращается core.ErrBanned,
// чтобы middleware отдал 403 account_banned (ТЗ 2.2.1).
func (s *Store) FindUserBySession(ctx context.Context, tokenHash string) (core.User, error) {
	var user core.User
	err := s.db.WithContext(ctx).
		Joins("JOIN sessions ON sessions.user_id = users.id").
		Where("sessions.token_hash = ? AND sessions.expires_at > ?", tokenHash, time.Now()).
		First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return core.User{}, core.ErrUnauthorized
	}
	if err != nil {
		return core.User{}, err
	}
	if user.IsBanned {
		return core.User{}, core.ErrBanned
	}
	return user, nil
}

// DeleteSession удаляет сессию (логаут).
func (s *Store) DeleteSession(ctx context.Context, tokenHash string) error {
	return s.db.WithContext(ctx).Where("token_hash = ?", tokenHash).Delete(&core.Session{}).Error
}

// DeleteUserSessions удаляет все сессии пользователя (например, при бане).
func (s *Store) DeleteUserSessions(ctx context.Context, userID int64) error {
	return s.db.WithContext(ctx).Where("user_id = ?", userID).Delete(&core.Session{}).Error
}
