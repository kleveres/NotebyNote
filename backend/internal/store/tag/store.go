package tag

import (
	"context"
	"strings"

	"github.com/kleveres/NotebyNote/backend/internal/core"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Store — «кладовщик» для тегов.
type Store struct {
	db *gorm.DB
}

func New(db *gorm.DB) *Store {
	return &Store{db: db}
}

// normalize приводит имя тега к виду по ТЗ: lower(trim(name)).
func normalize(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

// List возвращает все теги по алфавиту.
func (s *Store) List(ctx context.Context) ([]core.Tag, error) {
	var tags []core.Tag
	err := s.db.WithContext(ctx).Order("name ASC").Find(&tags).Error
	return tags, err
}

// EnsureByNames возвращает id тегов по именам, создавая недостающие.
// Имена нормализуются (lower + trim), пустые отбрасываются.
func (s *Store) EnsureByNames(ctx context.Context, names []string) ([]int64, error) {
	clean := make([]string, 0, len(names))
	seen := make(map[string]struct{}, len(names))
	for _, raw := range names {
		n := normalize(raw)
		if n == "" {
			continue
		}
		if _, dup := seen[n]; dup {
			continue
		}
		seen[n] = struct{}{}
		clean = append(clean, n)
	}
	if len(clean) == 0 {
		return nil, nil
	}

	ids := make([]int64, 0, len(clean))
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, name := range clean {
			var tag core.Tag
			// INSERT ... ON CONFLICT DO NOTHING, затем SELECT — идемпотентно.
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).
				Create(&core.Tag{Name: name}).Error; err != nil {
				return err
			}
			if err := tx.Where("name = ?", name).First(&tag).Error; err != nil {
				return err
			}
			ids = append(ids, tag.ID)
		}
		return nil
	})
	return ids, err
}

// ListByNote возвращает теги заметки по алфавиту.
func (s *Store) ListByNote(ctx context.Context, noteID int64) ([]core.Tag, error) {
	var tags []core.Tag
	err := s.db.WithContext(ctx).
		Joins("JOIN note_tags nt ON nt.tag_id = tags.id").
		Where("nt.note_id = ?", noteID).
		Order("tags.name ASC").
		Find(&tags).Error
	return tags, err
}
