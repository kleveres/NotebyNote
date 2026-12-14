package http

import (
	"errors"
	"net/http"

	"github.com/kleveres/NotebyNote/backend/internal/core"
	authstore "github.com/kleveres/NotebyNote/backend/internal/store/auth"
)

// writeAuthError переводит ошибки auth-сервиса/хранилища в HTTP-ответы.
func (r *Router) writeAuthError(w http.ResponseWriter, req *http.Request, err error) {
	switch {
	case errors.Is(err, authstore.ErrTooManyIP):
		writeError(w, http.StatusConflict, "too_many_registrations", "Слишком много регистраций с этого IP")
	case errors.Is(err, authstore.ErrNicknameTaken):
		writeError(w, http.StatusConflict, "nickname_taken", "Никнейм уже занят")
	case errors.Is(err, authstore.ErrEmailTaken):
		writeError(w, http.StatusConflict, "email_taken", "Email уже занят")
	case errors.Is(err, core.ErrUnauthorized):
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "Неверный логин или пароль")
	case errors.Is(err, core.ErrBanned):
		writeError(w, http.StatusForbidden, "account_banned", "Учётная запись заблокирована")
	default:
		writeServiceError(w, req, r.log, err)
	}
}