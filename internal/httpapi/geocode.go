package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/leoopez/brocoli-and-ciruela/internal/geocode"
)

const (
	minAddressLen = 3
	maxAddressLen = 200
	geocodeLimit  = 5
)

// Geocoder turns an address into places. *geocode.Nominatim is one.
type Geocoder interface {
	Search(ctx context.Context, address string, limit int) ([]geocode.Place, error)
}

// Option changes how New's handler behaves.
type Option func(*server)

// WithGeocoder enables GET /v1/geocode. Without it, the route answers 503.
func WithGeocoder(g Geocoder) Option {
	return func(s *server) { s.geocoder = g }
}

// geocode finds places matching a typed address, for owners who don't share
// their browser's location. It saves nothing: the web app sends the chosen
// place to POST /v1/locations.
func (s *server) geocode(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	if err := cleanText("q", &q, minAddressLen, maxAddressLen); err != nil {
		writeInvalidBody(w, err)
		return
	}
	if s.geocoder == nil {
		writeError(w, http.StatusServiceUnavailable, "geocoder_unavailable", "address search is not available")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	places, err := s.geocoder.Search(ctx, q, geocodeLimit)
	if errors.Is(err, geocode.ErrUnavailable) || errors.Is(err, context.DeadlineExceeded) {
		s.log.Warn("geocoder failed", "err", err)
		writeError(w, http.StatusBadGateway, "geocoder_unavailable", "address search is not available right now, try again in a moment")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list(places))
}
