package httpapi

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/leoopez/brocoli-and-ciruela/internal/store"
)

// maxPriceCents caps shop prices at 1,000 MXN: prices are symbolic, a
// donation to the association rather than a sale.
const maxPriceCents = 100_000

type listingRequest struct {
	Category    string `json:"category"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Species     string `json:"species"`
	Size        string `json:"size"`
	Condition   string `json:"condition"`
	Quantity    *int   `json:"quantity"`
	PriceCents  *int   `json:"price_cents"`
	Status      string `json:"status"`
}

// details validates the request. A new listing needs at least one in stock;
// an edit can set 0, which marks it sold out.
func (req *listingRequest) details(minQuantity int) (store.ListingDetails, error) {
	if req.Species == "" {
		req.Species = "any"
	}
	if req.Quantity == nil {
		req.Quantity = ptr(1)
	}
	err := errors.Join(
		cleanText("category", &req.Category, 1, maxLabelLen),
		cleanText("title", &req.Title, 1, maxTitleLen),
		cleanText("description", &req.Description, 0, maxDescriptionLen),
		checkOneOf("species", req.Species, speciesValues, true),
		checkOneOf("size", req.Size, sizeValues, false),
		checkOneOf("condition", req.Condition, conditionValues, true),
		checkStock(*req.Quantity, minQuantity),
		checkPrice(req.PriceCents),
		checkOneOf("status", req.Status, []string{store.ListingActive, store.ListingWithdrawn}, false),
	)
	if err != nil {
		return store.ListingDetails{}, err
	}
	return store.ListingDetails{
		Category: req.Category, Title: req.Title, Description: req.Description, Species: req.Species,
		Size: req.Size, Condition: req.Condition, Quantity: *req.Quantity, PriceCents: *req.PriceCents,
		Status: req.Status,
	}, nil
}

func checkStock(n, lo int) error {
	if n < lo || n > maxQuantity {
		return fmt.Errorf("quantity must be between %d and %d", lo, maxQuantity)
	}
	return nil
}

func checkPrice(cents *int) error {
	if cents == nil || *cents < 0 || *cents > maxPriceCents {
		return fmt.Errorf("price_cents is required and must be between 0 and %d", maxPriceCents)
	}
	return nil
}

func (s *server) createListing(w http.ResponseWriter, r *http.Request) {
	var req listingRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	d, err := req.details(1)
	if err != nil {
		writeInvalidBody(w, err)
		return
	}
	l, err := s.store.CreateListing(r.Context(), sessionFrom(r.Context()).user.ID, d)
	if s.listingError(w, r, err) {
		return
	}
	writeJSON(w, http.StatusCreated, l)
}

func (s *server) updateListing(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req listingRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	d, err := req.details(0)
	err = errors.Join(checkID("id", id, true), err)
	if err != nil {
		writeInvalidBody(w, err)
		return
	}
	l, err := s.store.UpdateListing(r.Context(), sessionFrom(r.Context()).user.ID, id, d)
	if s.listingError(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, l)
}

// listingError writes the response for a failed create or update, and
// reports whether there was an error.
func (s *server) listingError(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, store.ErrCategoryNotFound):
		writeError(w, http.StatusUnprocessableEntity, "category_not_found", "category must be a slug from /v1/categories")
	case errors.Is(err, store.ErrNotVerified):
		writeError(w, http.StatusForbidden, "not_verified", "only a verified association can list items; wait for the review to finish")
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "listing_not_found", "no listing with this id in your association's shop")
	default:
		s.internalError(w, r, err)
	}
	return true
}

func (s *server) myListings(w http.ResponseWriter, r *http.Request) {
	limit, err := intParam(r.URL.Query(), "limit", 1, maxLimit, defaultLimit)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_query", err.Error())
		return
	}
	listings, err := s.store.MyListings(r.Context(), sessionFrom(r.Context()).user.ID, limit)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list(listings))
}

// nearbyListings handles GET /v1/listings/nearby?lat=&lng=[&category=][&species=][&radius_m=][&limit=].
func (s *server) nearbyListings(w http.ResponseWriter, r *http.Request) {
	v := r.URL.Query()
	near, err := parseNearbyQuery(v)
	q := store.ListingsQuery{NearbyQuery: near, Category: v.Get("category"), Species: v.Get("species")}
	if err == nil {
		err = errors.Join(
			cleanText("category", &q.Category, 0, maxLabelLen),
			checkOneOf("species", q.Species, speciesValues, false),
		)
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_query", oneLine(err))
		return
	}
	listings, err := s.store.NearbyListings(r.Context(), q)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list(listings))
}
