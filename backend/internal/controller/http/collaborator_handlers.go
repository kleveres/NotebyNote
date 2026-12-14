package http

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/kleveres/NotebyNote/backend/internal/core"
)

type collaboratorRequest struct {
	Nickname   string `json:"nickname"`
	Permission string `json:"permission"`
}

type collaboratorResponse struct {
	UserID     int64  `json:"userId"`
	Permission string `json:"permission"`
	GrantedAt  string `json:"grantedAt"`
}

func toCollaboratorResponse(c core.Collaborator) collaboratorResponse {
	return collaboratorResponse{UserID: c.UserID, Permission: c.Permission, GrantedAt: c.GrantedAt.Format("2006-01-02T15:04:05Z07:00")}
}

func (r *Router) handleListCollaborators(w http.ResponseWriter, req *http.Request) {
	user := currentUser(req)
	id, ok := parseID(w, req)
	if !ok {
		return
	}
	list, err := r.collaborators.List(req.Context(), *user, id)
	if err != nil {
		r.writeNoteError(w, req, err)
		return
	}
	resp := make([]collaboratorResponse, 0, len(list))
	for _, c := range list {
		resp = append(resp, toCollaboratorResponse(c))
	}
	writeJSON(w, http.StatusOK, resp)
}

func (r *Router) handleAddCollaborator(w http.ResponseWriter, req *http.Request) {
	user := currentUser(req)
	id, ok := parseID(w, req)
	if !ok {
		return
	}
	var body collaboratorRequest
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Некорректный JSON")
		return
	}
	note, err := r.collaborators.Add(req.Context(), *user, id, body.Nickname, body.Permission)
	if err != nil {
		r.writeCollaboratorError(w, req, err)
		return
	}
	writeJSON(w, http.StatusOK, toNoteResponse(note))
}

func (r *Router) handleRemoveCollaborator(w http.ResponseWriter, req *http.Request) {
	user := currentUser(req)
	id, ok := parseID(w, req)
	if !ok {
		return
	}
	targetID, err := strconv.ParseInt(req.PathValue("userId"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный userId")
		return
	}
	note, err := r.collaborators.Remove(req.Context(), *user, id, targetID)
	if err != nil {
		r.writeCollaboratorError(w, req, err)
		return
	}
	writeJSON(w, http.StatusOK, toNoteResponse(note))
}

func (r *Router) handleMakePrivate(w http.ResponseWriter, req *http.Request) {
	user := currentUser(req)
	id, ok := parseID(w, req)
	if !ok {
		return
	}
	note, err := r.collaborators.MakePrivate(req.Context(), *user, id)
	if err != nil {
		r.writeCollaboratorError(w, req, err)
		return
	}
	writeJSON(w, http.StatusOK, toNoteResponse(note))
}

// writeCollaboratorError переводит ошибки совместного доступа в HTTP-ответы.
func (r *Router) writeCollaboratorError(w http.ResponseWriter, req *http.Request, err error) {
	switch {
	case errors.Is(err, core.ErrCollaboratorLimit):
		writeError(w, http.StatusConflict, "collaborator_limit", "Не более 15 приглашённых пользователей на заметку")
	case errors.Is(err, core.ErrSelfCollaborator):
		writeError(w, http.StatusConflict, "self_collaborator", "Автора нельзя добавить в приглашённые")
	default:
		writeServiceError(w, req, r.log, err)
	}
}