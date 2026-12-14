package http

import (
	"context"
	"errors"
	"net/http"

	"github.com/kleveres/NotebyNote/backend/internal/core"
)

type contextKey string

const userContextKey contextKey = "currentUser"

// authMiddleware кладёт текущего пользователя в контекст запроса.
// Если сессия принадлежит забаненному пользователю — отвечает 403 и обрывает запрос.
func (r *Router) authMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		token := sessionToken(req, r.cfg.SessionCookieName)
		if token != "" {
			user, err := r.auth.CurrentUser(req.Context(), token)
			switch {
			case err == nil:
				req = req.WithContext(context.WithValue(req.Context(), userContextKey, user))
			case errors.Is(err, core.ErrBanned):
				writeError(w, http.StatusForbidden, "account_banned", "Учётная запись заблокирована")
				return
			}
		}
		next(w, req)
	}
}

// requireAuth пропускает дальше только авторизованных.
func (r *Router) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return r.authMiddleware(func(w http.ResponseWriter, req *http.Request) {
		if currentUser(req) == nil {
			writeError(w, http.StatusUnauthorized, "unauthorized", "Требуется авторизация")
			return
		}
		next(w, req)
	})
}

// requireModerator пропускает только авторизованных с ролью moderator.
func (r *Router) requireModerator(next http.HandlerFunc) http.HandlerFunc {
	return r.requireAuth(func(w http.ResponseWriter, req *http.Request) {
		user := currentUser(req)
		if user == nil || !user.IsModerator() {
			writeError(w, http.StatusForbidden, "forbidden", "Недостаточно прав доступа")
			return
		}
		next(w, req)
	})
}

// currentUser достаёт пользователя из контекста (или nil).
func currentUser(req *http.Request) *core.User {
	user, ok := req.Context().Value(userContextKey).(core.User)
	if !ok || user.ID == 0 {
		return nil
	}
	return &user
}
