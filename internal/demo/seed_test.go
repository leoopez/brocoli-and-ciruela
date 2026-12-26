package demo

import (
	"context"
	"math"
	"os"
	"reflect"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Categories, sizes and the rest must match db/migrations/001_init.sql.
var (
	categories = []string{"collars", "leashes", "harnesses", "beds", "bowls", "toys", "carriers",
		"crates", "clothing", "grooming", "litter", "other"}
	species = []string{"dog", "cat", "bird", "small_mammal", "reptile", "fish", "other", "any"}
	sizes   = []string{"", "xs", "s", "m", "l", "xl", "one_size"}
)

func TestMakeOwnerIsRepeatable(t *testing.T) {
	if !reflect.DeepEqual(MakeOwner(MexicoCity, 7), MakeOwner(MexicoCity, 7)) {
		t.Fatal("the same index made two different owners")
	}
	if reflect.DeepEqual(MakeOwner(MexicoCity, 7).Items, MakeOwner(MexicoCity, 8).Items) &&
		MakeOwner(MexicoCity, 7).Home == MakeOwner(MexicoCity, 8).Home {
		t.Fatal("two indexes made the same owner")
	}
}

func TestMexicoCityOwners(t *testing.T) {
	emails := map[string]bool{}
	perPlace := map[string]int{}
	for i := 1; i <= 100; i++ {
		o := MakeOwner(MexicoCity, i)
		if emails[o.Email] {
			t.Fatalf("duplicate email %s", o.Email)
		}
		emails[o.Email] = true
		perPlace[o.Home.Name]++

		// Inside Mexico City, and near its neighbourhood.
		if o.Home.Lat < 19.2 || o.Home.Lat > 19.6 || o.Home.Lng < -99.3 || o.Home.Lng > -98.9 {
			t.Fatalf("owner %d lives outside Mexico City: %+v", i, o.Home)
		}
		place := MexicoCity.Neighborhoods[(i-1)%len(MexicoCity.Neighborhoods)]
		if math.Abs(o.Home.Lat-place.Lat) > 0.006 || math.Abs(o.Home.Lng-place.Lng) > 0.006 {
			t.Fatalf("owner %d is far from %s: %+v", i, place.Name, o.Home)
		}

		if len(o.Items) < 1 || len(o.Items) > 4 {
			t.Fatalf("owner %d has %d items", i, len(o.Items))
		}
		for _, it := range o.Items {
			if !slices.Contains(categories, it.Category) || !slices.Contains(species, it.Species) ||
				!slices.Contains(sizes, it.Size) || !slices.Contains(conditions, it.Condition) || it.Quantity < 1 {
				t.Fatalf("owner %d has an invalid item %+v", i, it)
			}
		}
	}
	// Spread evenly: 100 owners over 20 neighbourhoods.
	for name, n := range perPlace {
		if n != 5 {
			t.Errorf("%s has %d owners, want 5", name, n)
		}
	}
}

func TestAssociationNeedsAreValid(t *testing.T) {
	for _, r := range MexicoCity.Associations {
		for _, n := range r.Needs {
			if !slices.Contains(categories, n.Category) || !slices.Contains(species, n.Species) ||
				!slices.Contains(sizes, n.Size) || !slices.Contains([]string{"low", "normal", "high"}, n.Urgency) ||
				n.Quantity < 1 {
				t.Errorf("%s: invalid need %+v", r.Name, n)
			}
		}
		for _, l := range r.Listings {
			if !slices.Contains(categories, l.Category) || !slices.Contains(species, l.Species) ||
				!slices.Contains(sizes, l.Size) || !slices.Contains(conditions, l.Condition) ||
				l.Quantity < 1 || l.PriceCents < 0 || l.PriceCents > 100_000 {
				t.Errorf("%s: invalid listing %+v", r.Name, l)
			}
		}
		if len(r.Listings) > 0 && !r.Verified {
			t.Errorf("%s: a pending association has a shop", r.Name)
		}
	}
}

// TestSeed runs against a migrated, seeded database (see `make test-db`).
func TestSeed(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	// An area of its own, so the test doesn't touch the app's demo data.
	area := MexicoCity
	area.Key = "seed-test"
	area.Associations = []Association{{Name: "Seed Test Association", At: area.Neighborhoods[0], Verified: true,
		Needs:    []Need{{Category: "beds", Title: "Beds", Species: "dog", Urgency: "high", Quantity: 2}},
		Listings: []Listing{{Category: "toys", Title: "Ball", Species: "dog", Condition: "new", Quantity: 3, PriceCents: 1500}}}}
	cleanup := func() {
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE email LIKE 'demo-seed-test-%'`)
		_, _ = pool.Exec(ctx, `DELETE FROM associations WHERE name = 'Seed Test Association'`)
	}
	cleanup()
	t.Cleanup(cleanup)

	first, err := Seed(ctx, pool, area, 5)
	if err != nil {
		t.Fatal(err)
	}
	if first.Owners != 5 || first.Associations != 1 || first.Needs != 1 || first.Listings != 1 || first.Items < 5 {
		t.Fatalf("first seed: %+v", first)
	}

	// A restart adds nothing; a bigger count adds only the new owners.
	again, err := Seed(ctx, pool, area, 5)
	if err != nil || again != (Result{}) {
		t.Fatalf("second seed: %+v, %v", again, err)
	}
	more, err := Seed(ctx, pool, area, 7)
	if err != nil || more.Owners != 2 || more.Associations != 0 {
		t.Fatalf("growing to 7: %+v, %v", more, err)
	}

	// An association seeded before shops existed gets its listings on the next start.
	if _, err := pool.Exec(ctx, `DELETE FROM listings WHERE association_id =
		(SELECT id FROM associations WHERE name = 'Seed Test Association')`); err != nil {
		t.Fatal(err)
	}
	restocked, err := Seed(ctx, pool, area, 7)
	if err != nil || restocked != (Result{Listings: 1}) {
		t.Fatalf("restocking: %+v, %v", restocked, err)
	}

	var owners, items, located int
	err = pool.QueryRow(ctx, `
		SELECT count(DISTINCT u.id), count(i.id),
		       count(i.id) FILTER (WHERE ST_Equals(i.location::geometry, ol.location::geometry))
		FROM users u
		JOIN owner_locations ol ON ol.user_id = u.id AND ol.is_default
		JOIN items i ON i.owner_id = u.id AND i.pickup_location_id = ol.id
		WHERE u.email LIKE 'demo-seed-test-%' AND u.password_hash IS NULL`).Scan(&owners, &items, &located)
	if err != nil {
		t.Fatal(err)
	}
	if owners != 7 || items != first.Items+more.Items || located != items {
		t.Fatalf("got %d owners with %d items (%d at their home), want 7 with %d",
			owners, items, located, first.Items+more.Items)
	}

	// The demo association is verified and found from a demo owner's home.
	home := MakeOwner(area, 1).Home
	var near int
	err = pool.QueryRow(ctx, `
		SELECT count(*) FROM associations
		WHERE name = 'Seed Test Association' AND status = 'verified'
		  AND ST_DWithin(location, ST_SetSRID(ST_MakePoint($2, $1), 4326)::geography, 15000)`,
		home.Lat, home.Lng).Scan(&near)
	if err != nil || near != 1 {
		t.Fatalf("association near the first owner: %d, %v", near, err)
	}
}
