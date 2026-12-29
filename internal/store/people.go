package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// PeopleQuery searches for members near a point, optionally by name.
type PeopleQuery struct {
	NearbyQuery
	Name string // part of their display name, case ignored; empty for anyone
}

// NearbyMember is another member who chose to be discoverable, as the
// searching member sees them. Their address stays private: only the city and
// a distance rounded up to the whole kilometre are shown, never a point.
type NearbyMember struct {
	UserID        string  `json:"user_id"`
	DisplayName   string  `json:"display_name"`
	City          *string `json:"city"`
	DistanceKm    int     `json:"distance_km"`
	MutualFriends int     `json:"mutual_friends"`
	// Where the searcher stands with them: friends, incoming, outgoing, or
	// nil when neither has asked.
	Status *string `json:"status"`
}

// NearbyMembers finds discoverable members whose default address is within
// the radius, nearest first, leaving out the searcher. The searcher's own
// setting doesn't matter: looking is always allowed.
func (s *Store) NearbyMembers(ctx context.Context, userID string, q PeopleQuery) ([]NearbyMember, error) {
	rows, err := s.pool.Query(ctx, `
		WITH origin AS (
		  SELECT ST_SetSRID(ST_MakePoint($3::float8, $2::float8), 4326)::geography AS g
		),
		mine AS (  -- the searcher's friends
		  SELECT CASE WHEN requester_id = $1 THEN addressee_id ELSE requester_id END AS id
		  FROM friendships
		  WHERE status = 'accepted' AND (requester_id = $1 OR addressee_id = $1)
		)
		SELECT u.id::text, u.display_name, l.city,
		       greatest(1, ceil(ST_Distance(l.location, o.g) / 1000))::int AS distance_km,
		       (SELECT count(*)::int FROM friendships f JOIN mine m
		          ON m.id = CASE WHEN f.requester_id = u.id THEN f.addressee_id ELSE f.requester_id END
		        WHERE f.status = 'accepted' AND (f.requester_id = u.id OR f.addressee_id = u.id)),
		       (SELECT CASE WHEN f.status = 'accepted' THEN 'friends'
		                    WHEN f.addressee_id = $1   THEN 'incoming'
		                    ELSE 'outgoing' END
		        FROM friendships f
		        WHERE (f.requester_id = $1 AND f.addressee_id = u.id)
		           OR (f.requester_id = u.id AND f.addressee_id = $1))
		FROM users u
		JOIN owner_locations l ON l.user_id = u.id AND l.is_default
		CROSS JOIN origin o
		WHERE u.role = 'member' AND u.discoverable AND u.deleted_at IS NULL
		  AND u.id <> $1
		  AND ST_DWithin(l.location, o.g, $4::float8)
		  AND ($5 = '' OR u.display_name ILIKE '%' || replace(replace(replace($5, '\', '\\'), '%', '\%'), '_', '\_') || '%')
		ORDER BY distance_km, lower(u.display_name), u.id
		LIMIT $6`,
		userID, q.Lat, q.Lng, q.RadiusM, q.Name, q.Limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[NearbyMember])
}

// SetDiscoverable turns the member's people-nearby visibility on or off.
func (s *Store) SetDiscoverable(ctx context.Context, userID string, on bool) (User, error) {
	var u User
	err := s.pool.QueryRow(ctx, `
		UPDATE users u SET discoverable = $2
		WHERE u.id = $1 AND u.deleted_at IS NULL
		RETURNING `+userColumns, userID, on).Scan(userFields(&u)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return u, err
}
