package geocode

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSearch(t *testing.T) {
	var got *http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		w.Write([]byte(`[
			{"lat":"40.44123","lon":"-3.68834","display_name":"Calle de Serrano 1, Madrid",
			 "address":{"city":"Madrid","postcode":"28001"}},
			{"lat":"41.5","lon":"2.1","display_name":"Sant Cugat","address":{"town":"Sant Cugat"}},
			{"lat":"bad","lon":"2.1","display_name":"Skipped"}
		]`))
	}))
	defer srv.Close()

	places, err := NewNominatim(srv.URL, "test-app/1", nil).Search(context.Background(), "Serrano 1, Madrid", 5)
	if err != nil {
		t.Fatal(err)
	}
	want := []Place{
		{Name: "Calle de Serrano 1, Madrid", City: "Madrid", PostalCode: "28001", Lat: 40.441, Lng: -3.688},
		{Name: "Sant Cugat", City: "Sant Cugat", Lat: 41.5, Lng: 2.1},
	}
	if len(places) != len(want) || places[0] != want[0] || places[1] != want[1] {
		t.Fatalf("got %+v", places)
	}
	q := got.URL.Query()
	if got.URL.Path != "/search" || q.Get("q") != "Serrano 1, Madrid" || q.Get("format") != "jsonv2" ||
		q.Get("limit") != "5" || got.Header.Get("User-Agent") != "test-app/1" {
		t.Fatalf("request: %s %v", got.URL, got.Header)
	}
}

func TestSearchFailures(t *testing.T) {
	for name, handler := range map[string]http.HandlerFunc{
		"error status": func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTooManyRequests) },
		"not json":     func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("<html>")) },
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(handler)
			defer srv.Close()
			_, err := NewNominatim(srv.URL, "test", nil).Search(context.Background(), "x", 1)
			if !errors.Is(err, ErrUnavailable) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestSearchWaitsBetweenRequests(t *testing.T) {
	var starts []time.Time
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		starts = append(starts, time.Now())
		w.Write([]byte(`[]`))
	}))
	defer srv.Close()
	n := NewNominatim(srv.URL, "test", nil)
	n.interval = 50 * time.Millisecond

	for range 3 {
		if _, err := n.Search(context.Background(), "x", 1); err != nil {
			t.Fatal(err)
		}
	}
	for i := 1; i < len(starts); i++ {
		if gap := starts[i].Sub(starts[i-1]); gap < 45*time.Millisecond {
			t.Fatalf("request %d came %v after the previous one", i, gap)
		}
	}
}
