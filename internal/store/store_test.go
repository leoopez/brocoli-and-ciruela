package store

import (
	"context"
	"os"
	"testing"
)

// These tests need a migrated and seeded database (see `make test-db`).
// They are skipped when TEST_DATABASE_URL is unset.
func testStore(t *testing.T) *Store {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	pool, err := Connect(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return New(pool)
}

func TestListCategories(t *testing.T) {
	s := testStore(t)
	cats, err := s.ListCategories(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cats {
		if c.Slug == "beds" {
			return
		}
	}
	t.Fatalf("seeded category %q not found in %+v", "beds", cats)
}

// The seed puts the member's home about 3 km from Sample Refuge in Madrid,
// a verified association.
func TestNearbyAssociations(t *testing.T) {
	s := testStore(t)
	home := NearbyQuery{Lat: 40.4410, Lng: -3.6883, Limit: 20}

	home.RadiusM = 15_000
	got, err := s.NearbyAssociations(context.Background(), home)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d associations, want 1: %+v", len(got), got)
	}
	r := got[0]
	if r.Name != "Sample Refuge" || r.OpenNeeds != 1 {
		t.Fatalf("unexpected association %+v", r)
	}
	if r.DistanceM < 2500 || r.DistanceM > 3500 {
		t.Fatalf("distance = %d m, want about 3000", r.DistanceM)
	}
	if r.Lat < 40.41 || r.Lat > 40.42 || r.Lng < -3.71 || r.Lng > -3.70 {
		t.Fatalf("lat/lng swapped or wrong: %+v", r)
	}

	home.RadiusM = 1_000
	got, err = s.NearbyAssociations(context.Background(), home)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("got %d associations within 1 km, want 0", len(got))
	}
}
