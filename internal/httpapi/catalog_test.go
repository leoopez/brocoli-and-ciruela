package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/leoopez/brocoli-and-ciruela/internal/store"
)

// fakeStore implements the catalog methods. Calling any other Store method
// panics on the nil embedded interface, which flags an unexpected store call.
type fakeStore struct {
	Store
	pingErr   error
	nearby    []store.NearbyAssociation
	err       error
	lastQuery store.NearbyQuery
}

func (f *fakeStore) Ping(context.Context) error { return f.pingErr }

func (f *fakeStore) ListCategories(context.Context) ([]store.Category, error) {
	return []store.Category{{ID: "c1", Slug: "beds", Name: "Beds"}}, f.err
}

func (f *fakeStore) NearbyAssociations(_ context.Context, q store.NearbyQuery) ([]store.NearbyAssociation, error) {
	f.lastQuery = q
	return f.nearby, f.err
}

func newTestServer(st Store) http.Handler {
	return New(st, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func get(t *testing.T, h http.Handler, target string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func TestNearbyAssociationsValidation(t *testing.T) {
	cases := map[string]string{
		"missing lat":       "/v1/associations/nearby?lng=-3.7",
		"missing lng":       "/v1/associations/nearby?lat=40.4",
		"lat not a number":  "/v1/associations/nearby?lat=abc&lng=-3.7",
		"lat NaN":           "/v1/associations/nearby?lat=NaN&lng=-3.7",
		"lng Inf":           "/v1/associations/nearby?lat=40.4&lng=Inf",
		"lat out of range":  "/v1/associations/nearby?lat=91&lng=-3.7",
		"lng out of range":  "/v1/associations/nearby?lat=40.4&lng=-181",
		"radius too large":  "/v1/associations/nearby?lat=40.4&lng=-3.7&radius_m=50001",
		"radius zero":       "/v1/associations/nearby?lat=40.4&lng=-3.7&radius_m=0",
		"limit not integer": "/v1/associations/nearby?lat=40.4&lng=-3.7&limit=1.5",
		"limit too large":   "/v1/associations/nearby?lat=40.4&lng=-3.7&limit=101",
	}
	for name, target := range cases {
		t.Run(name, func(t *testing.T) {
			rec := get(t, newTestServer(&fakeStore{}), target)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body %s", rec.Code, rec.Body)
			}
			var body errorBody
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Error.Code != "invalid_query" {
				t.Fatalf("unexpected error body %s", rec.Body)
			}
		})
	}
}

func TestNearbyAssociationsDefaultsAndResponse(t *testing.T) {
	st := &fakeStore{nearby: []store.NearbyAssociation{{ID: "r1", Name: "Sample", DistanceM: 2990}}}
	rec := get(t, newTestServer(st), "/v1/associations/nearby?lat=40.441&lng=-3.6883")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; body %s", rec.Code, rec.Body)
	}
	want := store.NearbyQuery{Lat: 40.441, Lng: -3.6883, RadiusM: defaultRadiusM, Limit: defaultLimit}
	if st.lastQuery != want {
		t.Fatalf("query = %+v, want %+v", st.lastQuery, want)
	}
	var body listResponse[store.NearbyAssociation]
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Data) != 1 || body.Data[0].ID != "r1" {
		t.Fatalf("unexpected body %s", rec.Body)
	}
}

func TestEmptyListIsArrayNotNull(t *testing.T) {
	rec := get(t, newTestServer(&fakeStore{}), "/v1/associations/nearby?lat=0&lng=0")
	if got := rec.Body.String(); got != "{\"data\":[]}\n" {
		t.Fatalf("body = %q", got)
	}
}

func TestStoreErrorIs500(t *testing.T) {
	rec := get(t, newTestServer(&fakeStore{err: errors.New("boom")}), "/v1/categories")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestReadyz(t *testing.T) {
	if rec := get(t, newTestServer(&fakeStore{}), "/readyz"); rec.Code != http.StatusOK {
		t.Fatalf("ready: status = %d", rec.Code)
	}
	if rec := get(t, newTestServer(&fakeStore{pingErr: errors.New("down")}), "/readyz"); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("not ready: status = %d", rec.Code)
	}
}

func TestWrongMethodIs405(t *testing.T) {
	rec := httptest.NewRecorder()
	newTestServer(&fakeStore{}).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/categories", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d", rec.Code)
	}
}
