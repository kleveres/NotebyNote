package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/kleveres/NotebyNote/backend/config"
	"github.com/kleveres/NotebyNote/backend/internal/core"
	"github.com/kleveres/NotebyNote/backend/internal/migrate"
	"github.com/kleveres/NotebyNote/backend/pkg/postgres"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

const demoPassword = "password123"

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	cfg := config.FromEnv()
	pg, err := postgres.New(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("seed: connect: %v", err)
	}
	defer func() { _ = pg.Close() }()

	if err := migrate.Up(ctx, pg.DB); err != nil {
		log.Fatalf("seed: migrate: %v", err)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(demoPassword), bcrypt.DefaultCost)
	if err != nil {
		log.Fatalf("seed: bcrypt: %v", err)
	}

	s := &seeder{db: pg.DB, hash: string(hash)}

	if _, err := s.ensureUser("demo_mod", "demo_mod@example.com", core.RoleModerator, false, 0); err != nil {
		log.Fatalf("seed: mod: %v", err)
	}
	author, err := s.ensureUser("demo_user", "demo_user@example.com", core.RoleUser, false, 0)
	if err != nil {
		log.Fatalf("seed: author: %v", err)
	}
	colleague, err := s.ensureUser("demo_colleague", "demo_colleague@example.com", core.RoleUser, false, 0)
	if err != nil {
		log.Fatalf("seed: colleague: %v", err)
	}
	banned, err := s.ensureUser("demo_banned", "demo_banned@example.com", core.RoleUser, true, 3)
	if err != nil {
		log.Fatalf("seed: banned: %v", err)
	}

	folderWork, err := s.ensureFolder(author.ID, "Работа")
	if err != nil {
		log.Fatalf("seed: folder work: %v", err)
	}
	if _, err := s.ensureFolder(author.ID, "Личное"); err != nil {
		log.Fatalf("seed: folder personal: %v", err)
	}
	s.ensureTags([]string{"учёба", "работа", "важное", "идеи"})

	notePrivate, err := s.ensureNote(author.ID, &folderWork.ID, "[DEMO] Список целей на неделю", core.StatusPrivate, false, nil, 2, []string{"работа", "важное"})
	if err != nil {
		log.Fatalf("seed: note private: %v", err)
	}
	if err := s.ensureVersion(notePrivate.ID, author.ID, 1, "[DEMO] Цели (черновик)", "Черновой вариант списка целей."); err != nil {
		log.Fatalf("seed: version: %v", err)
	}

	noteQueue, err := s.ensureNote(author.ID, &folderWork.ID, "[DEMO] Конспект по реляционным БД", core.StatusShared, false, nil, 2, []string{"учёба"})
	if err != nil {
		log.Fatalf("seed: note queue: %v", err)
	}

	noteShared, err := s.ensureNote(author.ID, nil, "[DEMO] Чек-лист подготовки к защите", core.StatusShared, true, nil, 2, []string{"учёба", "работа"})
	if err != nil {
		log.Fatalf("seed: note shared: %v", err)
	}
	if err := s.ensureCollaborator(noteShared.ID, colleague.ID, core.PermissionEdit); err != nil {
		log.Fatalf("seed: collab: %v", err)
	}

	reason := "нецензурное выражение в заголовке"
	noteBlocked, err := s.ensureNote(author.ID, nil, "[DEMO] Заблокированная заметка", core.StatusBlocked, false, &reason, 1, []string{"идеи"})
	if err != nil {
		log.Fatalf("seed: note blocked: %v", err)
	}

	if _, err := s.ensureNote(banned.ID, nil, "[DEMO] Приватка забаненного", core.StatusPrivate, false, nil, 1, nil); err != nil {
		log.Fatalf("seed: note banned: %v", err)
	}

	fmt.Println("===== DEMO SEED READY =====")
	fmt.Printf("Пароль всех демо-пользователей: %s\n", demoPassword)
	fmt.Println("  модератор : demo_mod        (role=moderator)")
	fmt.Printf("  автор     : demo_user       (id=%d)\n", author.ID)
	fmt.Printf("  соавтор   : demo_colleague  (id=%d, edit на чек-лист)\n", colleague.ID)
	fmt.Println("  забанен   : demo_banned     (is_banned=true, strikes=3)")
	fmt.Println("Заметки:")
	fmt.Printf("  [id=%d] private  (с историей версий)\n", notePrivate.ID)
	fmt.Printf("  [id=%d] shared   is_verified=false  <-- в очереди MCP-модерации\n", noteQueue.ID)
	fmt.Printf("  [id=%d] shared   is_verified=true   (с соавтором)\n", noteShared.ID)
	fmt.Printf("  [id=%d] blocked  (причина: %s)\n", noteBlocked.ID, reason)
}

type seeder struct {
	db   *gorm.DB
	hash string
}

func (s *seeder) ensureUser(nickname, email, role string, banned bool, strikes int) (core.User, error) {
	var u core.User
	err := s.db.Where("email = ?", email).First(&u).Error
	if err == nil {
		return u, nil
	}
	if err != gorm.ErrRecordNotFound {
		return core.User{}, err
	}
	u = core.User{
		Nickname:       nickname,
		Email:          email,
		PasswordHash:   s.hash,
		Role:           role,
		StrikesCount:   strikes,
		IsBanned:       banned,
		RegistrationIP: "127.0.0.1",
		CreatedAt:      time.Now(),
	}
	if err := s.db.Create(&u).Error; err != nil {
		return core.User{}, err
	}
	return u, nil
}

func (s *seeder) ensureFolder(ownerID int64, name string) (core.Folder, error) {
	var f core.Folder
	err := s.db.Where("owner_id = ? AND lower(name) = lower(?)", ownerID, name).First(&f).Error
	if err == nil {
		return f, nil
	}
	if err != gorm.ErrRecordNotFound {
		return core.Folder{}, err
	}
	f = core.Folder{OwnerID: ownerID, Name: name, CreatedAt: time.Now()}
	if err := s.db.Create(&f).Error; err != nil {
		return core.Folder{}, err
	}
	return f, nil
}

func (s *seeder) ensureTags(names []string) {
	for _, n := range names {
		var t core.Tag
		if err := s.db.Where("name = ?", n).First(&t).Error; err == nil {
			continue
		}
		_ = s.db.Create(&core.Tag{Name: n}).Error
	}
}

func (s *seeder) ensureNote(authorID int64, folderID *int64, title, status string, verified bool, blockReason *string, currVer int, tagNames []string) (core.Note, error) {
	var n core.Note
	err := s.db.Where("author_id = ? AND title = ?", authorID, title).First(&n).Error
	if err != nil && err != gorm.ErrRecordNotFound {
		return core.Note{}, err
	}
	if err == gorm.ErrRecordNotFound {
		now := time.Now()
		n = core.Note{
			AuthorID: authorID, FolderID: folderID, Title: title,
			Content:        "Текст демонстрационной заметки: " + title,
			Status:         status,
			IsVerified:     verified,
			BlockReason:    blockReason,
			CurrentVersion: currVer,
			CreatedAt:      now,
			UpdatedAt:      now,
		}
		if err := s.db.Create(&n).Error; err != nil {
			return core.Note{}, err
		}
	}
	for _, tn := range tagNames {
		var tg core.Tag
		if err := s.db.Where("name = ?", tn).First(&tg).Error; err != nil {
			continue
		}
		var cnt int64
		s.db.Model(&core.NoteTag{}).Where("note_id = ? AND tag_id = ?", n.ID, tg.ID).Count(&cnt)
		if cnt == 0 {
			_ = s.db.Create(&core.NoteTag{NoteID: n.ID, TagID: tg.ID}).Error
		}
	}
	return n, nil
}

func (s *seeder) ensureVersion(noteID, editorID int64, ver int, titlePrev, contentPrev string) error {
	var cnt int64
	if err := s.db.Model(&core.NoteVersion{}).Where("note_id = ? AND version_number = ?", noteID, ver).Count(&cnt).Error; err != nil {
		return err
	}
	if cnt > 0 {
		return nil
	}
	v := core.NoteVersion{
		NoteID: noteID, EditorID: &editorID, VersionNumber: ver,
		TitlePrev: titlePrev, ContentPrev: contentPrev, CreatedAt: time.Now(),
	}
	return s.db.Create(&v).Error
}

func (s *seeder) ensureCollaborator(noteID, userID int64, permission string) error {
	var cnt int64
	if err := s.db.Model(&core.Collaborator{}).Where("note_id = ? AND user_id = ?", noteID, userID).Count(&cnt).Error; err != nil {
		return err
	}
	if cnt > 0 {
		return nil
	}
	return s.db.Create(&core.Collaborator{
		NoteID: noteID, UserID: userID, Permission: permission, GrantedAt: time.Now(),
	}).Error
}