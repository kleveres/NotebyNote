package auth

import (
	"context"
	"errors"

	"github.com/kleveres/NotebyNote/backend/internal/core"
	"gorm.io/gorm"
)

// FindByNickname ищет пользователя по никнейму (для входа).
func (s *Store) FindByNickname(ctx context.Context, nickname string) (core.User, error) {
	var user core.User
	err := s.db.WithContext(ctx).Where("nickname = ?", nickname).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return core.User{}, core.ErrNotFound
	}
	if err != nil {
		return core.User{}, err
	}
	return user, nil
}

// FindByID ищет пользователя по id.
func (s *Store) FindByID(ctx context.Context, id int64) (core.User, error) {
	var user core.User
	err := s.db.WithContext(ctx).Where("id = ?", id).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return core.User{}, core.ErrNotFound
	}
	if err != nil {
		return core.User{}, err
	}
	return user, nil
}

// UpdateLastLoginIP обновляет IP последнего входа.
func (s *Store) UpdateLastLoginIP(ctx context.Context, userID int64, ip string) error {
	return s.db.WithContext(ctx).Model(&core.User{}).
		Where("id = ?", userID).
		Update("last_login_ip", ip).Error
}