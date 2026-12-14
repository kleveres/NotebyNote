package http

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kleveres/NotebyNote/backend/internal/core"
)

func TestWriteServiceErrorMapping(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{"validation", core.ValidationError{Message: "bad"}, http.StatusBadRequest, "invalid_request"},
		{"not_found", core.ErrNotFound, http.StatusNotFound, "not_found"},
		{"unauthorized", core.ErrUnauthorized, http.StatusUnauthorized, "unauthorized"},
		{"forbidden", core.ErrForbidden, http.StatusForbidden, "forbidden"},
		{"banned", core.ErrBanned, http.StatusForbidden, "account_banned"},
		{"note_blocked", core.ErrNoteBlocked, http.StatusConflict, "note_blocked"},
		{"invalid_state", core.ErrInvalidState, http.StatusConflict, "invalid_state"},
		{"conflict", core.ErrConflict, http.StatusConflict, "conflict"},
		{"limit_exceeded", core.ErrLimitExceeded, http.StatusConflict, "limit_exceeded"},
		{"unknown", errors.New("boom"), http.StatusInternalServerError, "internal_error"},
		{"wrapped_banned", fmt.Errorf("wrap: %w", core.ErrBanned), http.StatusForbidden, "account_banned"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodPatch, "/api/notes/1", nil)
			writeServiceError(w, r, nil, tc.err)

			if w.Code != tc.wantStatus {
				t.Fatalf("status: want %d, got %d", tc.wantStatus, w.Code)
			}
			var body struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatalf("bad json: %v (%s)", err, w.Body.String())
			}
			if body.Code != tc.wantCode {
				t.Fatalf("code: want %q, got %q", tc.wantCode, body.Code)
			}
			if body.Message == "" {
				t.Fatal("message must not be empty")
			}
		})
	}
}
