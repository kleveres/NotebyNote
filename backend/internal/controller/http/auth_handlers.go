package http

import (
	"encoding/json"
	"net"
	"net/http"
	"strings"

	"github.com/kleveres/NotebyNote/backend/internal/core"
)

type registerRequest struct {
	Nickname string `json:"nickname"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

type loginRequest struct {
	Nickname string `json:"nickname"`
	Password string `json:"password"`
}

type userResponse struct {
	ID       int64  `json:"id"`
	Nickname string `json:"nickname"`
	Email    string `json:"email"`
	Role     string `json:"role"`
}

func toUserResponse(u core.User) userResponse {
	return userResponse{ID: u.ID, Nickname: u.Nickname, Email: u.Email, Role: u.Role}
}

func (r *Router) handleRegister(w http.ResponseWriter, req *http.Request) {
	var body registerRequest
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Некорректный JSON")
		return
	}
	user, err := r.auth.Register(req.Context(), body.Nickname, body.Email, body.Password, r.clientIP(req))
	if err != nil {
		r.writeAuthError(w, req, err)
		return
	}
	writeJSON(w, http.StatusCreated, toUserResponse(user))
}

func (r *Router) handleLogin(w http.ResponseWriter, req *http.Request) {
	var body loginRequest
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Некорректный JSON")
		return
	}
	user, token, err := r.auth.Login(req.Context(), body.Nickname, body.Password, r.clientIP(req))
	if err != nil {
		r.writeAuthError(w, req, err)
		return
	}
	setSessionCookie(w, r.cfg.SessionCookieName, token, r.cfg.SessionTTL, r.cfg.CookieSecure)
	writeJSON(w, http.StatusOK, toUserResponse(user))
}

func (r *Router) handleLogout(w http.ResponseWriter, req *http.Request) {
	token := sessionToken(req, r.cfg.SessionCookieName)
	if err := r.auth.Logout(req.Context(), token); err != nil {
		r.writeAuthError(w, req, err)
		return
	}
	clearSessionCookie(w, r.cfg.SessionCookieName, r.cfg.CookieSecure)
	writeJSON(w, http.StatusOK, map[string]string{"status": "logged_out"})
}

func (r *Router) handleMe(w http.ResponseWriter, req *http.Request) {
	user := currentUser(req)
	if user == nil {
		writeError(w, http.StatusUnauthorized, "unauthorized", "Требуется авторизация")
		return
	}
	writeJSON(w, http.StatusOK, toUserResponse(*user))
}

// clientIP определяет IP клиента.
// X-Forwarded-For учитывается только когда приложение стоит за доверенным прокси
// (cfg.TrustProxy), иначе заголовок можно подделать и обойти лимит регистраций с IP.
func (r *Router) clientIP(req *http.Request) string {
	if r.cfg.TrustProxy {
		if fwd := req.Header.Get("X-Forwarded-For"); fwd != "" {
			if ip := strings.TrimSpace(strings.Split(fwd, ",")[0]); ip != "" {
				return ip
			}
		}
	}
	host, _, err := net.SplitHostPort(req.RemoteAddr)
	if err != nil {
		return req.RemoteAddr
	}
	return host
}
