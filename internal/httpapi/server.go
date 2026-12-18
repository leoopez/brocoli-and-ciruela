// Package httpapi exposes the store over HTTP as a JSON API.
package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/leoopez/brocoli-and-ciruela/internal/store"
)

// Store is the subset of *store.Store the handlers use, so tests can fake it.
type Store interface {
	Ping(ctx context.Context) error
	ListCategories(ctx context.Context) ([]store.Category, error)
	NearbyRefuges(ctx context.Context, q store.NearbyQuery) ([]store.NearbyRefuge, error)

	CreateUser(ctx context.Context, nu store.NewUser) (store.User, error)
	UserCredentials(ctx context.Context, email string) (store.User, string, error)
	CreateSession(ctx context.Context, userID string, tokenHash []byte, userAgent string, expiresAt time.Time) error
	UserBySession(ctx context.Context, tokenHash []byte) (store.User, error)
	DeleteSession(ctx context.Context, tokenHash []byte) error
}

type server struct {
	store Store
	log   *slog.Logger
}

// New returns the API's root handler.
func New(st Store, log *slog.Logger) http.Handler {
	s := &server{store: st, log: log}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.healthz)
	mux.HandleFunc("GET /readyz", s.readyz)
	mux.HandleFunc("GET /v1/categories", s.listCategories)
	mux.HandleFunc("GET /v1/refuges/nearby", s.nearbyRefuges)

	mux.HandleFunc("POST /v1/auth/signup", s.signup)
	mux.HandleFunc("POST /v1/auth/login", s.login)
	mux.HandleFunc("POST /v1/auth/logout", s.requireAuth(s.logout))
	mux.HandleFunc("GET /v1/me", s.requireAuth(s.me))

	return s.recoverPanics(s.logRequests(mux))
}

func (s *server) healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *server) readyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.store.Ping(ctx); err != nil {
		s.log.Warn("readiness check failed", "err", err)
		writeError(w, http.StatusServiceUnavailable, "unavailable", "database is not reachable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}
