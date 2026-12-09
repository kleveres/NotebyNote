package migrate

import (
	"context"
	"fmt"

	"github.com/kleveres/NotebyNote/backend/internal/core"
	"gorm.io/gorm"
)

// Up создаёт/обновляет схему: AutoMigrate по моделям + SQL-ограничения из ТЗ.
func Up(ctx context.Context, db *gorm.DB) error {
	if err := db.WithContext(ctx).AutoMigrate(
		&core.User{},
		&core.Folder{},
		&core.Tag{},
		&core.Note{},
		&core.NoteVersion{},
		&core.Collaborator{},
		&core.NoteTag{},
		&core.Session{},
	); err != nil {
		return fmt.Errorf("auto migrate: %w", err)
	}
	if err := applyConstraints(ctx, db); err != nil {
		return fmt.Errorf("apply constraints: %w", err)
	}
	return nil
}
