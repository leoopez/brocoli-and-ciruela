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
	ID              string  `json:"id"`
	Title           string  `json:"title"`
	Description     *string `json:"description"`
	Category        string  `json:"category"`
	Species         string  `json:"species"`
	Size            *string `json:"size"` // null = any size
	Urgency         string  `json:"urgency"`
	StillNeeded     int     `json:"still_needed"`
	AssociationID   string  `json:"association_id"`
	AssociationName string  `json:"association_name"`
	DistanceM       int     `json:"distance_m"`
}

// needOpen is true for needs that still accept offers: open, not expired,
// and posted by a verified association.
const needOpen = `(n.status IN ('open', 'partially_fulfilled')
	AND (n.expires_at IS NULL OR n.expires_at > now())
	AND ` + associationPublic + `)`

func (s *Store) NearbyNeeds(ctx context.Context, q NeedsQuery) ([]NearbyNeed, error) {
	rows, err := s.pool.Query(ctx, `
		WITH origin AS (
		  SELECT ST_SetSRID(ST_MakePoint($2::float8, $1::float8), 4326)::geography AS g
		)
		SELECT n.id::text, n.title, n.description, c.slug, n.species::text, n.size::text,
		       n.urgency::text, n.quantity_requested - n.quantity_fulfilled,
		       a.id::text, a.name,
		       round(ST_Distance(a.location, o.g))::int AS distance_m
		FROM origin o
		JOIN associations a ON ST_DWithin(a.location, o.g, $3::float8)
		JOIN needs n        ON n.association_id = a.id
		JOIN categories c   ON c.id = n.category_id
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
