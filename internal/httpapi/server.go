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

	CreateLocation(ctx context.Context, userID string, nl store.NewLocation) (store.Location, error)
	ListLocations(ctx context.Context, userID string) ([]store.Location, error)
	CreateItem(ctx context.Context, ownerID string, ni store.NewItem) (store.Item, error)
	ListItems(ctx context.Context, ownerID string, limit int) ([]store.Item, error)
	NearbyNeeds(ctx context.Context, q store.NeedsQuery) ([]store.NearbyNeed, error)
	ProposeMatch(ctx context.Context, ownerID, itemID, needID string, quantity int) (store.Match, error)
	ListMatches(ctx context.Context, ownerID string, limit int) ([]store.Match, error)
}

type server struct {
	store      Store
	log        *slog.Logger
	payloads   bool
	payloadMax int
	geocoder   Geocoder
}

// Option changes how New's handler behaves.
type Option func(*server)

// LogPayloads sets whether request and response bodies are logged, with
// secrets removed, and how many bytes of each at most. They are by default,
// up to 4 KiB.
func LogPayloads(enabled bool, maxBytes int) Option {
	return func(s *server) { s.payloads, s.payloadMax = enabled, maxBytes }
}

// New returns the API's root handler. Pass it a logger built on
// telemetry.NewHandler for log lines to carry the trace and user.
func New(st Store, log *slog.Logger, opts ...Option) http.Handler {
	s := &server{store: st, log: log, payloads: true, payloadMax: 4 << 10}
	for _, opt := range opts {
		opt(s)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.healthz)
	mux.HandleFunc("GET /readyz", s.readyz)
	mux.HandleFunc("GET /v1/categories", s.listCategories)
	mux.HandleFunc("GET /v1/refuges/nearby", s.nearbyRefuges)
	mux.HandleFunc("GET /v1/needs/nearby", s.nearbyNeeds)

	mux.HandleFunc("POST /v1/auth/signup", s.signup)
	mux.HandleFunc("POST /v1/auth/login", s.login)
	mux.HandleFunc("POST /v1/auth/logout", s.requireAuth(s.logout))
	mux.HandleFunc("GET /v1/me", s.requireAuth(s.me))

	mux.HandleFunc("POST /v1/locations", s.requireAuth(s.createLocation))
	mux.HandleFunc("GET /v1/locations", s.requireAuth(s.listLocations))
	mux.HandleFunc("GET /v1/geocode", s.requireAuth(s.geocode))
	mux.HandleFunc("POST /v1/items", s.requireAuth(s.createItem))
	mux.HandleFunc("GET /v1/items", s.requireAuth(s.listItems))
	mux.HandleFunc("POST /v1/matches", s.requireAuth(s.proposeMatch))
	mux.HandleFunc("GET /v1/matches", s.requireAuth(s.listMatches))

	return s.observe(s.recoverPanics(mux))
}

func (s *server) healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *server) readyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.store.Ping(ctx); err != nil {
		s.log.WarnContext(r.Context(), "readiness check failed", "err", err)
		writeError(w, http.StatusServiceUnavailable, "unavailable", "database is not reachable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}
