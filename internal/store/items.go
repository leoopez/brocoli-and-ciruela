package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

var (
	ErrCategoryNotFound = errors.New("category not found")
	ErrLocationNotFound = errors.New("pickup location not found")
	ErrTooManyPhotos    = fmt.Errorf("an item can have at most %d photos", MaxItemPhotos)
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
	Photos           []Photo   `json:"photos"`
}

// Photo is one of an item's photos. URL is a path on the API.
type Photo struct {
	ID  string `json:"id"`
	URL string `json:"url"`
}

// PhotoURLPrefix is the API route that serves a photo by its storage key.
const PhotoURLPrefix = "/v1/photos/"

// MaxItemPhotos is how many photos an item can have.
const MaxItemPhotos = 5

const itemColumns = `i.id::text, c.slug, i.title, i.description, i.species::text, i.size::text,
	i.condition::text, i.quantity, i.status::text, i.pickup_location_id::text, i.created_at,
	COALESCE((SELECT json_agg(json_build_object('id', p.id, 'url', '` + PhotoURLPrefix + `' || p.storage_key)
	                          ORDER BY p.position)
	          FROM item_photos p WHERE p.item_id = i.id), '[]')`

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

// AddItemPhoto records a stored photo as the last of the owner's item.
// It returns ErrItemNotFound if the item is missing or someone else's.
func (s *Store) AddItemPhoto(ctx context.Context, ownerID, itemID, storageKey string) (Photo, error) {
	var photo Photo
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Locking the item makes concurrent uploads take turns for a position.
		var count int
		err := tx.QueryRow(ctx, `
			SELECT (SELECT count(*) FROM item_photos p WHERE p.item_id = i.id)
			FROM items i WHERE i.id = $1 AND i.owner_id = $2
			FOR UPDATE`, itemID, ownerID).Scan(&count)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrItemNotFound
		}
		if err != nil {
			return err
		}
		if count >= MaxItemPhotos {
			return ErrTooManyPhotos
		}
		return tx.QueryRow(ctx, `
			INSERT INTO item_photos (item_id, storage_key, position)
			SELECT $1, $2, COALESCE(max(position) + 1, 0) FROM item_photos WHERE item_id = $1
			RETURNING id::text, $3 || storage_key`, itemID, storageKey, PhotoURLPrefix).Scan(&photo.ID, &photo.URL)
	})
	return photo, err
}
