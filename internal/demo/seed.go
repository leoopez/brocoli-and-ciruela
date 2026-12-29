// Package demo fills a development database with made-up members, their
// items and nearby associations, so the app has something to show in a city.
//
// The API runs Seed at startup when DEMO_USERS is set. It is safe to run on
// every start: it adds only what is missing, and the same index always makes
// the same owner, so a restart never duplicates anything and raising
// DEMO_USERS adds just the new owners.
package demo

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"math"
	"math/rand/v2"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Owner is one generated demo owner.
type Owner struct {
	Email, DisplayName string
	Home               Point // rounded to about 100 m, as the app saves locations
	Items              []Item
}

type Item struct {
	Category, Title, Description, Species, Size, Condition string
	Quantity                                               int
}

// MakeOwner returns the area's i-th demo owner, counting from 1. The same
// arguments always give the same owner.
func MakeOwner(a Area, i int) Owner {
	h := fnv.New64a()
	h.Write([]byte(a.Key))
	rng := rand.New(rand.NewPCG(h.Sum64(), uint64(i)))

	place := a.Neighborhoods[(i-1)%len(a.Neighborhoods)]
	// Up to about 600 m from the neighbourhood centre in each direction.
	jitter := func() float64 { return (rng.Float64()*2 - 1) * 0.0055 }
	home := Point{Name: place.Name, Lat: round(place.Lat + jitter()), Lng: round(place.Lng + jitter())}

	o := Owner{
		Email: fmt.Sprintf("demo-%s-%03d@example.com", a.Key, i),
		DisplayName: firstNames[rng.IntN(len(firstNames))] + " " +
			lastInitials[rng.IntN(len(lastInitials))],
		Home: home,
	}
	for _, t := range rng.Perm(len(itemTemplates))[:1+rng.IntN(4)] {
		tpl := itemTemplates[t]
		qty := 1
		if tpl.Category == "toys" || tpl.Category == "bowls" {
			qty += rng.IntN(3)
		}
		o.Items = append(o.Items, Item{
			Category: tpl.Category, Title: tpl.Title, Description: tpl.Description,
			Species: tpl.Species, Size: tpl.Size, Condition: conditions[rng.IntN(len(conditions))],
			Quantity: qty,
		})
	}
	return o
}

// Result says what Seed added.
type Result struct {
	Owners, Items, Associations, Needs, Listings int
}

// Seed makes sure the area has its demo associations and owners 1 to owners, each
// with a default pickup location and items. Demo owners have no password, so
// nobody can log in as them.
func Seed(ctx context.Context, pool *pgxpool.Pool, a Area, owners int) (Result, error) {
	var res Result
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		// One seeder at a time, if several API instances start together.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('demo-seed'))`); err != nil {
			return err
		}
		categories, err := categoryIDs(ctx, tx)
		if err != nil {
			return err
		}
		for _, as := range a.Associations {
			if err := seedAssociation(ctx, tx, a, as, categories, &res); err != nil {
				return fmt.Errorf("association %q: %w", as.Name, err)
			}
		}
		for i := 1; i <= owners; i++ {
			if err := seedOwner(ctx, tx, a, MakeOwner(a, i), categories, &res); err != nil {
				return fmt.Errorf("owner %d: %w", i, err)
			}
		}
		return nil
	})
	if err != nil {
		return Result{}, fmt.Errorf("seed demo data: %w", err)
	}
	return res, nil
}

func categoryIDs(ctx context.Context, tx pgx.Tx) (map[string]string, error) {
	rows, err := tx.Query(ctx, `SELECT slug, id::text FROM categories`)
	if err != nil {
		return nil, err
	}
	ids := map[string]string{}
	for rows.Next() {
		var slug, id string
		if err := rows.Scan(&slug, &id); err != nil {
			return nil, err
		}
		ids[slug] = id
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, t := range itemTemplates {
		if ids[t.Category] == "" {
			return nil, fmt.Errorf("category %q is missing: load db/seed.sql first (make seed)", t.Category)
		}
	}
	return ids, nil
}

func seedAssociation(ctx context.Context, tx pgx.Tx, a Area, as Association, categories map[string]string, res *Result) error {
	var id string
	err := tx.QueryRow(ctx, `
		INSERT INTO associations (name, city, country, location, status, reviewed_at)
		SELECT $1, $2, $3, ST_SetSRID(ST_MakePoint($5, $4), 4326)::geography,
		       CASE WHEN $6 THEN 'verified' ELSE 'pending' END::association_status,
		       CASE WHEN $6 THEN now() END
		WHERE NOT EXISTS (SELECT 1 FROM associations WHERE name = $1 AND country = $3)
		RETURNING id::text`,
		as.Name, a.City, a.Country, as.At.Lat, as.At.Lng, as.Verified,
	).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		// Seeded on an earlier start; its shop may be newer than it.
		err = tx.QueryRow(ctx, `SELECT id::text FROM associations WHERE name = $1 AND country = $2`,
			as.Name, a.Country).Scan(&id)
		if err != nil {
			return err
		}
		return seedListings(ctx, tx, id, as, categories, res)
	}
	if err != nil {
		return err
	}
	res.Associations++
	if err := seedListings(ctx, tx, id, as, categories, res); err != nil {
		return err
	}
	for _, n := range as.Needs {
		if categories[n.Category] == "" {
			return fmt.Errorf("category %q is missing", n.Category)
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO needs (association_id, category_id, title, species, size, quantity_requested, urgency)
			VALUES ($1, $2, $3, $4::pet_species, NULLIF($5, '')::item_size, $6, $7::need_urgency)`,
			id, categories[n.Category], n.Title, n.Species, n.Size, n.Quantity, n.Urgency)
		if err != nil {
			return err
		}
		res.Needs++
	}
	return nil
}

// seedListings stocks the association's shop if it has never had anything.
func seedListings(ctx context.Context, tx pgx.Tx, id string, as Association, categories map[string]string, res *Result) error {
	var stocked bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM listings WHERE association_id = $1)`, id).Scan(&stocked); err != nil || stocked {
		return err
	}
	for _, l := range as.Listings {
		if categories[l.Category] == "" {
			return fmt.Errorf("category %q is missing", l.Category)
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO listings (association_id, category_id, title, description, species, size,
			                      condition, quantity, price_cents)
			VALUES ($1, $2, $3, NULLIF($4, ''), $5::pet_species, NULLIF($6, '')::item_size,
			        $7::item_condition, $8, $9)`,
			id, categories[l.Category], l.Title, l.Description, l.Species, l.Size, l.Condition, l.Quantity, l.PriceCents)
		if err != nil {
			return err
		}
		res.Listings++
	}
	return nil
}

func seedOwner(ctx context.Context, tx pgx.Tx, a Area, o Owner, categories map[string]string, res *Result) error {
	var userID string
	err := tx.QueryRow(ctx, `
		INSERT INTO users (email, display_name, role, discoverable) VALUES ($1, $2, 'member', true)
		ON CONFLICT (email) DO NOTHING
		RETURNING id::text`, o.Email, o.DisplayName).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // seeded on an earlier start
	}
	if err != nil {
		return err
	}
	res.Owners++

	var locationID string
	err = tx.QueryRow(ctx, `
		INSERT INTO owner_locations (user_id, label, location, city, is_default)
		VALUES ($1, 'Casa', ST_SetSRID(ST_MakePoint($3, $2), 4326)::geography, $4, true)
		RETURNING id::text`, userID, o.Home.Lat, o.Home.Lng, a.City).Scan(&locationID)
	if err != nil {
		return err
	}
	for _, it := range o.Items {
		_, err := tx.Exec(ctx, `
			INSERT INTO items (owner_id, pickup_location_id, category_id, title, description,
			                   species, size, condition, quantity, location)
			SELECT $1, ol.id, $3, $4, NULLIF($5, ''), $6::pet_species, NULLIF($7, '')::item_size,
			       $8::item_condition, $9, ol.location
			FROM owner_locations ol WHERE ol.id = $2`,
			userID, locationID, categories[it.Category], it.Title, it.Description,
			it.Species, it.Size, it.Condition, it.Quantity)
		if err != nil {
			return err
		}
		res.Items++
	}
	return nil
}

func round(f float64) float64 { return math.Round(f*1000) / 1000 }
