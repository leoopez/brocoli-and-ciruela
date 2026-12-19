package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

var (
	ErrCategoryNotFound = errors.New("category not found")
	ErrLocationNotFound = errors.New("pickup location not found")
)

// Item is an owner's listing. It leaves out the location on purpose.
type Item struct {
	ID               string    `json:"id"`
	Category         string    `json:"category"`
	Title            string    `json:"title"`
	Description      *string   `json:"description"`
	Species          string    `json:"species"`
	Size             *string   `json:"size"`
	Condition        string    `json:"condition"`
	Quantity         int       `json:"quantity"`
	Status           string    `json:"status"`
	PickupLocationID *string   `json:"pickup_location_id"`
	CreatedAt        time.Time `json:"created_at"`
}

const itemColumns = `i.id::text, c.slug, i.title, i.description, i.species::text, i.size::text,
	i.condition::text, i.quantity, i.status::text, i.pickup_location_id::text, i.created_at`

type NewItem struct {
	Category         string // slug
	Title            string
	Description      string
	Species          string
	Size             string // empty = not stated
	Condition        string
	Quantity         int
	PickupLocationID string // empty = the owner's default
}

func (s *Store) CreateItem(ctx context.Context, ownerID string, ni NewItem) (Item, error) {
	var categoryID string
	err := s.pool.QueryRow(ctx, `SELECT id::text FROM categories WHERE slug = $1`, ni.Category).Scan(&categoryID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Item{}, ErrCategoryNotFound
	}
	if err != nil {
		return Item{}, err
	}

	// Selecting from owner_locations copies the point onto the item, and
	// inserts nothing if the location is missing or someone else's.
	rows, err := s.pool.Query(ctx, `
		WITH i AS (
		  INSERT INTO items (owner_id, pickup_location_id, category_id, title, description,
		                     species, size, condition, quantity, location)
		  SELECT l.user_id, l.id, $2::uuid, $3::text, NULLIF($4, ''), $5::pet_species,
		         NULLIF($6, '')::item_size, $7::item_condition, $8::int, l.location
		  FROM owner_locations l
		  WHERE l.user_id = $1
		    AND CASE WHEN $9::text = '' THEN l.is_default ELSE l.id = NULLIF($9::text, '')::uuid END
		  RETURNING *
		)
		SELECT `+itemColumns+` FROM i JOIN categories c ON c.id = i.category_id`,
		ownerID, categoryID, ni.Title, ni.Description, ni.Species, ni.Size, ni.Condition, ni.Quantity, ni.PickupLocationID)
	if err != nil {
		return Item{}, err
	}
	item, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Item])
	if errors.Is(err, pgx.ErrNoRows) {
		return Item{}, ErrLocationNotFound
	}
	return item, err
}

// ListItems returns the owner's own listings, newest first.
func (s *Store) ListItems(ctx context.Context, ownerID string, limit int) ([]Item, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+itemColumns+`
		FROM items i JOIN categories c ON c.id = i.category_id
		WHERE i.owner_id = $1
		ORDER BY i.created_at DESC, i.id
		LIMIT $2`, ownerID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Item])
}
