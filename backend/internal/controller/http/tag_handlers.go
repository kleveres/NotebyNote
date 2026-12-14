package http

import (
	"net/http"

	"github.com/kleveres/NotebyNote/backend/internal/core"
)

type tagResponse struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func toTagResponse(t core.Tag) tagResponse {
	return tagResponse{ID: t.ID, Name: t.Name}
}

func (r *Router) handleListTags(w http.ResponseWriter, req *http.Request) {
	tags, err := r.tags.List(req.Context())
	if err != nil {
		writeServiceError(w, req, r.log, err)
		return
	}
	resp := make([]tagResponse, 0, len(tags))
	for _, t := range tags {
		resp = append(resp, toTagResponse(t))
	}
	writeJSON(w, http.StatusOK, resp)
}
