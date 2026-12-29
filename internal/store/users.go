package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	ErrNotFound   = errors.New("not found")
	ErrEmailTaken = errors.New("email already registered")
)

type User struct {
	ID            string    `json:"id"`
	Email         string    `json:"email"`
	DisplayName   string    `json:"display_name"`
	Role          string    `json:"role"`
	EmailVerified bool      `json:"email_verified"`
	Discoverable  bool      `json:"discoverable"` // shows up in other members' people-nearby search
	CreatedAt     time.Time `json:"created_at"`
}

const userColumns = `u.id::text, u.email::text, u.display_name, u.role::text,
	u.email_verified_at IS NOT NULL, u.discoverable, u.created_at`

func userFields(u *User) []any {
	return []any{&u.ID, &u.Email, &u.DisplayName, &u.Role, &u.EmailVerified, &u.Discoverable, &u.CreatedAt}
}

type NewUser struct {
	Email        string
	PasswordHash string
	DisplayName  string
	Role         string // member or association; staff accounts are made by hand
}

func (s *Store) CreateUser(ctx context.Context, nu NewUser) (User, error) {
	var u User
	err := s.pool.QueryRow(ctx, `
		INSERT INTO users AS u (email, password_hash, display_name, role)
		VALUES ($1, $2, $3, $4::user_role)
		RETURNING `+userColumns,
		nu.Email, nu.PasswordHash, nu.DisplayName, nu.Role,
	).Scan(userFields(&u)...)
	if pgErr := (*pgconn.PgError)(nil); errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return User{}, ErrEmailTaken
	}
	return u, err
}

// UserCredentials finds an active user by email (case-insensitive) and returns
// their password hash, which is empty for accounts without a password.
func (s *Store) UserCredentials(ctx context.Context, email string) (User, string, error) {
	var u User
	var hash *string
	err := s.pool.QueryRow(ctx, `
		SELECT `+userColumns+`, u.password_hash
		FROM users u
		WHERE u.email = $1 AND u.deleted_at IS NULL`,
		email,
	).Scan(append(userFields(&u), &hash)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, "", ErrNotFound
	}
	if err != nil {
		return User{}, "", err
	}
	if hash == nil {
		return u, "", nil
	}
	return u, *hash, nil
}
