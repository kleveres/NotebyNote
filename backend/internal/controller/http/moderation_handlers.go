package http

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/kleveres/NotebyNote/backend/internal/core"
)

type blockRequest struct {
	Reason string `json:"reason"`
}

type moderatorNoteResponse struct {
	ID          int64   `json:"id"`
	AuthorID    int64   `json:"authorId"`
	Title       string  `json:"title"`
	Content     string  `json:"content"`
	Status      string  `json:"status"`
	IsVerified  bool    `json:"isVerified"`
	BlockReason *string `json:"blockReason"`
	UpdatedAt   string  `json:"updatedAt"`
}

func toModeratorNoteResponse(n core.Note) moderatorNoteResponse {
	return moderatorNoteResponse{
		ID: n.ID, AuthorID: n.AuthorID, Title: n.Title, Content: n.Content,
		Status: n.Status, IsVerified: n.IsVerified, BlockReason: n.BlockReason,
		UpdatedAt: n.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}
}

type moderatorUserResponse struct {
	ID             int64   `json:"id"`
	Nickname       string  `json:"nickname"`
	Email          string  `json:"email"`
	Role           string  `json:"role"`
	StrikesCount   int     `json:"strikesCount"`
	IsBanned       bool    `json:"isBanned"`
	RegistrationIP string  `json:"registrationIp"`
	LastLoginIP    *string `json:"lastLoginIp"`
}

func toModeratorUserResponse(u core.User) moderatorUserResponse {
	return moderatorUserResponse{
		ID: u.ID, Nickname: u.Nickname, Email: u.Email, Role: u.Role,
		StrikesCount: u.StrikesCount, IsBanned: u.IsBanned,
		RegistrationIP: u.RegistrationIP, LastLoginIP: u.LastLoginIP,
	}
}

func (r *Router) handleModeratorListNotes(w http.ResponseWriter, req *http.Request) {
	user := currentUser(req)
	q := req.URL.Query()

	var verified *bool
	switch q.Get("verified") {
	case "true":
		v := true
		verified = &v
	case "false":
		v := false
		verified = &v
	}

	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))

	notes, total, err := r.moderation.ListNotes(req.Context(), *user, verified, limit, offset)
	if err != nil {
		r.writeModerationError(w, req, err)
		return
	}
	items := make([]moderatorNoteResponse, 0, len(notes))
	for _, n := range notes {
		items = append(items, toModeratorNoteResponse(n))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

func (r *Router) handleModeratorVerify(w http.ResponseWriter, req *http.Request) {
	user := currentUser(req)
	id, ok := parseID(w, req)
	if !ok {
		return
	}
	note, err := r.moderation.Verify(req.Context(), *user, id)
	if err != nil {
		r.writeModerationError(w, req, err)
		return
	}
	writeJSON(w, http.StatusOK, toModeratorNoteResponse(note))
}

func (r *Router) handleModeratorBlock(w http.ResponseWriter, req *http.Request) {
	user := currentUser(req)
	id, ok := parseID(w, req)
	if !ok {
		return
	}
	var body blockRequest
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Некорректный JSON")
		return
	}
	note, err := r.moderation.Block(req.Context(), *user, id, body.Reason)
	if err != nil {
		r.writeModerationError(w, req, err)
		return
	}
	writeJSON(w, http.StatusOK, toModeratorNoteResponse(note))
}

func (r *Router) handleModeratorUnblock(w http.ResponseWriter, req *http.Request) {
	user := currentUser(req)
	id, ok := parseID(w, req)
	if !ok {
		return
	}
	note, err := r.moderation.Unblock(req.Context(), *user, id)
	if err != nil {
		r.writeModerationError(w, req, err)
		return
	}
	writeJSON(w, http.StatusOK, toModeratorNoteResponse(note))
}

func (r *Router) handleModeratorListUsers(w http.ResponseWriter, req *http.Request) {
	user := currentUser(req)
	users, err := r.moderation.ListUsers(req.Context(), *user)
	if err != nil {
		r.writeModerationError(w, req, err)
		return
	}
	items := make([]moderatorUserResponse, 0, len(users))
	for _, u := range users {
		items = append(items, toModeratorUserResponse(u))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (r *Router) handleModeratorBan(w http.ResponseWriter, req *http.Request) {
	user := currentUser(req)
	targetID, err := strconv.ParseInt(req.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный id")
		return
	}
	var body struct {
		Banned bool `json:"banned"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Некорректный JSON")
		return
	}
	updated, err := r.moderation.SetBanned(req.Context(), *user, targetID, body.Banned)
	if err != nil {
		r.writeModerationError(w, req, err)
		return
	}
	writeJSON(w, http.StatusOK, toModeratorUserResponse(updated))
}

func (r *Router) writeModerationError(w http.ResponseWriter, req *http.Request, err error) {
	writeServiceError(w, req, r.log, err)
}
