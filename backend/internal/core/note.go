package core

import "time"

const (
	StatusPrivate = "private"
	StatusShared  = "shared"
	StatusBlocked = "blocked"

	PermissionRead = "read"
	PermissionEdit = "edit"

	MaxTitleLen   = 200
	MaxContentLen = 50000
	MaxTagNameLen = 40
)

// Note — актуальное состояние заметки.
type Note struct {
	ID             int64     `gorm:"column:id;primaryKey"`
	AuthorID       int64     `gorm:"column:author_id;not null;index"`
	FolderID       *int64    `gorm:"column:folder_id;index"`
	Title          string    `gorm:"column:title;size:200;not null"`
	Content        string    `gorm:"column:content;type:text;not null"`
	Status         string    `gorm:"column:status;size:10;not null;default:private"`
	IsVerified     bool      `gorm:"column:is_verified;not null;default:false"`
	BlockReason    *string   `gorm:"column:block_reason;size:500"`
	CurrentVersion int       `gorm:"column:current_version;not null;default:1"`
	CreatedAt      time.Time `gorm:"column:created_at;not null"`
	UpdatedAt      time.Time `gorm:"column:updated_at;not null"`
}

func (Note) TableName() string { return "notes" }

// NoteVersion — сохранённая копия заголовка и текста перед правкой.
type NoteVersion struct {
	ID            int64     `gorm:"column:id;primaryKey"`
	NoteID        int64     `gorm:"column:note_id;not null;index"`
	EditorID      *int64    `gorm:"column:editor_id"`
	VersionNumber int       `gorm:"column:version_number;not null"`
	TitlePrev     string    `gorm:"column:title_prev;size:200;not null"`
	ContentPrev   string    `gorm:"column:content_prev;type:text;not null"`
	CreatedAt     time.Time `gorm:"column:created_at;not null"`
}

func (NoteVersion) TableName() string { return "note_versions" }

// Collaborator — право доступа пользователя к заметке.
type Collaborator struct {
	NoteID     int64     `gorm:"column:note_id;primaryKey"`
	UserID     int64     `gorm:"column:user_id;primaryKey"`
	Permission string    `gorm:"column:permission;size:10;not null;default:read"`
	GrantedAt  time.Time `gorm:"column:granted_at;not null"`
}

func (Collaborator) TableName() string { return "note_collaborators" }

// NoteTag — связка заметки и тега.
type NoteTag struct {
	NoteID int64 `gorm:"column:note_id;primaryKey"`
	TagID  int64 `gorm:"column:tag_id;primaryKey"`
}

func (NoteTag) TableName() string { return "note_tags" }