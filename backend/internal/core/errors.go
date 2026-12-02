package core

import "errors"

var (
	ErrNotFound     = errors.New("resource not found")
	ErrUnauthorized = errors.New("authentication required")
	ErrForbidden    = errors.New("access forbidden")
	ErrBanned       = errors.New("account is banned")
	ErrConflict     = errors.New("conflict")

	// ErrNoteBlocked — попытка изменить/откатить заблокированную заметку (HTTP 409).
	ErrNoteBlocked = errors.New("note is blocked")
	// ErrInvalidState — операция недопустима для текущего статуса (HTTP 409).
	ErrInvalidState = errors.New("invalid state transition")

	// ErrCollaboratorLimit — превышен лимит приглашённых пользователей на заметку.
	ErrCollaboratorLimit = errors.New("collaborator limit reached")
	// ErrSelfCollaborator — попытка добавить автора заметки в приглашённые.
	ErrSelfCollaborator = errors.New("author cannot be a collaborator")

	// ErrLimitExceeded — превышен количественный лимит сущностей (заметок, папок) — HTTP 409.
	ErrLimitExceeded = errors.New("limit exceeded")
)

// ValidationError — ошибка валидации входных данных (HTTP 400).
type ValidationError struct {
	Message string
}

func (e ValidationError) Error() string {
	return e.Message
}
