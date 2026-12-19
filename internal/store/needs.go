package store

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// NeedsQuery finds needs an item could meet. Empty filters match everything.
type NeedsQuery struct {
	NearbyQuery
	Category string // slug
	Species  string
	Size     string
}

type NearbyNeed struct {
	ID             string  `json:"id"`
	Title          string  `json:"title"`
	Description    *string `json:"description"`
	Category       string  `json:"category"`
	Species        string  `json:"species"`
	Size           *string `json:"size"` // null = any size
	Urgency        string  `json:"urgency"`
	StillNeeded    int     `json:"still_needed"`
	RefugeID       string  `json:"refuge_id"`
	RefugeName     string  `json:"refuge_name"`
	RefugeVerified bool    `json:"refuge_verified"`
	DistanceM      int     `json:"distance_m"`
}

// needOpen is true for needs that still accept offers.
const needOpen = `(n.status IN ('open', 'partially_fulfilled')
	AND (n.expires_at IS NULL OR n.expires_at > now())
	AND r.deleted_at IS NULL)`

func (s *Store) NearbyNeeds(ctx context.Context, q NeedsQuery) ([]NearbyNeed, error) {
	rows, err := s.pool.Query(ctx, `
		WITH origin AS (
		  SELECT ST_SetSRID(ST_MakePoint($2::float8, $1::float8), 4326)::geography AS g
		)
		SELECT n.id::text, n.title, n.description, c.slug, n.species::text, n.size::text,
		       n.urgency::text, n.quantity_requested - n.quantity_fulfilled,
		       r.id::text, r.name, r.verified_at IS NOT NULL,
		       round(ST_Distance(r.location, o.g))::int AS distance_m
		FROM origin o
		JOIN refuges r    ON ST_DWithin(r.location, o.g, $3::float8)
		JOIN needs n      ON n.refuge_id = r.id
		JOIN categories c ON c.id = n.category_id
		WHERE `+needOpen+`
		  AND ($5::text = '' OR c.slug = $5)
		  AND ($6::text IN ('', 'any') OR n.species = 'any' OR n.species::text = $6)
		  AND ($7::text = '' OR n.size IS NULL OR n.size::text = $7)
		ORDER BY n.urgency DESC, distance_m, n.id
		LIMIT $4`,
		q.Lat, q.Lng, q.RadiusM, q.Limit, q.Category, q.Species, q.Size)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[NearbyNeed])
}
