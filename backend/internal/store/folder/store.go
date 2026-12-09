package folder

import (
	"context"
	"errors"
	"time"

	"github.com/kleveres/NotebyNote/backend/internal/core"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ErrNameTaken — конфликт: папка с таким именем уже есть у пользователя.
var ErrNameTaken = errors.New("folder name already taken")

// Store — «кладовщик» для папок.
type Store struct {
	db *gorm.DB
}

func New(db *gorm.DB) *Store {
	return &Store{db: db}
}

// ListByOwner возвращает папки пользователя.
func (s *Store) ListByOwner(ctx context.Context, ownerID int64) ([]core.Folder, error) {
	var folders []core.Folder
	err := s.db.WithContext(ctx).
		Where("owner_id = ?", ownerID).
		Order("created_at DESC").
		Find(&folders).Error
	return folders, err
}

// CountByOwner считает папки пользователя (для лимита 30).
func (s *Store) CountByOwner(ctx context.Context, ownerID int64) (int64, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&core.Folder{}).
		Where("owner_id = ?", ownerID).
		Count(&count).Error
	return count, err
}

// Create создаёт папку в транзакции: блокировка владельца, лимит + уникальность + вставка.
func (s *Store) Create(ctx context.Context, folder *core.Folder) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Блокировка строки владельца — сериализует проверку лимита папок.
		var owner core.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ?", folder.OwnerID).First(&owner).Error; err != nil {
			return err
		}
		var count int64
		if err := tx.Model(&core.Folder{}).Where("owner_id = ?", folder.OwnerID).Count(&count).Error; err != nil {
			return err
		}
		if count >= core.MaxFoldersPerUser {
			return core.ErrLimitExceeded
		}
		var dup int64
		if err := tx.Model(&core.Folder{}).
			Where("owner_id = ? AND lower(name) = lower(?)", folder.OwnerID, folder.Name).
			Count(&dup).Error; err != nil {
			return err
		}
		if dup > 0 {
			return ErrNameTaken
		}
		folder.CreatedAt = time.Now()
		return tx.Create(folder).Error
	})
}

// FindByID возвращает папку по id.
func (s *Store) FindByID(ctx context.Context, id int64) (core.Folder, error) {
	var folder core.Folder
	err := s.db.WithContext(ctx).Where("id = ?", id).First(&folder).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return core.Folder{}, core.ErrNotFound
	}
	return folder, err
}

// Rename переименовывает папку (с проверкой уникальности).
func (s *Store) Rename(ctx context.Context, folder *core.Folder, newName string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var dup int64
		if err := tx.Model(&core.Folder{}).
			Where("owner_id = ? AND lower(name) = lower(?) AND id <> ?", folder.OwnerID, newName, folder.ID).
			Count(&dup).Error; err != nil {
			return err
		}
		if dup > 0 {
			return ErrNameTaken
		}
		return tx.Model(&core.Folder{}).Where("id = ?", folder.ID).
			Update("name", newName).Error
	})
}

// Delete удаляет папку (заметки внутри удалятся каскадно).
func (s *Store) Delete(ctx context.Context, id int64) error {
	return s.db.WithContext(ctx).Where("id = ?", id).Delete(&core.Folder{}).Error
}
