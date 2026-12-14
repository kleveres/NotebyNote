package http

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/kleveres/NotebyNote/backend/internal/core"
	notestore "github.com/kleveres/NotebyNote/backend/internal/store/note"
)

type noteRequest struct {
	Title    string   `json:"title"`
	Content  string   `json:"content"`
	FolderID *int64   `json:"folderId"`
	Tags     []string `json:"tags"`
}

type noteResponse struct {
	ID             int64    `json:"id"`
	AuthorID       int64    `json:"authorId"`
	FolderID       *int64   `json:"folderId"`
	Title          string   `json:"title"`
	Content        string   `json:"content"`
	Status         string   `json:"status"`
	IsVerified     bool     `json:"isVerified"`
	BlockReason    *string  `json:"blockReason"`
	CurrentVersion int      `json:"currentVersion"`
	Tags           []string `json:"tags,omitempty"`
	CreatedAt      string   `json:"createdAt"`
	UpdatedAt      string   `json:"updatedAt"`
}

func toNoteResponse(n core.Note) noteResponse {
	return noteResponse{
		ID: n.ID, AuthorID: n.AuthorID, FolderID: n.FolderID,
		Title: n.Title, Content: n.Content, Status: n.Status,
		IsVerified: n.IsVerified, BlockReason: n.BlockReason,
		CurrentVersion: n.CurrentVersion,
		CreatedAt:      n.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		UpdatedAt:      n.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}
}

func (r *Router) handleListNotes(w http.ResponseWriter, req *http.Request) {
	user := currentUser(req)
	q := req.URL.Query()
	filter := notestore.ListFilter{
		Scope:  q.Get("scope"),
		Status: q.Get("status"),
		Query:  q.Get("q"),
	}
	if fid := q.Get("folder_id"); fid != "" {
		if id, err := strconv.ParseInt(fid, 10, 64); err == nil {
			filter.FolderID = &id
		}
	}
	if tag := q.Get("tag"); tag != "" {
		filter.Tag = tag
	}
	notes, err := r.notes.List(req.Context(), *user, filter)
	if err != nil {
		r.writeNoteError(w, req, err)
		return
	}
	resp := make([]noteResponse, 0, len(notes))
	for _, n := range notes {
		resp = append(resp, toNoteResponse(n))
	}
	writeJSON(w, http.StatusOK, resp)
}

func (r *Router) handleCreateNote(w http.ResponseWriter, req *http.Request) {
	user := currentUser(req)
	var body noteRequest
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Некорректный JSON")
		return
	}
	note, err := r.notes.Create(req.Context(), *user, body.Title, body.Content, body.FolderID, body.Tags)
	if err != nil {
		r.writeNoteError(w, req, err)
		return
	}
	writeJSON(w, http.StatusCreated, toNoteResponse(note))
}

func (r *Router) handleGetNote(w http.ResponseWriter, req *http.Request) {
	user := currentUser(req)
	id, ok := parseID(w, req)
	if !ok {
		return
	}
	note, err := r.notes.Get(req.Context(), *user, id)
	if err != nil {
		r.writeNoteError(w, req, err)
		return
	}
	resp := toNoteResponse(note)
	if tags, err := r.notes.Tags(req.Context(), *user, id); err == nil {
		for _, t := range tags {
			resp.Tags = append(resp.Tags, t.Name)
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (r *Router) handleUpdateNote(w http.ResponseWriter, req *http.Request) {
	user := currentUser(req)
	id, ok := parseID(w, req)
	if !ok {
		return
	}
	var body noteRequest
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Некорректный JSON")
		return
	}
	note, err := r.notes.Update(req.Context(), *user, id, body.Title, body.Content, body.Tags)
	if err != nil {
		r.writeNoteError(w, req, err)
		return
	}
	writeJSON(w, http.StatusOK, toNoteResponse(note))
}

func (r *Router) handleDeleteNote(w http.ResponseWriter, req *http.Request) {
	user := currentUser(req)
	id, ok := parseID(w, req)
	if !ok {
		return
	}
	if err := r.notes.Delete(req.Context(), *user, id); err != nil {
		r.writeNoteError(w, req, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (r *Router) handleListVersions(w http.ResponseWriter, req *http.Request) {
	user := currentUser(req)
	id, ok := parseID(w, req)
	if !ok {
		return
	}
	versions, err := r.notes.ListVersions(req.Context(), *user, id)
	if err != nil {
		r.writeNoteError(w, req, err)
		return
	}
	writeJSON(w, http.StatusOK, versions)
}

func (r *Router) handleRestoreVersion(w http.ResponseWriter, req *http.Request) {
	user := currentUser(req)
	id, ok := parseID(w, req)
	if !ok {
		return
	}
	ver, err := strconv.Atoi(req.PathValue("ver"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректная версия")
		return
	}
	note, err := r.notes.Restore(req.Context(), *user, id, ver)
	if err != nil {
		r.writeNoteError(w, req, err)
		return
	}
	writeJSON(w, http.StatusOK, toNoteResponse(note))
}

func parseID(w http.ResponseWriter, req *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(req.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный id")
		return 0, false
	}
	return id, true
}

func (r *Router) writeNoteError(w http.ResponseWriter, req *http.Request, err error) {
	writeServiceError(w, req, r.log, err)
}
