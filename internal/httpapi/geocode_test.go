package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"testing"

	"github.com/leoopez/brocoli-and-ciruela/internal/geocode"
)

type fakeGeocoder struct {
	places []geocode.Place
	err    error
	asked  string
}

func (f *fakeGeocoder) Search(_ context.Context, address string, _ int) ([]geocode.Place, error) {
	f.asked = address
	return f.places, f.err
}

func geocodeServer(g Geocoder) http.Handler {
	return New(loggedInStore{}, slog.New(slog.NewTextHandler(io.Discard, nil)), WithGeocoder(g))
}

func TestGeocode(t *testing.T) {
	g := &fakeGeocoder{places: []geocode.Place{{Name: "Serrano 1, Madrid", City: "Madrid", Lat: 40.441, Lng: -3.688}}}
	rec := send(t, geocodeServer(g), http.MethodGet, "/v1/geocode?q=+Serrano+1%2C+Madrid+", "tok", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	var body listResponse[geocode.Place]
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if len(body.Data) != 1 || body.Data[0] != g.places[0] || g.asked != "Serrano 1, Madrid" {
		t.Fatalf("got %s, asked %q", rec.Body, g.asked)
	}
}

func TestGeocodeErrors(t *testing.T) {
	cases := []struct {
		name, target string
		g            Geocoder
		status       int
		code         string
	}{
		{"no query", "/v1/geocode", &fakeGeocoder{}, 400, "invalid_body"},
		{"too short", "/v1/geocode?q=ab", &fakeGeocoder{}, 400, "invalid_body"},
		{"no geocoder", "/v1/geocode?q=Madrid", nil, 503, "geocoder_unavailable"},
		{"geocoder down", "/v1/geocode?q=Madrid", &fakeGeocoder{err: fmt.Errorf("%w: 429", geocode.ErrUnavailable)}, 502, "geocoder_unavailable"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := geocodeServer(c.g)
			if c.g == nil {
				h = newTestServer(loggedInStore{})
			}
			rec := send(t, h, http.MethodGet, c.target, "tok", "")
			if rec.Code != c.status || errorCode(t, rec) != c.code {
				t.Fatalf("got %d %s", rec.Code, rec.Body)
			}
		})
	}
}

func TestGeocodeNeedsLogin(t *testing.T) {
	rec := send(t, geocodeServer(&fakeGeocoder{}), http.MethodGet, "/v1/geocode?q=Madrid", "", "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("got %d", rec.Code)
	}
}
