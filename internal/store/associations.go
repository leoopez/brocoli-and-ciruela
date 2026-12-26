package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Association statuses. Only verified associations are public: they show up
// in searches and can receive offers.
const (
	AssociationPending   = "pending"
	AssociationVerified  = "verified"
	AssociationRejected  = "rejected"
	AssociationSuspended = "suspended"
)

var (
	ErrHasAssociation    = errors.New("this account already has an association")
	ErrSuspended         = errors.New("the association is suspended")
	ErrInvalidTransition = errors.New("the association can't move to that status from its current one")
)

type NearbyQuery struct {
	Lat, Lng float64
	RadiusM  float64
	Limit    int
}

// NearbyAssociation is a verified association with its distance from the
// search point. Association locations are public, so the exact point is
// returned.
type NearbyAssociation struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	City      *string `json:"city"`
	Country   string  `json:"country"`
	Lat       float64 `json:"lat"`
	Lng       float64 `json:"lng"`
	DistanceM int     `json:"distance_m"`
	OpenNeeds int     `json:"open_needs"`
}

func (s *Store) NearbyAssociations(ctx context.Context, q NearbyQuery) ([]NearbyAssociation, error) {
	rows, err := s.pool.Query(ctx, `
		WITH origin AS (
		  SELECT ST_SetSRID(ST_MakePoint($2::float8, $1::float8), 4326)::geography AS g
		)
		SELECT a.id::text, a.name, a.city, a.country,
		       ST_Y(a.location::geometry), ST_X(a.location::geometry),
		       round(ST_Distance(a.location, o.g))::int AS distance_m,
		       (SELECT count(*)::int FROM needs n
		         WHERE n.association_id = a.id AND n.status IN ('open', 'partially_fulfilled'))
		FROM associations a, origin o
		WHERE `+associationPublic+`
		  AND ST_DWithin(a.location, o.g, $3::float8)
		ORDER BY distance_m, a.id
		LIMIT $4`,
		q.Lat, q.Lng, q.RadiusM, q.Limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[NearbyAssociation])
}

// associationPublic is true for associations members can see and give to.
const associationPublic = `(a.status = 'verified' AND a.deleted_at IS NULL)`

// Association is an association's full profile, as the association's own
// account and platform staff see it.
type Association struct {
	ID           string     `json:"id"`
	Name         string     `json:"name"`
	LegalName    *string    `json:"legal_name"`
	TaxID        *string    `json:"tax_id"`
	Description  *string    `json:"description"`
	Website      *string    `json:"website"`
	ContactEmail *string    `json:"contact_email"`
	ContactPhone *string    `json:"contact_phone"`
	AddressLine  *string    `json:"address_line"`
	City         *string    `json:"city"`
	Region       *string    `json:"region"`
	PostalCode   *string    `json:"postal_code"`
	Country      string     `json:"country"`
	Lat          float64    `json:"lat"`
	Lng          float64    `json:"lng"`
	Status       string     `json:"status"`
	ReviewNote   *string    `json:"review_note"`
	ReviewedAt   *time.Time `json:"reviewed_at"`
	CreatedAt    time.Time  `json:"created_at"`
	// Who signed the association up; for staff to contact.
	AccountEmail string `json:"account_email"`
	AccountName  string `json:"account_name"`
}

const associationSelect = `
	SELECT a.id::text, a.name, a.legal_name, a.tax_id, a.description, a.website,
	       a.contact_email::text, a.contact_phone, a.address_line, a.city, a.region,
	       a.postal_code, a.country::text,
	       ST_Y(a.location::geometry), ST_X(a.location::geometry),
	       a.status::text, a.review_note, a.reviewed_at, a.created_at,
	       coalesce(u.email::text, ''), coalesce(u.display_name, '')
	FROM associations a
	LEFT JOIN association_members m ON m.association_id = a.id AND m.member_role = 'admin'
	LEFT JOIN users u               ON u.id = m.user_id `

// AssociationDetails is what an association fills in when it signs up or
// edits its profile. Empty strings are stored as NULL.
type AssociationDetails struct {
	Name, LegalName, TaxID, Description, Website   string
	ContactEmail, ContactPhone                     string
	AddressLine, City, Region, PostalCode, Country string
	Lat, Lng                                       float64
}

func (d AssociationDetails) args() []any {
	return []any{d.Name, d.LegalName, d.TaxID, d.Description, d.Website, d.ContactEmail,
		d.ContactPhone, d.AddressLine, d.City, d.Region, d.PostalCode, d.Country, d.Lat, d.Lng}
}

// CreateAssociation registers the account's association, pending review, and
// makes the account its admin. An account can have only one.
func (s *Store) CreateAssociation(ctx context.Context, userID string, d AssociationDetails) (Association, error) {
	var a Association
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var id string
		err := tx.QueryRow(ctx, `
			INSERT INTO associations (name, legal_name, tax_id, description, website, contact_email,
			                          contact_phone, address_line, city, region, postal_code, country, location)
			VALUES ($1, NULLIF($2, ''), NULLIF($3, ''), NULLIF($4, ''), NULLIF($5, ''), NULLIF($6, ''),
			        NULLIF($7, ''), NULLIF($8, ''), NULLIF($9, ''), NULLIF($10, ''), NULLIF($11, ''), $12,
			        ST_SetSRID(ST_MakePoint($14::float8, $13::float8), 4326)::geography)
			RETURNING id::text`, d.args()...).Scan(&id)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO association_members (association_id, user_id, member_role)
			VALUES ($1, $2, 'admin')`, id, userID)
		if pgErr := (*pgconn.PgError)(nil); errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return ErrHasAssociation
		}
		if err != nil {
			return err
		}
		a, err = associationByID(ctx, tx, id)
		return err
	})
	return a, err
}

// MyAssociation returns the association the account manages.
func (s *Store) MyAssociation(ctx context.Context, userID string) (Association, error) {
	rows, err := s.pool.Query(ctx, associationSelect+`
		WHERE a.deleted_at IS NULL
		  AND a.id = (SELECT association_id FROM association_members WHERE user_id = $1)`, userID)
	if err != nil {
		return Association{}, err
	}
	return oneAssociation(rows)
}

// UpdateMyAssociation replaces the association's details. A rejected
// association goes back to pending, so staff review it again; a suspended
// one can't be edited.
func (s *Store) UpdateMyAssociation(ctx context.Context, userID string, d AssociationDetails) (Association, error) {
	var a Association
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var id, status string
		err := tx.QueryRow(ctx, `
			SELECT a.id::text, a.status::text
			FROM associations a
			JOIN association_members m ON m.association_id = a.id
			WHERE m.user_id = $1 AND a.deleted_at IS NULL
			FOR UPDATE OF a`, userID).Scan(&id, &status)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if status == AssociationSuspended {
			return ErrSuspended
		}
		_, err = tx.Exec(ctx, `
			UPDATE associations SET
			  name = $1, legal_name = NULLIF($2, ''), tax_id = NULLIF($3, ''),
			  description = NULLIF($4, ''), website = NULLIF($5, ''), contact_email = NULLIF($6, ''),
			  contact_phone = NULLIF($7, ''), address_line = NULLIF($8, ''), city = NULLIF($9, ''),
			  region = NULLIF($10, ''), postal_code = NULLIF($11, ''), country = $12,
			  location = ST_SetSRID(ST_MakePoint($14::float8, $13::float8), 4326)::geography,
			  status = CASE WHEN status = 'rejected' THEN 'pending' ELSE status END
			WHERE id = $15`, append(d.args(), id)...)
		if err != nil {
			return err
		}
		a, err = associationByID(ctx, tx, id)
		return err
	})
	return a, err
}

// ListAssociations returns associations with the given status for staff,
// oldest first so the longest-waiting are reviewed first. An empty status
// lists all.
func (s *Store) ListAssociations(ctx context.Context, status string, limit int) ([]Association, error) {
	rows, err := s.pool.Query(ctx, associationSelect+`
		WHERE a.deleted_at IS NULL AND ($1 = '' OR a.status::text = $1)
		ORDER BY a.created_at, a.id
		LIMIT $2`, status, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Association])
}

// Review decisions and the statuses each can be made from.
var reviewFrom = map[string][]string{
	AssociationVerified:  {AssociationPending, AssociationRejected, AssociationSuspended},
	AssociationRejected:  {AssociationPending},
	AssociationSuspended: {AssociationVerified},
}

// ReviewAssociation moves an association to verified, rejected or suspended
// on behalf of a staff member. The note is shown to the association.
func (s *Store) ReviewAssociation(ctx context.Context, staffID, id, status, note string) (Association, error) {
	from, ok := reviewFrom[status]
	if !ok {
		return Association{}, ErrInvalidTransition
	}
	var a Association
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var current string
		err := tx.QueryRow(ctx, `
			SELECT status::text FROM associations
			WHERE id = $1 AND deleted_at IS NULL
			FOR UPDATE`, id).Scan(&current)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		allowed := false
		for _, f := range from {
			allowed = allowed || f == current
		}
		if !allowed {
			return ErrInvalidTransition
		}
		_, err = tx.Exec(ctx, `
			UPDATE associations
			SET status = $2::association_status, review_note = NULLIF($3, ''),
			    reviewed_by = $4, reviewed_at = now()
			WHERE id = $1`, id, status, note, staffID)
		if err != nil {
			return err
		}
		a, err = associationByID(ctx, tx, id)
		return err
	})
	return a, err
}

func associationByID(ctx context.Context, tx pgx.Tx, id string) (Association, error) {
	rows, err := tx.Query(ctx, associationSelect+`WHERE a.id = $1`, id)
	if err != nil {
		return Association{}, err
	}
	return oneAssociation(rows)
}

func oneAssociation(rows pgx.Rows) (Association, error) {
	a, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Association])
	if errors.Is(err, pgx.ErrNoRows) {
		return Association{}, ErrNotFound
	}
	return a, err
}
