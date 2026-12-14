package http

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/kleveres/NotebyNote/backend/config"
	authservice "github.com/kleveres/NotebyNote/backend/internal/service/auth"
	folderservice "github.com/kleveres/NotebyNote/backend/internal/service/folder"
	moderationservice "github.com/kleveres/NotebyNote/backend/internal/service/moderation"
	noteservice "github.com/kleveres/NotebyNote/backend/internal/service/note"
	tagservice "github.com/kleveres/NotebyNote/backend/internal/service/tag"
	"gorm.io/gorm"
)

// Router собирает маршруты приложения и общие зависимости.
type Router struct {
	db            *gorm.DB
	log           *slog.Logger
	cfg           config.Config
	auth          *authservice.Service
	folders       *folderservice.Service
	notes         *noteservice.Service
	collaborators *noteservice.CollaboratorService
	tags          *tagservice.Service
	moderation    *moderationservice.Service
}

// NewRouter регистрирует маршруты в переданном mux.
func NewRouter(
	mux *http.ServeMux,
	db *gorm.DB,
	cfg config.Config,
	auth *authservice.Service,
	folders *folderservice.Service,
	notes *noteservice.Service,
	collaborators *noteservice.CollaboratorService,
	tags *tagservice.Service,
	moderation *moderationservice.Service,
	log *slog.Logger,
) {
	r := &Router{
		db:            db,
		cfg:           cfg,
		auth:          auth,
		folders:       folders,
		notes:         notes,
		collaborators: collaborators,
		tags:          tags,
		moderation:    moderation,
		log:           log,
	}
	r.initRoutes(mux)
}

func (r *Router) initRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /health", r.health)
	mux.HandleFunc("GET /ready", r.ready)

	// auth
	mux.HandleFunc("POST /api/auth/register", r.handleRegister)
	mux.HandleFunc("POST /api/auth/login", r.handleLogin)
	mux.HandleFunc("POST /api/auth/logout", r.handleLogout)
	mux.HandleFunc("GET /api/me", r.requireAuth(r.handleMe))

	// folders
	mux.HandleFunc("GET /api/folders", r.requireAuth(r.handleListFolders))
	mux.HandleFunc("POST /api/folders", r.requireAuth(r.handleCreateFolder))
	mux.HandleFunc("PATCH /api/folders/{id}", r.requireAuth(r.handleRenameFolder))
	mux.HandleFunc("DELETE /api/folders/{id}", r.requireAuth(r.handleDeleteFolder))

	// notes
	mux.HandleFunc("GET /api/notes", r.requireAuth(r.handleListNotes))
	mux.HandleFunc("POST /api/notes", r.requireAuth(r.handleCreateNote))
	mux.HandleFunc("GET /api/notes/{id}", r.requireAuth(r.handleGetNote))
	mux.HandleFunc("PATCH /api/notes/{id}", r.requireAuth(r.handleUpdateNote))
	mux.HandleFunc("DELETE /api/notes/{id}", r.requireAuth(r.handleDeleteNote))
	mux.HandleFunc("GET /api/notes/{id}/versions", r.requireAuth(r.handleListVersions))
	mux.HandleFunc("POST /api/notes/{id}/versions/{ver}/restore", r.requireAuth(r.handleRestoreVersion))

	// collaborators / joint access
	mux.HandleFunc("GET /api/notes/{id}/collaborators", r.requireAuth(r.handleListCollaborators))
	mux.HandleFunc("POST /api/notes/{id}/collaborators", r.requireAuth(r.handleAddCollaborator))
	mux.HandleFunc("DELETE /api/notes/{id}/collaborators/{userId}", r.requireAuth(r.handleRemoveCollaborator))
	mux.HandleFunc("POST /api/notes/{id}/make-private", r.requireAuth(r.handleMakePrivate))

	// tags
	mux.HandleFunc("GET /api/tags", r.requireAuth(r.handleListTags))

	// moderation
	mux.HandleFunc("GET /api/moderator/notes", r.requireModerator(r.handleModeratorListNotes))
	mux.HandleFunc("POST /api/moderator/notes/{id}/verify", r.requireModerator(r.handleModeratorVerify))
	mux.HandleFunc("POST /api/moderator/notes/{id}/block", r.requireModerator(r.handleModeratorBlock))
	mux.HandleFunc("POST /api/moderator/notes/{id}/unblock", r.requireModerator(r.handleModeratorUnblock))
	mux.HandleFunc("GET /api/moderator/users", r.requireModerator(r.handleModeratorListUsers))
	mux.HandleFunc("POST /api/moderator/users/{id}/ban", r.requireModerator(r.handleModeratorBan))
}

func (r *Router) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (r *Router) ready(w http.ResponseWriter, req *http.Request) {
	sqlDB, err := r.db.DB()
	if err != nil || sqlDB.PingContext(req.Context()) != nil {
		writeError(w, http.StatusServiceUnavailable, "not_ready", "База данных недоступна")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

// WithCORS оборачивает handler, добавляя CORS-заголовки для разрешённого origin
// (нужно фронту на другом порту: браузер шлёт cookie только с Allow-Credentials).
// Разрешённый origin берётся из cfg.CORSAllowedOrigin (можно список через запятую).
func WithCORS(allowedOrigins string, next http.Handler) http.Handler {
	allowedList := make([]string, 0, 4)
	for _, o := range strings.Split(allowedOrigins, ",") {
		if o = strings.TrimSpace(o); o != "" {
			allowedList = append(allowedList, o)
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		origin := req.Header.Get("Origin")
		for _, allowed := range allowedList {
			if allowed == origin {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Vary", "Origin")
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
				break
			}
		}
		if req.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, req)
	})
}
