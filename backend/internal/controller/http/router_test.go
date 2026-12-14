package http

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kleveres/NotebyNote/backend/config"
)

// TestRouterRegistersAllRoutes проверяет, что NewRouter монтирует все маршруты ТЗ
// (существование + отсутствие паники от дублей) и что конкретные пути матчатся.
func TestRouterRegistersAllRoutes(t *testing.T) {
	mux := http.NewServeMux()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	// Сервисы не используются при регистрации маршрутов; хендлеры не вызываются.
	NewRouter(mux, nil, config.Config{}, nil, nil, nil, nil, nil, nil, log)

	// Конкретные примеры (с подставленными значениями path-параметров).
	routes := []struct{ method, url string }{
		{http.MethodGet, "/health"},
		{http.MethodGet, "/ready"},

		{http.MethodPost, "/api/auth/register"},
		{http.MethodPost, "/api/auth/login"},
		{http.MethodPost, "/api/auth/logout"},
		{http.MethodGet, "/api/me"},

		{http.MethodGet, "/api/folders"},
		{http.MethodPost, "/api/folders"},
		{http.MethodPatch, "/api/folders/1"},
		{http.MethodDelete, "/api/folders/1"},

		{http.MethodGet, "/api/notes"},
		{http.MethodPost, "/api/notes"},
		{http.MethodGet, "/api/notes/1"},
		{http.MethodPatch, "/api/notes/1"},
		{http.MethodDelete, "/api/notes/1"},
		{http.MethodGet, "/api/notes/1/versions"},
		{http.MethodPost, "/api/notes/1/versions/1/restore"},

		{http.MethodGet, "/api/notes/1/collaborators"},
		{http.MethodPost, "/api/notes/1/collaborators"},
		{http.MethodDelete, "/api/notes/1/collaborators/2"},
		{http.MethodPost, "/api/notes/1/make-private"},

		{http.MethodGet, "/api/tags"},

		{http.MethodGet, "/api/moderator/notes"},
		{http.MethodPost, "/api/moderator/notes/1/verify"},
		{http.MethodPost, "/api/moderator/notes/1/block"},
		{http.MethodPost, "/api/moderator/notes/1/unblock"},
		{http.MethodGet, "/api/moderator/users"},
		{http.MethodPost, "/api/moderator/users/1/ban"},
	}

	for _, rt := range routes {
		req := httptest.NewRequest(rt.method, rt.url, nil)
		_, pattern := mux.Handler(req)
		if pattern == "" {
			t.Errorf("route not registered: %s %s", rt.method, rt.url)
		}
	}
}

// TestRouterMethodMismatch проверяет, что на маршрут, зарегистрированный только
// для GET, POST не сматчится (страховка, что method-prefix'ы корректны).
func TestRouterMethodMismatch(t *testing.T) {
	mux := http.NewServeMux()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	NewRouter(mux, nil, config.Config{}, nil, nil, nil, nil, nil, nil, log)

	req := httptest.NewRequest(http.MethodPost, "/api/me", nil)
	_, pattern := mux.Handler(req)
	if pattern != "" {
		t.Errorf("POST /api/me must not match, got pattern %q", pattern)
	}
}