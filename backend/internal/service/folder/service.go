package folder

import (
	"context"
	"strings"

	"github.com/kleveres/NotebyNote/backend/internal/core"
	folderstore "github.com/kleveres/NotebyNote/backend/internal/store/folder"
)

// Service — бизнес-логика папок.
type Service struct {
	store *folderstore.Store
}

func New(store *folderstore.Store) *Service {
	return &Service{store: store}
}

func (s *Service) List(ctx context.Context, user core.User) ([]core.Folder, error) {
	return s.store.ListByOwner(ctx, user.ID)
}

func (s *Service) Create(ctx context.Context, user core.User, name string) (core.Folder, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 100 {
		return core.Folder{}, core.ValidationError{Message: "имя папки должно быть от 1 до 100 символов"}
	}
	folder := &core.Folder{OwnerID: user.ID, Name: name}
	if err := s.store.Create(ctx, folder); err != nil {
		return core.Folder{}, err
	}
	return *folder, nil
}

func (s *Service) Rename(ctx context.Context, user core.User, id int64, name string) (core.Folder, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 100 {
		return core.Folder{}, core.ValidationError{Message: "имя папки должно быть от 1 до 100 символов"}
	}
	folder, err := s.store.FindByID(ctx, id)
	if err != nil {
		return core.Folder{}, err
	}
	if folder.OwnerID != user.ID {
		return core.Folder{}, core.ErrForbidden
	}
	if err := s.store.Rename(ctx, &folder, name); err != nil {
		return core.Folder{}, err
	}
	folder.Name = name
	return folder, nil
}

func (s *Service) Delete(ctx context.Context, user core.User, id int64) error {
	folder, err := s.store.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if folder.OwnerID != user.ID {
		return core.ErrForbidden
	}
	return s.store.Delete(ctx, id)
}