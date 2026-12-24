package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/leoopez/brocoli-and-ciruela/internal/auth"
	"github.com/leoopez/brocoli-and-ciruela/internal/store"
	"github.com/leoopez/brocoli-and-ciruela/internal/telemetry"
)

const (
	sessionTTL     = 30 * 24 * time.Hour
	minPasswordLen = 8
	maxPasswordLen = 128
	maxNameLen     = 80
	maxEmailLen    = 254
)

// Roles a person can pick at sign-up. Admins are made by hand.
var signupRoles = map[string]bool{"owner": true, "refuge_staff": true}

type authResponse struct {
	User      store.User `json:"user"`
	Token     string     `json:"token"`
	ExpiresAt time.Time  `json:"expires_at"`
}

type signupRequest struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	DisplayName string `json:"display_name"`
	Role        string `json:"role"`
}

func (s *server) signup(w http.ResponseWriter, r *http.Request) {
	var req signupRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	req.Email = strings.TrimSpace(req.Email)
	req.DisplayName = strings.TrimSpace(req.DisplayName)
	if req.Role == "" {
		req.Role = "owner"
	}
	if msg := validateSignup(req); msg != "" {
		writeError(w, http.StatusBadRequest, "invalid_body", msg)
		return
	}

	user, err := s.store.CreateUser(r.Context(), store.NewUser{
		Email:        req.Email,
		PasswordHash: auth.HashPassword(req.Password),
		DisplayName:  req.DisplayName,
		Role:         req.Role,
	})
	if errors.Is(err, store.ErrEmailTaken) {
		writeError(w, http.StatusConflict, "email_taken", "an account with this email already exists")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	s.startSession(w, r, http.StatusCreated, user)
}

func validateSignup(req signupRequest) string {
	if addr, err := mail.ParseAddress(req.Email); err != nil || addr.Address != req.Email || len(req.Email) > maxEmailLen {
		return "email must be a valid address"
	}
	if n := utf8.RuneCountInString(req.Password); n < minPasswordLen || n > maxPasswordLen {
		return "password must be 8 to 128 characters"
	}
	if n := utf8.RuneCountInString(req.DisplayName); n == 0 || n > maxNameLen {
		return "display_name must be 1 to 80 characters"
	}
	if !signupRoles[req.Role] {
		return "role must be owner or refuge_staff"
	}
	return ""
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if utf8.RuneCountInString(req.Password) > maxPasswordLen {
		writeInvalidCredentials(w)
		return
	}

	user, hash, err := s.store.UserCredentials(r.Context(), strings.TrimSpace(req.Email))
	switch {
	case errors.Is(err, store.ErrNotFound):
		auth.SpendHashTime(req.Password)
		writeInvalidCredentials(w)
		return
	case err != nil:
		s.internalError(w, r, err)
		return
	case hash == "":
		auth.SpendHashTime(req.Password)
		writeInvalidCredentials(w)
		return
	case !auth.VerifyPassword(req.Password, hash):
		writeInvalidCredentials(w)
		return
	}
	s.startSession(w, r, http.StatusOK, user)
}

// One message for every failure, so login does not reveal which emails exist.
func writeInvalidCredentials(w http.ResponseWriter) {
	writeError(w, http.StatusUnauthorized, "invalid_credentials", "email or password is incorrect")
}

func (s *server) startSession(w http.ResponseWriter, r *http.Request, status int, user store.User) {
	token, hash := auth.NewSessionToken()
	expiresAt := time.Now().Add(sessionTTL).UTC().Truncate(time.Second)
	if err := s.store.CreateSession(r.Context(), user.ID, hash, r.UserAgent(), expiresAt); err != nil {
		s.internalError(w, r, err)
		return
	}
	setLogUser(r, user)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, status, authResponse{User: user, Token: token, ExpiresAt: expiresAt})
}

func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteSession(r.Context(), sessionFrom(r.Context()).tokenHash); err != nil {
		s.internalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) me(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]store.User{"user": sessionFrom(r.Context()).user})
}

// --- middleware ---

type sessionKey struct{}

type session struct {
	user      store.User
	tokenHash []byte
}

func sessionFrom(ctx context.Context) session {
	return ctx.Value(sessionKey{}).(session)
}

// requireAuth rejects requests without a valid "Authorization: Bearer <token>"
// header. Handlers behind it can call sessionFrom.
func (s *server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, ok := bearerToken(r)
		if !ok {
			writeUnauthorized(w)
			return
		}
		hash := auth.HashToken(token)
		user, err := s.store.UserBySession(r.Context(), hash)
		if errors.Is(err, store.ErrNotFound) {
			writeUnauthorized(w)
			return
		}
		if err != nil {
			s.internalError(w, r, err)
			return
		}
		setLogUser(r, user)
		ctx := context.WithValue(r.Context(), sessionKey{}, session{user: user, tokenHash: hash})
		next(w, r.WithContext(ctx))
	}
}

// setLogUser makes the request's logs say who it acts as.
func setLogUser(r *http.Request, user store.User) {
	telemetry.SetUser(r.Context(), telemetry.User{ID: user.ID, Email: user.Email, Role: user.Role})
}

func bearerToken(r *http.Request) (string, bool) {
	scheme, token, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	token = strings.TrimSpace(token)
	return token, token != ""
}

func writeUnauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", `Bearer realm="api"`)
	writeError(w, http.StatusUnauthorized, "unauthorized", "a valid session token is required")
}
