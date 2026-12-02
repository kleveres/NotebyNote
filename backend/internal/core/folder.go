package core

import "time"

// Ограничения, заданные в ТЗ.
const (
	MaxFoldersPerUser = 30
	MaxNotesPerUser   = 100
	MaxCollaborators  = 15
	MaxTagsPerNote    = 10
	MaxVersionsPerNote = 20
)

// Folder — одноуровневая папка пользователя для группировки заметок.
type Folder struct {
	ID        int64     `gorm:"column:id;primaryKey"`
	OwnerID   int64     `gorm:"column:owner_id;not null;index"`
	Name      string    `gorm:"column:name;size:100;not null"`
	CreatedAt time.Time `gorm:"column:created_at;not null"`
}

func (Folder) TableName() string { return "folders" }