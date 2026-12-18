package httpapi

import (
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"

	"github.com/leoopez/brocoli-and-ciruela/internal/store"
)

const (
	defaultRadiusM = 15_000
	maxRadiusM     = 50_000
	defaultLimit   = 20
	maxLimit       = 100
)

func (s *server) listCategories(w http.ResponseWriter, r *http.Request) {
	cats, err := s.store.ListCategories(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list(cats))
}

// nearbyRefuges handles GET /v1/refuges/nearby?lat=&lng=[&radius_m=][&limit=].
func (s *server) nearbyRefuges(w http.ResponseWriter, r *http.Request) {
	q, err := parseNearbyQuery(r.URL.Query())
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_query", err.Error())
		return
	}
	refuges, err := s.store.NearbyRefuges(r.Context(), q)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list(refuges))
}

func parseNearbyQuery(v url.Values) (store.NearbyQuery, error) {
	lat, err := floatParam(v, "lat", -90, 90, nil)
	if err != nil {
		return store.NearbyQuery{}, err
	}
	lng, err := floatParam(v, "lng", -180, 180, nil)
	if err != nil {
		return store.NearbyQuery{}, err
	}
	radius, err := floatParam(v, "radius_m", 1, maxRadiusM, ptr(float64(defaultRadiusM)))
	if err != nil {
		return store.NearbyQuery{}, err
	}
	limit, err := intParam(v, "limit", 1, maxLimit, defaultLimit)
	if err != nil {
		return store.NearbyQuery{}, err
	}
	return store.NearbyQuery{Lat: lat, Lng: lng, RadiusM: radius, Limit: limit}, nil
}

// floatParam reads a finite number in [lo, hi]. With def nil the parameter is required.
func floatParam(v url.Values, name string, lo, hi float64, def *float64) (float64, error) {
	raw := v.Get(name)
	if raw == "" {
		if def == nil {
			return 0, fmt.Errorf("%s is required", name)
		}
		return *def, nil
	}
	f, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, fmt.Errorf("%s must be a number", name)
	}
	if f < lo || f > hi {
		return 0, fmt.Errorf("%s must be between %g and %g", name, lo, hi)
	}
	return f, nil
}

func intParam(v url.Values, name string, lo, hi, def int) (int, error) {
	raw := v.Get(name)
	if raw == "" {
		return def, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer", name)
	}
	if n < lo || n > hi {
		return 0, fmt.Errorf("%s must be between %d and %d", name, lo, hi)
	}
	return n, nil
}

func ptr[T any](v T) *T { return &v }
