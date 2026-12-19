package store

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Location is a place an owner hands items off from. Its exact point is
// private: return it only to the owner.
type Location struct {
	ID         string  `json:"id"`
	Label      string  `json:"label"`
	City       *string `json:"city"`
	PostalCode *string `json:"postal_code"`
	Lat        float64 `json:"lat"`
	Lng        float64 `json:"lng"`
	IsDefault  bool    `json:"is_default"`
}

const locationColumns = `l.id::text, l.label, l.city, l.postal_code,
	ST_Y(l.location::geometry), ST_X(l.location::geometry), l.is_default`

type NewLocation struct {
	Label, City, PostalCode string
	Lat, Lng                float64
	IsDefault               bool
}

// CreateLocation adds a pickup location. An owner's first one is always the
// default; a later one marked default replaces the previous default.
func (s *Store) CreateLocation(ctx context.Context, userID string, nl NewLocation) (Location, error) {
	var loc Location
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Serialize per user, so two requests can't both become the default.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM users WHERE id = $1 FOR UPDATE`, userID); err != nil {
			return err
		}
		if nl.IsDefault {
			if _, err := tx.Exec(ctx,
				`UPDATE owner_locations SET is_default = false WHERE user_id = $1 AND is_default`, userID); err != nil {
				return err
			}
		}
		rows, err := tx.Query(ctx, `
			INSERT INTO owner_locations AS l (user_id, label, city, postal_code, location, is_default)
			VALUES ($1, $2, NULLIF($3, ''), NULLIF($4, ''),
			        ST_SetSRID(ST_MakePoint($6::float8, $5::float8), 4326)::geography,
			        NOT EXISTS (SELECT 1 FROM owner_locations WHERE user_id = $1 AND is_default))
			RETURNING `+locationColumns,
			userID, nl.Label, nl.City, nl.PostalCode, nl.Lat, nl.Lng)
		if err != nil {
			return err
		}
		loc, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Location])
		return err
	})
	return loc, err
}

func (s *Store) ListLocations(ctx context.Context, userID string) ([]Location, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+locationColumns+`
		FROM owner_locations l
		WHERE l.user_id = $1
		ORDER BY l.is_default DESC, l.created_at, l.id`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Location])
}
