package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Gold membership statuses.
const (
	GoldPending  = "pending"
	GoldActive   = "active"
	GoldDeclined = "declined"
)

var (
	ErrAssociationNotFound = errors.New("association not found")
	ErrAlreadyGold         = errors.New("you are already a gold member of this association")
	ErrAlreadyApplied      = errors.New("your application is waiting for the association")
	ErrGoldNotFound        = errors.New("gold membership not found")
	ErrGoldTransition      = errors.New("a gold membership can't move to that status from its current one")
)

// GoldMembership is a member's gold membership, as the member sees it.
type GoldMembership struct {
	ID              string     `json:"id"`
	AssociationID   string     `json:"association_id"`
	AssociationName string     `json:"association_name"`
	Status          string     `json:"status"`
	Message         *string    `json:"message"`
	AppliedAt       time.Time  `json:"applied_at"`
	DecidedAt       *time.Time `json:"decided_at"`
}

const goldMembershipSelect = `
	SELECT g.id::text, a.id::text, a.name, g.status::text, g.message, g.applied_at, g.decided_at
	FROM gold_memberships g
	JOIN associations a ON a.id = g.association_id `

// MyGoldMemberships returns the member's gold memberships and applications,
// newest first, leaving out associations that are no longer public.
func (s *Store) MyGoldMemberships(ctx context.Context, userID string) ([]GoldMembership, error) {
	rows, err := s.pool.Query(ctx, goldMembershipSelect+`
		WHERE g.user_id = $1 AND `+associationPublic+`
		ORDER BY g.applied_at DESC, g.id`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[GoldMembership])
}

// ApplyForGold asks a verified association to make the member a gold
// member. A member the association declined can apply again.
func (s *Store) ApplyForGold(ctx context.Context, userID, associationID, message string) (GoldMembership, error) {
	var g GoldMembership
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var public bool
		err := tx.QueryRow(ctx, `SELECT `+associationPublic+` FROM associations a WHERE a.id = $1 FOR SHARE`,
			associationID).Scan(&public)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && !public) {
			return ErrAssociationNotFound
		}
		if err != nil {
			return err
		}

		var status string
		err = tx.QueryRow(ctx, `
			SELECT status::text FROM gold_memberships WHERE user_id = $1 AND association_id = $2 FOR UPDATE`,
			userID, associationID).Scan(&status)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
		case err != nil:
			return err
		case status == GoldActive:
			return ErrAlreadyGold
		case status == GoldPending:
			return ErrAlreadyApplied
		}

		var id string
		err = tx.QueryRow(ctx, `
			INSERT INTO gold_memberships (user_id, association_id, message)
			VALUES ($1, $2, NULLIF($3, ''))
			ON CONFLICT (user_id, association_id) DO UPDATE SET
			  status = 'pending', message = EXCLUDED.message, applied_at = now(),
			  decided_at = NULL, decided_by = NULL
			RETURNING id::text`, userID, associationID, message).Scan(&id)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, goldMembershipSelect+`WHERE g.id = $1`, id)
		if err != nil {
			return err
		}
		g, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[GoldMembership])
		return err
	})
	return g, err
}

// LeaveGold withdraws the member's application to an association, or ends
// their gold membership. A declined application is kept, so the
// association's decision isn't lost.
func (s *Store) LeaveGold(ctx context.Context, userID, associationID string) error {
	tag, err := s.pool.Exec(ctx, `
		DELETE FROM gold_memberships
		WHERE user_id = $1 AND association_id = $2 AND status IN ('pending', 'active')`,
		userID, associationID)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrGoldNotFound
	}
	return err
}

// GoldMember is a member who applied to the association, as the association
// sees them: by name, without contact details, with how many donations they
// have handed over to it.
type GoldMember struct {
	ID          string     `json:"id"`
	UserID      string     `json:"user_id"`
	DisplayName string     `json:"display_name"`
	Status      string     `json:"status"`
	Message     *string    `json:"message"`
	Donations   int        `json:"donations"`
	MemberSince time.Time  `json:"member_since"`
	AppliedAt   time.Time  `json:"applied_at"`
	DecidedAt   *time.Time `json:"decided_at"`
}

const goldMemberSelect = `
	SELECT g.id::text, u.id::text, u.display_name, g.status::text, g.message,
	       (SELECT count(*)::int FROM matches mt JOIN items i ON i.id = mt.item_id
	         WHERE mt.association_id = g.association_id AND i.owner_id = u.id AND mt.status = 'completed'),
	       u.created_at, g.applied_at, g.decided_at
	FROM gold_memberships g
	JOIN users u ON u.id = g.user_id AND u.deleted_at IS NULL `

// GoldMembers lists the account's association's gold members and applicants,
// with status "" meaning all. Pending applications come first, oldest first,
// then the rest, newest first.
func (s *Store) GoldMembers(ctx context.Context, userID, status string, limit int) ([]GoldMember, error) {
	rows, err := s.pool.Query(ctx, goldMemberSelect+`
		WHERE g.association_id = (SELECT association_id FROM association_members WHERE user_id = $1)
		  AND ($2 = '' OR g.status = NULLIF($2, '')::gold_membership_status)
		ORDER BY g.status = 'pending' DESC,
		         CASE WHEN g.status = 'pending' THEN g.applied_at END,
		         g.applied_at DESC, g.id
		LIMIT $3`, userID, status, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[GoldMember])
}

// DecideGold approves (active) or declines a gold membership of the account's
// association, which must be verified. Declining an active one removes the
// member's gold status.
func (s *Store) DecideGold(ctx context.Context, userID, id, status string) (GoldMember, error) {
	var m GoldMember
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		associationID, err := verifiedAssociation(ctx, tx, userID)
		if err != nil {
			return err
		}
		var current string
		err = tx.QueryRow(ctx, `
			SELECT status::text FROM gold_memberships WHERE id = $1 AND association_id = $2 FOR UPDATE`,
			id, associationID).Scan(&current)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrGoldNotFound
		}
		if err != nil {
			return err
		}
		allowed := map[string][]string{GoldPending: {GoldActive, GoldDeclined}, GoldActive: {GoldDeclined}}
		ok := false
		for _, s := range allowed[current] {
			ok = ok || s == status
		}
		if !ok {
			return ErrGoldTransition
		}
		if _, err := tx.Exec(ctx, `
			UPDATE gold_memberships SET status = $2::gold_membership_status, decided_at = now(), decided_by = $3
			WHERE id = $1`, id, status, userID); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, goldMemberSelect+`WHERE g.id = $1`, id)
		if err != nil {
			return err
		}
		m, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[GoldMember])
		return err
	})
	return m, err
}
