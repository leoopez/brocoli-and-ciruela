package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// How a member stands with another, from the member's side.
const (
	FriendAccepted = "friends"  // both agreed
	FriendIncoming = "incoming" // they asked; you can accept or decline
	FriendOutgoing = "outgoing" // you asked; they haven't answered
)

var (
	ErrMemberNotFound  = errors.New("no member has that email")
	ErrPersonNotFound  = errors.New("no discoverable member with that id")
	ErrFriendSelf      = errors.New("you can't add yourself as a friend")
	ErrAlreadyFriends  = errors.New("you are already friends")
	ErrAlreadyAsked    = errors.New("you already asked them; they haven't answered yet")
	ErrFriendNotFound  = errors.New("no friend or friend request with that member")
	ErrNotYourToAccept = errors.New("only the member who was asked can accept")
)

// Friend is another member as one member sees them. It leaves out their
// email: friends know each other by name.
type Friend struct {
	UserID      string    `json:"user_id"`
	DisplayName string    `json:"display_name"`
	Status      string    `json:"status"`
	Since       time.Time `json:"since"` // when they became friends, or when the request was sent
}

// friendSelect lists the member's friendships from their side. $1 is the member.
const friendSelect = `
	SELECT u.id::text, u.display_name,
	       CASE WHEN f.status = 'accepted' THEN 'friends'
	            WHEN f.addressee_id = $1   THEN 'incoming'
	            ELSE 'outgoing' END,
	       coalesce(f.accepted_at, f.created_at)
	FROM friendships f
	JOIN users u ON u.id = CASE WHEN f.requester_id = $1 THEN f.addressee_id ELSE f.requester_id END
	WHERE (f.requester_id = $1 OR f.addressee_id = $1) AND u.deleted_at IS NULL`

// ListFriends returns the member's friends and open requests both ways:
// incoming first, then friends, then outgoing, each by name.
func (s *Store) ListFriends(ctx context.Context, userID string) ([]Friend, error) {
	rows, err := s.pool.Query(ctx, friendSelect+`
		ORDER BY CASE WHEN f.status = 'accepted' THEN 1 WHEN f.addressee_id = $1 THEN 0 ELSE 2 END,
		         lower(u.display_name), u.id`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Friend])
}

func friendWith(ctx context.Context, q pgx.Tx, userID, otherID string) (Friend, error) {
	rows, err := q.Query(ctx, friendSelect+` AND u.id = $2`, userID, otherID)
	if err != nil {
		return Friend{}, err
	}
	f, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Friend])
	if errors.Is(err, pgx.ErrNoRows) {
		return Friend{}, ErrFriendNotFound
	}
	return f, err
}

// AddFriend asks the member with the given email to be friends. If they had
// already asked, it accepts their request instead. Only members can be
// friends: an association or staff account counts as not found.
func (s *Store) AddFriend(ctx context.Context, userID, email string) (Friend, error) {
	return s.addFriend(ctx, userID, `
		SELECT id::text FROM users
		WHERE email = $1 AND role = 'member' AND deleted_at IS NULL`, email)
}

// AddFriendByID is AddFriend for a member found in the people-nearby search.
// Only a discoverable member, or one the member already has a friendship or
// request with, can be asked this way: an id alone doesn't let a stranger
// reach someone who chose not to be found.
func (s *Store) AddFriendByID(ctx context.Context, userID, otherID string) (Friend, error) {
	f, err := s.addFriend(ctx, userID, `
		SELECT u.id::text FROM users u
		WHERE u.id = $1 AND u.role = 'member' AND u.deleted_at IS NULL
		  AND (u.discoverable OR EXISTS (
		    SELECT 1 FROM friendships f
		    WHERE (f.requester_id = u.id AND f.addressee_id = $2)
		       OR (f.requester_id = $2 AND f.addressee_id = u.id)))`, otherID, userID)
	if errors.Is(err, ErrMemberNotFound) {
		err = ErrPersonNotFound
	}
	return f, err
}

// addFriend runs lookup, which returns the other member's id or no row, and
// asks them, or accepts their request.
func (s *Store) addFriend(ctx context.Context, userID, lookup string, args ...any) (Friend, error) {
	var friend Friend
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var otherID string
		err := tx.QueryRow(ctx, lookup, args...).Scan(&otherID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrMemberNotFound
		}
		if err != nil {
			return err
		}
		if otherID == userID {
			return ErrFriendSelf
		}

		existing, err := friendWith(ctx, tx, userID, otherID)
		switch {
		case errors.Is(err, ErrFriendNotFound):
			_, err = tx.Exec(ctx, `INSERT INTO friendships (requester_id, addressee_id) VALUES ($1, $2)`, userID, otherID)
			if pgErr := (*pgconn.PgError)(nil); errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return ErrAlreadyAsked // they asked at the same moment; try again to accept
			}
		case err != nil:
			return err
		case existing.Status == FriendAccepted:
			return ErrAlreadyFriends
		case existing.Status == FriendOutgoing:
			return ErrAlreadyAsked
		default: // incoming: asking back means yes
			err = acceptFriend(ctx, tx, userID, otherID)
		}
		if err != nil {
			return err
		}
		friend, err = friendWith(ctx, tx, userID, otherID)
		return err
	})
	return friend, err
}

func acceptFriend(ctx context.Context, tx pgx.Tx, userID, requesterID string) error {
	tag, err := tx.Exec(ctx, `
		UPDATE friendships SET status = 'accepted', accepted_at = now()
		WHERE requester_id = $1 AND addressee_id = $2 AND status = 'pending'`, requesterID, userID)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrFriendNotFound
	}
	return err
}

// AcceptFriend accepts the friend request another member sent. Accepting
// twice is fine.
func (s *Store) AcceptFriend(ctx context.Context, userID, otherID string) (Friend, error) {
	var friend Friend
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		existing, err := friendWith(ctx, tx, userID, otherID)
		if err != nil {
			return err
		}
		switch existing.Status {
		case FriendAccepted:
			friend = existing
			return nil
		case FriendOutgoing:
			return ErrNotYourToAccept
		}
		if err := acceptFriend(ctx, tx, userID, otherID); err != nil {
			return err
		}
		friend, err = friendWith(ctx, tx, userID, otherID)
		return err
	})
	return friend, err
}

// RemoveFriend ends a friendship, declines a request they sent, or withdraws
// one you sent: whichever there is between the two members.
func (s *Store) RemoveFriend(ctx context.Context, userID, otherID string) error {
	tag, err := s.pool.Exec(ctx, `
		DELETE FROM friendships
		WHERE (requester_id = $1 AND addressee_id = $2) OR (requester_id = $2 AND addressee_id = $1)`,
		userID, otherID)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrFriendNotFound
	}
	return err
}
