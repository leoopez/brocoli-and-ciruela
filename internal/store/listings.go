package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Shop listing statuses. A listing members can see is active, has stock, and
// belongs to a verified association.
const (
	ListingActive    = "active"
	ListingWithdrawn = "withdrawn"
)

var ErrNotVerified = errors.New("only a verified association can do this")

// Listing is an item in an association's shop, as the association sees it.
type Listing struct {
	ID          string    `json:"id"`
	Category    string    `json:"category"`
	Title       string    `json:"title"`
	Description *string   `json:"description"`
	Species     string    `json:"species"`
	Size        *string   `json:"size"`
	Condition   string    `json:"condition"`
	Quantity    int       `json:"quantity"`
	PriceCents  int       `json:"price_cents"`
	Currency    string    `json:"currency"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

const listingColumns = `l.id::text, c.slug, l.title, l.description, l.species::text, l.size::text,
	l.condition::text, l.quantity, l.price_cents, l.currency::text, l.status::text,
	l.created_at, l.updated_at`

// ListingDetails is what an association fills in. Empty Size and
// Description are stored as NULL.
type ListingDetails struct {
	Category, Title, Description, Species, Size, Condition string
	Quantity, PriceCents                                   int
	Status                                                 string // active or withdrawn; empty keeps it as is
}

// CreateListing adds an item to the shop of the account's association, which
// must be verified.
func (s *Store) CreateListing(ctx context.Context, userID string, d ListingDetails) (Listing, error) {
	var l Listing
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		categoryID, err := categoryID(ctx, tx, d.Category)
		if err != nil {
			return err
		}
		associationID, err := verifiedAssociation(ctx, tx, userID)
		if err != nil {
			return err
		}
		if d.Status == "" {
			d.Status = ListingActive
		}
		var id string
		err = tx.QueryRow(ctx, `
			INSERT INTO listings (association_id, created_by, category_id, title, description,
			                      species, size, condition, quantity, price_cents, status)
			VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6::pet_species, NULLIF($7, '')::item_size,
			        $8::item_condition, $9, $10, $11::shop_listing_status)
			RETURNING id::text`,
			associationID, userID, categoryID, d.Title, d.Description, d.Species, d.Size,
			d.Condition, d.Quantity, d.PriceCents, d.Status).Scan(&id)
		if err != nil {
			return err
		}
		l, err = listingByID(ctx, tx, id)
		return err
	})
	return l, err
}

// UpdateListing replaces a listing of the account's association, which must
// still be verified.
func (s *Store) UpdateListing(ctx context.Context, userID, id string, d ListingDetails) (Listing, error) {
	var l Listing
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		categoryID, err := categoryID(ctx, tx, d.Category)
		if err != nil {
			return err
		}
		associationID, err := verifiedAssociation(ctx, tx, userID)
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `
			UPDATE listings SET
			  category_id = $3, title = $4, description = NULLIF($5, ''), species = $6::pet_species,
			  size = NULLIF($7, '')::item_size, condition = $8::item_condition, quantity = $9,
			  price_cents = $10, status = coalesce(NULLIF($11, '')::shop_listing_status, status)
			WHERE id = $1 AND association_id = $2`,
			id, associationID, categoryID, d.Title, d.Description, d.Species, d.Size,
			d.Condition, d.Quantity, d.PriceCents, d.Status)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		l, err = listingByID(ctx, tx, id)
		return err
	})
	return l, err
}

// MyListings returns the shop of the account's association, newest first,
// whatever the association's status.
func (s *Store) MyListings(ctx context.Context, userID string, limit int) ([]Listing, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+listingColumns+`
		FROM listings l
		JOIN categories c ON c.id = l.category_id
		WHERE l.association_id = (SELECT association_id FROM association_members WHERE user_id = $1)
		ORDER BY l.created_at DESC, l.id
		LIMIT $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Listing])
}

// ListingsQuery finds shop items near a point. Empty filters match everything.
type ListingsQuery struct {
	NearbyQuery
	Category string // slug
	Species  string
}

// NearbyListing is an item members can see in a shop near them.
type NearbyListing struct {
	ID              string  `json:"id"`
	Category        string  `json:"category"`
	Title           string  `json:"title"`
	Description     *string `json:"description"`
	Species         string  `json:"species"`
	Size            *string `json:"size"`
	Condition       string  `json:"condition"`
	Quantity        int     `json:"quantity"`
	PriceCents      int     `json:"price_cents"`
	Currency        string  `json:"currency"`
	AssociationID   string  `json:"association_id"`
	AssociationName string  `json:"association_name"`
	DistanceM       int     `json:"distance_m"`
}

// NearbyListings returns in-stock items from verified associations near a
// point: nearest first, then newest.
func (s *Store) NearbyListings(ctx context.Context, q ListingsQuery) ([]NearbyListing, error) {
	rows, err := s.pool.Query(ctx, `
		WITH origin AS (
		  SELECT ST_SetSRID(ST_MakePoint($2::float8, $1::float8), 4326)::geography AS g
		)
		SELECT l.id::text, c.slug, l.title, l.description, l.species::text, l.size::text,
		       l.condition::text, l.quantity, l.price_cents, l.currency::text,
		       a.id::text, a.name, round(ST_Distance(a.location, o.g))::int AS distance_m
		FROM origin o
		JOIN associations a ON ST_DWithin(a.location, o.g, $3::float8)
		JOIN listings l     ON l.association_id = a.id
		JOIN categories c   ON c.id = l.category_id
		WHERE `+associationPublic+`
		  AND l.status = 'active' AND l.quantity > 0
		  AND ($5::text = '' OR c.slug = $5)
		  AND ($6::text IN ('', 'any') OR l.species = 'any' OR l.species::text = $6)
		ORDER BY distance_m, l.created_at DESC, l.id
		LIMIT $4`,
		q.Lat, q.Lng, q.RadiusM, q.Limit, q.Category, q.Species)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[NearbyListing])
}

func categoryID(ctx context.Context, tx pgx.Tx, slug string) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `SELECT id::text FROM categories WHERE slug = $1`, slug).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrCategoryNotFound
	}
	return id, err
}

// verifiedAssociation returns the id of the account's association, locked
// for the transaction, if it is verified.
func verifiedAssociation(ctx context.Context, tx pgx.Tx, userID string) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `
		SELECT a.id::text
		FROM associations a
		JOIN association_members m ON m.association_id = a.id
		WHERE m.user_id = $1 AND a.status = 'verified' AND a.deleted_at IS NULL
		FOR SHARE OF a`, userID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotVerified
	}
	return id, err
}

func listingByID(ctx context.Context, tx pgx.Tx, id string) (Listing, error) {
	rows, err := tx.Query(ctx, `
		SELECT `+listingColumns+`
		FROM listings l JOIN categories c ON c.id = l.category_id
		WHERE l.id = $1`, id)
	if err != nil {
		return Listing{}, err
	}
	return pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Listing])
}
