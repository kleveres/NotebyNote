package core

import "time"

// Session — серверная сессия пользователя (cookie-аутентификация).
type Session struct {
	TokenHash string    `gorm:"column:token_hash;primaryKey;size:64"`
	UserID    int64     `gorm:"column:user_id;not null;index"`
	ExpiresAt time.Time `gorm:"column:expires_at;not null;index"`
}

func (Session) TableName() string { return "sessions" }