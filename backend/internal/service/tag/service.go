package tag

import (
	"context"
	"strings"

	"github.com/kleveres/NotebyNote/backend/internal/core"
	tagstore "github.com/kleveres/NotebyNote/backend/internal/store/tag"
)

// Service — бизнес-логика тегов.
type Service struct {
	store *tagstore.Store
}

func New(store *tagstore.Store) *Service {
	return &Service{store: store}
}

// List возвращает все теги.
func (s *Service) List(ctx context.Context) ([]core.Tag, error) {
	return s.store.List(ctx)
}

// Resolve проверяет имена тегов и возвращает их id (создавая недостающие).
// Правила: не более 10 тегов, каждое имя 1..40 символов после trim.
func (s *Service) Resolve(ctx context.Context, names []string) ([]int64, error) {
	clean := make([]string, 0, len(names))
	for _, raw := range names {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		if len([]rune(name)) > core.MaxTagNameLen {
			return nil, core.ValidationError{Message: "имя тега не более 40 символов"}
		}
		clean = append(clean, name)
	}
	if len(clean) > core.MaxTagsPerNote {
		return nil, core.ValidationError{Message: "не более 10 тегов на заметку"}
	}
	return s.store.EnsureByNames(ctx, clean)
}

// ListByNote возвращает теги заметки.
func (s *Service) ListByNote(ctx context.Context, noteID int64) ([]core.Tag, error) {
	return s.store.ListByNote(ctx, noteID)
}
