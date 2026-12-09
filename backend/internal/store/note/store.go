package note

import (
	"gorm.io/gorm"
)

// Store — «кладовщик» для заметок и их версий.
type Store struct {
	db *gorm.DB
}

func New(db *gorm.DB) *Store {
	return &Store{db: db}
}