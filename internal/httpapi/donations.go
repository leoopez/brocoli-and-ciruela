package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/leoopez/brocoli-and-ciruela/internal/store"
)

// Allowed values, matching the enums in db/migrations/001_init.sql.
var (
	speciesValues   = []string{"dog", "cat", "bird", "small_mammal", "reptile", "fish", "other", "any"}
	sizeValues      = []string{"xs", "s", "m", "l", "xl", "one_size"}
	conditionValues = []string{"new", "like_new", "good", "fair"}
)

const (
	maxLabelLen       = 80
	maxTitleLen       = 120
	maxDescriptionLen = 2000
	maxQuantity       = 1000
)

type locationRequest struct {
	Label      string   `json:"label"`
	City       string   `json:"city"`
	PostalCode string   `json:"postal_code"`
	Lat        *float64 `json:"lat"`
	Lng        *float64 `json:"lng"`
	IsDefault  bool     `json:"is_default"`
}

func (s *server) createLocation(w http.ResponseWriter, r *http.Request) {
	var req locationRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Label) == "" {
		req.Label = "Home"
	}
	err := errors.Join(
		cleanText("label", &req.Label, 1, maxLabelLen),
		cleanText("city", &req.City, 0, maxLabelLen),
		cleanText("postal_code", &req.PostalCode, 0, 20),
		checkCoordinate("lat", req.Lat, 90),
		checkCoordinate("lng", req.Lng, 180),
	)
	if err != nil {
		writeInvalidBody(w, err)
		return
	}
	loc, err := s.store.CreateLocation(r.Context(), sessionFrom(r.Context()).user.ID, store.NewLocation{
		Label: req.Label, City: req.City, PostalCode: req.PostalCode,
		Lat: *req.Lat, Lng: *req.Lng, IsDefault: req.IsDefault,
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, loc)
}

func (s *server) listLocations(w http.ResponseWriter, r *http.Request) {
	locs, err := s.store.ListLocations(r.Context(), sessionFrom(r.Context()).user.ID)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list(locs))
}

type itemRequest struct {
	Category         string `json:"category"`
	Title            string `json:"title"`
	Description      string `json:"description"`
	Species          string `json:"species"`
	Size             string `json:"size"`
	Condition        string `json:"condition"`
	Quantity         *int   `json:"quantity"`
	PickupLocationID string `json:"pickup_location_id"`
}

func (s *server) createItem(w http.ResponseWriter, r *http.Request) {
	var req itemRequest
	if !decodeJSON(w, r, &req) {
		return
	}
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
		checkQuantity(*req.Quantity),
		checkID("pickup_location_id", req.PickupLocationID, false),
	)
	if err != nil {
		writeInvalidBody(w, err)
		return
	}
	item, err := s.store.CreateItem(r.Context(), sessionFrom(r.Context()).user.ID, store.NewItem{
		Category: req.Category, Title: req.Title, Description: req.Description, Species: req.Species,
		Size: req.Size, Condition: req.Condition, Quantity: *req.Quantity, PickupLocationID: req.PickupLocationID,
	})
	switch {
	case errors.Is(err, store.ErrCategoryNotFound):
		writeError(w, http.StatusUnprocessableEntity, "category_not_found", "category must be a slug from /v1/categories")
	case errors.Is(err, store.ErrLocationNotFound):
		writeError(w, http.StatusUnprocessableEntity, "location_not_found", "add a pickup location with POST /v1/locations first, or use the id of one of yours")
	case err != nil:
		s.internalError(w, r, err)
	default:
		writeJSON(w, http.StatusCreated, item)
	}
}

func (s *server) listItems(w http.ResponseWriter, r *http.Request) {
	limit, err := intParam(r.URL.Query(), "limit", 1, maxLimit, defaultLimit)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_query", err.Error())
		return
	}
	items, err := s.store.ListItems(r.Context(), sessionFrom(r.Context()).user.ID, limit)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list(items))
}

// nearbyNeeds handles GET /v1/needs/nearby?lat=&lng=[&category=][&species=][&size=][&radius_m=][&limit=].
func (s *server) nearbyNeeds(w http.ResponseWriter, r *http.Request) {
	v := r.URL.Query()
	near, err := parseNearbyQuery(v)
	q := store.NeedsQuery{NearbyQuery: near, Category: v.Get("category"), Species: v.Get("species"), Size: v.Get("size")}
	if err == nil {
		err = errors.Join(
			cleanText("category", &q.Category, 0, maxLabelLen),
			checkOneOf("species", q.Species, speciesValues, false),
			checkOneOf("size", q.Size, sizeValues, false),
		)
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_query", oneLine(err))
		return
	}
	needs, err := s.store.NearbyNeeds(r.Context(), q)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list(needs))
}

type matchRequest struct {
	ItemID   string `json:"item_id"`
	NeedID   string `json:"need_id"`
	Quantity *int   `json:"quantity"`
}

var proposeErrors = []struct {
	err    error
	status int
	code   string
}{
	{store.ErrItemNotFound, http.StatusNotFound, "item_not_found"},
	{store.ErrNeedNotFound, http.StatusNotFound, "need_not_found"},
	{store.ErrItemUnavailable, http.StatusConflict, "item_unavailable"},
	{store.ErrNeedClosed, http.StatusConflict, "need_closed"},
	{store.ErrAlreadyOffered, http.StatusConflict, "already_offered"},
	{store.ErrNotCompatible, http.StatusUnprocessableEntity, "not_compatible"},
	{store.ErrQuantity, http.StatusUnprocessableEntity, "quantity_too_large"},
}

func (s *server) proposeMatch(w http.ResponseWriter, r *http.Request) {
	var req matchRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	err := errors.Join(checkID("item_id", req.ItemID, true), checkID("need_id", req.NeedID, true))
	quantity := 0 // as many as fit
	if req.Quantity != nil {
		quantity = *req.Quantity
		err = errors.Join(err, checkQuantity(quantity))
	}
	if err != nil {
		writeInvalidBody(w, err)
		return
	}
	match, err := s.store.ProposeMatch(r.Context(), sessionFrom(r.Context()).user.ID, req.ItemID, req.NeedID, quantity)
	for _, e := range proposeErrors {
		if errors.Is(err, e.err) {
			writeError(w, e.status, e.code, e.err.Error())
			return
		}
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, match)
}

func (s *server) listMatches(w http.ResponseWriter, r *http.Request) {
	limit, err := intParam(r.URL.Query(), "limit", 1, maxLimit, defaultLimit)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_query", err.Error())
		return
	}
	matches, err := s.store.ListMatches(r.Context(), sessionFrom(r.Context()).user.ID, limit)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list(matches))
}

// --- validation ---

// cleanText trims a field and checks its length. Postgres text can't hold NUL.
func cleanText(name string, v *string, lo, hi int) error {
	*v = strings.TrimSpace(*v)
	if n := utf8.RuneCountInString(*v); n < lo || n > hi || strings.ContainsRune(*v, 0) {
		return fmt.Errorf("%s must be %d to %d characters", name, lo, hi)
	}
	return nil
}

func checkOneOf(name, v string, allowed []string, required bool) error {
	if (v == "" && !required) || slices.Contains(allowed, v) {
		return nil
	}
	return fmt.Errorf("%s must be one of %s", name, strings.Join(allowed, ", "))
}

func checkCoordinate(name string, v *float64, limit float64) error {
	if v == nil || *v < -limit || *v > limit {
		return fmt.Errorf("%s is required and must be between %g and %g", name, -limit, limit)
	}
	return nil
}

func checkQuantity(n int) error {
	if n < 1 || n > maxQuantity {
		return fmt.Errorf("quantity must be between 1 and %d", maxQuantity)
	}
	return nil
}

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)

func checkID(name, v string, required bool) error {
	if (v == "" && !required) || uuidPattern.MatchString(v) {
		return nil
	}
	return fmt.Errorf("%s must be a UUID", name)
}

// oneLine turns joined errors into one message that names every problem.
func oneLine(err error) string { return strings.ReplaceAll(err.Error(), "\n", "; ") }

func writeInvalidBody(w http.ResponseWriter, err error) {
	writeError(w, http.StatusBadRequest, "invalid_body", oneLine(err))
}
