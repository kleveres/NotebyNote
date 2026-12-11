package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/kleveres/NotebyNote/backend/internal/core"
	authstore "github.com/kleveres/NotebyNote/backend/internal/store/auth"
	"golang.org/x/crypto/bcrypt"
)

// SessionTTL — срок жизни сессии по умолчанию (в проде берётся из config).
const SessionTTL = 7 * 24 * time.Hour

// minPasswordLen — минимальная длина пароля по ТЗ.
const minPasswordLen = 8

// Service — бизнес-логика аутентификации.
type Service struct {
	store *authstore.Store
	ttl   time.Duration
}

// New создаёт сервис поверх хранилища.
func New(store *authstore.Store, ttl time.Duration) *Service {
	if ttl <= 0 {
		ttl = SessionTTL
	}
	return &Service{store: store, ttl: ttl}
}

// Register создаёт нового пользователя.
func (s *Service) Register(ctx context.Context, nickname, email, password, ip string) (core.User, error) {
	nickname = strings.TrimSpace(nickname)
	email = strings.ToLower(strings.TrimSpace(email))

	if err := validateNickname(nickname); err != nil {
		return core.User{}, err
	}
	if err := validateEmail(email); err != nil {
		return core.User{}, err
	}
	if len(password) < minPasswordLen {
		return core.User{}, core.ValidationError{Message: "пароль должен быть не короче 8 символов"}
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return core.User{}, err
	}

	user := &core.User{
		Nickname:       nickname,
		Email:          email,
		PasswordHash:   string(hash),
		Role:           core.RoleUser,
		StrikesCount:   0,
		IsBanned:       false,
		RegistrationIP: ip,
	}
	if err := s.store.RegisterUser(ctx, user); err != nil {
		return core.User{}, err
	}
	return *user, nil
}

// Login проверяет учётные данные, бан, обновляет IP и создаёт сессию.
func (s *Service) Login(ctx context.Context, nickname, password, ip string) (core.User, string, error) {
	user, err := s.store.FindByNickname(ctx, strings.TrimSpace(nickname))
	if err != nil {
		if errors.Is(err, core.ErrNotFound) {
			return core.User{}, "", core.ErrUnauthorized
		}
		return core.User{}, "", err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return core.User{}, "", core.ErrUnauthorized
	}

	if user.IsBanned {
		return core.User{}, "", core.ErrBanned
	}

	if err := s.store.UpdateLastLoginIP(ctx, user.ID, ip); err != nil {
		return core.User{}, "", err
	}

	token, tokenHash, err := newSessionToken()
	if err != nil {
		return core.User{}, "", err
	}
	expiresAt := time.Now().Add(s.ttl)
	if err := s.store.CreateSession(ctx, tokenHash, user.ID, expiresAt); err != nil {
		return core.User{}, "", err
	}

	return user, token, nil
}

// Logout удаляет сессию по токену.
func (s *Service) Logout(ctx context.Context, token string) error {
	hash := hashToken(token)
	if hash == "" {
		return nil
	}
	return s.store.DeleteSession(ctx, hash)
}

// CurrentUser возвращает пользователя по токену или core.ErrUnauthorized.
func (s *Service) CurrentUser(ctx context.Context, token string) (core.User, error) {
	hash := hashToken(token)
	if hash == "" {
		return core.User{}, core.ErrUnauthorized
	}
	return s.store.FindUserBySession(ctx, hash)
}

func validateNickname(nickname string) error {
	if len(nickname) < 3 || len(nickname) > 50 {
		return core.ValidationError{Message: "никнейм должен быть от 3 до 50 символов"}
	}
	return nil
}

func validateEmail(email string) error {
	if !strings.Contains(email, "@") || len(email) > 255 {
		return core.ValidationError{Message: "некорректный email"}
	}
	return nil
}

// newSessionToken генерирует случайный токен и его SHA-256 хеш (hex).
func newSessionToken() (string, string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", err
	}
	token := hex.EncodeToString(buf)
	return token, hashToken(token), nil
}

// hashToken считает SHA-256 (hex) от токена. Пустая строка — если токен пуст.
func hashToken(token string) string {
	if token == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}