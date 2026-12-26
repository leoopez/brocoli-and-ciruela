package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Reasons an offer can be refused.
var (
	ErrItemNotFound    = errors.New("item not found")
	ErrNeedNotFound    = errors.New("need not found")
	ErrItemUnavailable = errors.New("item is not available")
	ErrNeedClosed      = errors.New("need no longer accepts offers")
	ErrNotCompatible   = errors.New("item does not fit the need")
	ErrQuantity        = errors.New("quantity is more than the item has or the need still wants")
	ErrAlreadyOffered  = errors.New("item already has an active offer")
)

// Match is an offer of one item to one association, as the member who
// offered it sees it.
type Match struct {
	ID              string    `json:"id"`
	Status          string    `json:"status"`
	Quantity        int       `json:"quantity"`
	ItemID          string    `json:"item_id"`
	ItemTitle       string    `json:"item_title"`
	NeedID          *string   `json:"need_id"`
	NeedTitle       *string   `json:"need_title"`
	AssociationID   string    `json:"association_id"`
	AssociationName string    `json:"association_name"`
	CreatedAt       time.Time `json:"created_at"`
}

const matchSelect = `
	SELECT m.id::text, m.status::text, m.quantity, i.id::text, i.title,
	       n.id::text, n.title, a.id::text, a.name, m.created_at
	FROM matches m
	JOIN items i        ON i.id = m.item_id
	JOIN associations a ON a.id = m.association_id
	LEFT JOIN needs n   ON n.id = m.need_id `

// ProposeMatch offers the member's item to the association behind a need. With
// quantity 0 it offers as many as the item has and the need still wants.
func (s *Store) ProposeMatch(ctx context.Context, ownerID, itemID, needID string, quantity int) (Match, error) {
	var match Match
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var have int
		var available bool
		err := tx.QueryRow(ctx, `
			SELECT quantity, status = 'available' AND (available_until IS NULL OR available_until > now())
			FROM items WHERE id = $1 AND owner_id = $2
			FOR UPDATE`, itemID, ownerID).Scan(&have, &available)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrItemNotFound
		}
		if err != nil {
			return err
		}
		if !available {
			return ErrItemUnavailable
		}

		var associationID string
		var open, fits bool
		var wanted int
		err = tx.QueryRow(ctx, `
			SELECT n.association_id::text, `+needOpen+`, n.quantity_requested - n.quantity_fulfilled,
			       i.category_id = n.category_id
			         AND (n.species = 'any' OR i.species IN (n.species, 'any'))
			         AND (n.size IS NULL OR i.size IS NOT DISTINCT FROM n.size)
			FROM needs n
			JOIN associations a ON a.id = n.association_id
			JOIN items i        ON i.id = $2
			WHERE n.id = $1
			FOR SHARE OF n`, needID, itemID).Scan(&associationID, &open, &wanted, &fits)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNeedNotFound
		}
		if err != nil {
			return err
		}
		if quantity == 0 {
			quantity = min(have, wanted)
		}
		switch {
		case !open:
			return ErrNeedClosed
		case !fits:
			return ErrNotCompatible
		case quantity > have || quantity > wanted:
			return ErrQuantity
		}

		var id string
		err = tx.QueryRow(ctx, `
			INSERT INTO matches (item_id, association_id, need_id, initiated_by, quantity)
			VALUES ($1, $2, $3, $4, $5)
			RETURNING id::text`, itemID, associationID, needID, ownerID, quantity).Scan(&id)
		if pgErr := (*pgconn.PgError)(nil); errors.As(err, &pgErr) && pgErr.ConstraintName == "matches_one_active_per_item" {
			return ErrAlreadyOffered
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO match_events (match_id, to_status, actor_id) VALUES ($1, 'proposed', $2)`, id, ownerID); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, matchSelect+`WHERE m.id = $1`, id)
		if err != nil {
			return err
		}
		match, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Match])
		return err
	})
	return match, err
}

// ListMatches returns offers of the member's items, newest first.
func (s *Store) ListMatches(ctx context.Context, ownerID string, limit int) ([]Match, error) {
	rows, err := s.pool.Query(ctx, matchSelect+`
		WHERE i.owner_id = $1
		ORDER BY m.created_at DESC, m.id
		LIMIT $2`, ownerID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Match])
}
