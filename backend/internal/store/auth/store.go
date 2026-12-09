package auth

import "gorm.io/gorm"

// Store — «кладовщик» для пользователей и сессий.
// Работает с БД через GORM, бизнес-правил не содержит.
type Store struct {
	db *gorm.DB
}

// New создаёт хранилище поверх общего подключения к БД.
func New(db *gorm.DB) *Store {
	return &Store{db: db}
}