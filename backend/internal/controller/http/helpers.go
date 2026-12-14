package http

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/kleveres/NotebyNote/backend/internal/core"
)

// apiErrorResponse — единый формат ошибок по ТЗ: { "code", "message" }.
type apiErrorResponse struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// writeJSON сериализует данные в JSON с заданным статусом.
func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if data != nil {
		_ = json.NewEncoder(w).Encode(data)
	}
}

// writeError отдаёт ошибку в едином формате.
func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, apiErrorResponse{Code: code, Message: message})
}

// writeServiceError маппит доменные ошибки в HTTP-ответы.
func writeServiceError(w http.ResponseWriter, r *http.Request, log *slog.Logger, err error) {
	var validationErr core.ValidationError
	switch {
	case errors.As(err, &validationErr):
		writeError(w, http.StatusBadRequest, "invalid_request", validationErr.Message)
	case errors.Is(err, core.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "Ресурс не найден")
	case errors.Is(err, core.ErrUnauthorized):
		writeError(w, http.StatusUnauthorized, "unauthorized", "Требуется авторизация")
	case errors.Is(err, core.ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden", "Недостаточно прав доступа")
	case errors.Is(err, core.ErrBanned):
		writeError(w, http.StatusForbidden, "account_banned", "Учётная запись заблокирована")
	case errors.Is(err, core.ErrNoteBlocked):
		writeError(w, http.StatusConflict, "note_blocked", "Заметка заблокирована, операция недоступна")
	case errors.Is(err, core.ErrInvalidState):
		writeError(w, http.StatusConflict, "invalid_state", "Операция недоступна для текущего статуса заметки")
	case errors.Is(err, core.ErrConflict):
		writeError(w, http.StatusConflict, "conflict", "Конфликт данных")
	case errors.Is(err, core.ErrLimitExceeded):
		writeError(w, http.StatusConflict, "limit_exceeded", "Превышен лимит")
	default:
		if log != nil {
			log.Error("request failed", "path", r.URL.Path, "error", err)
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "Не удалось обработать запрос")
	}
}
