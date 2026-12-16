package app

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/kleveres/NotebyNote/backend/config"
	httpcontroller "github.com/kleveres/NotebyNote/backend/internal/controller/http"
	"github.com/kleveres/NotebyNote/backend/internal/migrate"
	authservice "github.com/kleveres/NotebyNote/backend/internal/service/auth"
	folderservice "github.com/kleveres/NotebyNote/backend/internal/service/folder"
	moderationservice "github.com/kleveres/NotebyNote/backend/internal/service/moderation"
	noteservice "github.com/kleveres/NotebyNote/backend/internal/service/note"
	tagservice "github.com/kleveres/NotebyNote/backend/internal/service/tag"
	authstore "github.com/kleveres/NotebyNote/backend/internal/store/auth"
	folderstore "github.com/kleveres/NotebyNote/backend/internal/store/folder"
	modstore "github.com/kleveres/NotebyNote/backend/internal/store/moderation"
	notestore "github.com/kleveres/NotebyNote/backend/internal/store/note"
	tagstore "github.com/kleveres/NotebyNote/backend/internal/store/tag"
	"github.com/kleveres/NotebyNote/backend/pkg/postgres"
)

// New собирает приложение: подключение к БД, миграции, роутер.
// Возвращает HTTP-сервер и функцию освобождения ресурсов.
func New(ctx context.Context, cfg config.Config, log *slog.Logger) (*http.Server, func() error, error) {
	connection, err := postgres.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, nil, err
	}

	if err := migrate.Up(ctx, connection.DB); err != nil {
		_ = connection.Close()
		return nil, nil, fmt.Errorf("run migrations: %w", err)
	}

	authStore := authstore.New(connection.DB)
	authSvc := authservice.New(authStore, cfg.SessionTTL)

	folderStore := folderstore.New(connection.DB)
	folderSvc := folderservice.New(folderStore)

	tagStore := tagstore.New(connection.DB)
	tagSvc := tagservice.New(tagStore)

	noteStore := notestore.New(connection.DB)
	noteSvc := noteservice.New(noteStore, tagSvc)
	collaboratorSvc := noteservice.NewCollaboratorService(noteStore, authStore)
	moderationSvc := moderationservice.New(modstore.New(connection.DB))

	mux := http.NewServeMux()
	httpcontroller.NewRouter(mux, connection.DB, cfg, authSvc, folderSvc, noteSvc, collaboratorSvc, tagSvc, moderationSvc, log)

	server := &http.Server{
		Addr:    cfg.HTTPAddr,
		Handler: httpcontroller.WithCORS(cfg.CORSAllowedOrigin, mux),
	}

	return server, connection.Close, nil
}
