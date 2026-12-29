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
	NearbyAssociations(ctx context.Context, q store.NearbyQuery) ([]store.NearbyAssociation, error)

	CreateUser(ctx context.Context, nu store.NewUser) (store.User, error)
	UserCredentials(ctx context.Context, email string) (store.User, string, error)
	CreateSession(ctx context.Context, userID string, tokenHash []byte, userAgent string, expiresAt time.Time) error
	UserBySession(ctx context.Context, tokenHash []byte) (store.User, error)
	DeleteSession(ctx context.Context, tokenHash []byte) error

	CreateLocation(ctx context.Context, userID string, nl store.NewLocation) (store.Location, error)
	ListLocations(ctx context.Context, userID string) ([]store.Location, error)
	CreateItem(ctx context.Context, ownerID string, ni store.NewItem) (store.Item, error)
	ListItems(ctx context.Context, ownerID string, limit int) ([]store.Item, error)
	AddItemPhoto(ctx context.Context, ownerID, itemID, storageKey string) (store.Photo, error)
	NearbyNeeds(ctx context.Context, q store.NeedsQuery) ([]store.NearbyNeed, error)
	ProposeMatch(ctx context.Context, ownerID, itemID, needID string, quantity int) (store.Match, error)
	ListMatches(ctx context.Context, ownerID string, limit int) ([]store.Match, error)

	CreateAssociation(ctx context.Context, userID string, d store.AssociationDetails) (store.Association, error)
	MyAssociation(ctx context.Context, userID string) (store.Association, error)
	UpdateMyAssociation(ctx context.Context, userID string, d store.AssociationDetails) (store.Association, error)
	ListAssociations(ctx context.Context, status string, limit int) ([]store.Association, error)
	ReviewAssociation(ctx context.Context, staffID, id, status, note string) (store.Association, error)

	CreateListing(ctx context.Context, userID string, d store.ListingDetails) (store.Listing, error)
	UpdateListing(ctx context.Context, userID, id string, d store.ListingDetails) (store.Listing, error)
	MyListings(ctx context.Context, userID string, limit int) ([]store.Listing, error)
	NearbyListings(ctx context.Context, q store.ListingsQuery) ([]store.NearbyListing, error)

	ListFriends(ctx context.Context, userID string) ([]store.Friend, error)
	AddFriend(ctx context.Context, userID, email string) (store.Friend, error)
	AddFriendByID(ctx context.Context, userID, otherID string) (store.Friend, error)
	AcceptFriend(ctx context.Context, userID, otherID string) (store.Friend, error)
	RemoveFriend(ctx context.Context, userID, otherID string) error
	NearbyMembers(ctx context.Context, userID string, q store.PeopleQuery) ([]store.NearbyMember, error)
	SetDiscoverable(ctx context.Context, userID string, on bool) (store.User, error)

	MyGoldMemberships(ctx context.Context, userID string) ([]store.GoldMembership, error)
	ApplyForGold(ctx context.Context, userID, associationID, message string) (store.GoldMembership, error)
	LeaveGold(ctx context.Context, userID, associationID string) error
	GoldMembers(ctx context.Context, userID, status string, limit int) ([]store.GoldMember, error)
	DecideGold(ctx context.Context, userID, id, status string) (store.GoldMember, error)
}

type server struct {
	store      Store
	log        *slog.Logger
	payloads   bool
	payloadMax int
	geocoder   Geocoder
	photos     PhotoStorage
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
	mux.HandleFunc("GET /v1/associations/nearby", s.nearbyAssociations)
	mux.HandleFunc("GET /v1/needs/nearby", s.nearbyNeeds)
	mux.HandleFunc("GET /v1/listings/nearby", s.nearbyListings)
	mux.HandleFunc("GET /v1/photos/{key}", s.photo)

	mux.HandleFunc("POST /v1/auth/signup", s.signup)
	mux.HandleFunc("POST /v1/auth/signup/association", s.signupAssociation)
	mux.HandleFunc("POST /v1/auth/login", s.login)
	mux.HandleFunc("POST /v1/auth/logout", s.requireAuth(s.logout))
	mux.HandleFunc("GET /v1/me", s.requireAuth(s.me))

	mux.HandleFunc("GET /v1/geocode", s.requireRole(s.geocode, roleMember, roleAssociation))

	// Members donate.
	mux.HandleFunc("POST /v1/locations", s.requireRole(s.createLocation, roleMember))
	mux.HandleFunc("GET /v1/locations", s.requireRole(s.listLocations, roleMember))
	mux.HandleFunc("POST /v1/items", s.requireRole(s.createItem, roleMember))
	mux.HandleFunc("GET /v1/items", s.requireRole(s.listItems, roleMember))
	mux.HandleFunc("POST /v1/items/{id}/photos", s.requireRole(s.addItemPhoto, roleMember))
	mux.HandleFunc("POST /v1/matches", s.requireRole(s.proposeMatch, roleMember))
	mux.HandleFunc("GET /v1/matches", s.requireRole(s.listMatches, roleMember))

	// Members befriend each other, and back associations as gold members.
	mux.HandleFunc("GET /v1/friends", s.requireRole(s.listFriends, roleMember))
	mux.HandleFunc("POST /v1/friends", s.requireRole(s.addFriend, roleMember))
	mux.HandleFunc("POST /v1/friends/{userID}/accept", s.requireRole(s.acceptFriend, roleMember))
	mux.HandleFunc("DELETE /v1/friends/{userID}", s.requireRole(s.removeFriend, roleMember))
	mux.HandleFunc("GET /v1/people/nearby", s.requireRole(s.nearbyPeople, roleMember))
	mux.HandleFunc("PUT /v1/me/discoverable", s.requireRole(s.setDiscoverable, roleMember))
	mux.HandleFunc("GET /v1/gold-memberships", s.requireRole(s.myGoldMemberships, roleMember))
	mux.HandleFunc("POST /v1/associations/{id}/gold-membership", s.requireRole(s.applyForGold, roleMember))
	mux.HandleFunc("DELETE /v1/associations/{id}/gold-membership", s.requireRole(s.leaveGold, roleMember))

	// Associations register and wait for staff to verify them.
	mux.HandleFunc("POST /v1/associations", s.requireRole(s.createAssociation, roleAssociation))
	mux.HandleFunc("GET /v1/associations/mine", s.requireRole(s.myAssociation, roleAssociation))
	mux.HandleFunc("PUT /v1/associations/mine", s.requireRole(s.updateMyAssociation, roleAssociation))
	mux.HandleFunc("GET /v1/associations/mine/gold-members", s.requireRole(s.goldMembers, roleAssociation))
	mux.HandleFunc("POST /v1/associations/mine/gold-members/{id}/decision", s.requireRole(s.decideGold, roleAssociation))

	// Verified associations run a shop of items at symbolic prices.
	mux.HandleFunc("POST /v1/listings", s.requireRole(s.createListing, roleAssociation))
	mux.HandleFunc("GET /v1/listings/mine", s.requireRole(s.myListings, roleAssociation))
	mux.HandleFunc("PUT /v1/listings/{id}", s.requireRole(s.updateListing, roleAssociation))

	// Platform staff review associations.
	mux.HandleFunc("GET /v1/staff/associations", s.requireRole(s.listAssociationsForStaff, roleStaff))
	mux.HandleFunc("POST /v1/staff/associations/{id}/review", s.requireRole(s.reviewAssociation, roleStaff))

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
