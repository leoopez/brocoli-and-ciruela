package store

import (
	"context"

	"github.com/jackc/pgx/v5"
)

type NearbyQuery struct {
	Lat, Lng float64
	RadiusM  float64
	Limit    int
}

// NearbyRefuge is a refuge with its distance from the search point.
// Refuge locations are public, so the exact point is returned.
type NearbyRefuge struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	City      *string `json:"city"`
	Country   string  `json:"country"`
	Lat       float64 `json:"lat"`
	Lng       float64 `json:"lng"`
	DistanceM int     `json:"distance_m"`
	Verified  bool    `json:"verified"`
	OpenNeeds int     `json:"open_needs"`
}

func (s *Store) NearbyRefuges(ctx context.Context, q NearbyQuery) ([]NearbyRefuge, error) {
	rows, err := s.pool.Query(ctx, `
		WITH origin AS (
		  SELECT ST_SetSRID(ST_MakePoint($2::float8, $1::float8), 4326)::geography AS g
		)
		SELECT r.id::text, r.name, r.city, r.country,
		       ST_Y(r.location::geometry), ST_X(r.location::geometry),
		       round(ST_Distance(r.location, o.g))::int AS distance_m,
		       r.verified_at IS NOT NULL,
		       (SELECT count(*)::int FROM needs n
		         WHERE n.refuge_id = r.id AND n.status IN ('open', 'partially_fulfilled'))
		FROM refuges r, origin o
		WHERE r.deleted_at IS NULL
		  AND ST_DWithin(r.location, o.g, $3::float8)
		ORDER BY distance_m, r.id
		LIMIT $4`,
		q.Lat, q.Lng, q.RadiusM, q.Limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[NearbyRefuge])
}
