package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"net/url"
	"regexp"
	"strings"

	"github.com/leoopez/brocoli-and-ciruela/internal/store"
)

// Account roles. Everyone who signs up normally is a member; associations
// sign up separately; staff accounts are made by hand (make staff).
const (
	roleMember      = "member"
	roleAssociation = "association"
	roleStaff       = "staff"
)

// requireRole is requireAuth that also lets through only the given roles.
func (s *server) requireRole(next http.HandlerFunc, roles ...string) http.HandlerFunc {
	return s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		role := sessionFrom(r.Context()).user.Role
		for _, allowed := range roles {
			if role == allowed {
				next(w, r)
				return
			}
		}
		writeError(w, http.StatusForbidden, "forbidden",
			fmt.Sprintf("only %s accounts can do this", strings.Join(roles, " or ")))
	})
}

// nearbyAssociations handles GET /v1/associations/nearby?lat=&lng=[&radius_m=][&limit=].
// Only verified associations are listed.
func (s *server) nearbyAssociations(w http.ResponseWriter, r *http.Request) {
	q, err := parseNearbyQuery(r.URL.Query())
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_query", err.Error())
		return
	}
	associations, err := s.store.NearbyAssociations(r.Context(), q)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list(associations))
}

// signupAssociation creates the login for an association. The association
// itself is registered next, with POST /v1/associations, once the account can
// search for its address.
func (s *server) signupAssociation(w http.ResponseWriter, r *http.Request) {
	s.signupAs(w, r, roleAssociation)
}

type associationRequest struct {
	Name         string   `json:"name"`
	LegalName    string   `json:"legal_name"`
	TaxID        string   `json:"tax_id"`
	Description  string   `json:"description"`
	Website      string   `json:"website"`
	ContactEmail string   `json:"contact_email"`
	ContactPhone string   `json:"contact_phone"`
	AddressLine  string   `json:"address_line"`
	City         string   `json:"city"`
	Region       string   `json:"region"`
	PostalCode   string   `json:"postal_code"`
	Country      string   `json:"country"`
	Lat          *float64 `json:"lat"`
	Lng          *float64 `json:"lng"`
}

var countryPattern = regexp.MustCompile(`^[A-Z]{2}$`)

// details validates the request and returns what to store. Country defaults
// to MX.
func (req *associationRequest) details() (store.AssociationDetails, error) {
	req.Country = strings.ToUpper(strings.TrimSpace(req.Country))
	if req.Country == "" {
		req.Country = "MX"
	}
	req.TaxID = strings.ToUpper(strings.TrimSpace(req.TaxID))
	err := errors.Join(
		cleanText("name", &req.Name, 1, maxTitleLen),
		cleanText("legal_name", &req.LegalName, 0, 200),
		cleanText("tax_id", &req.TaxID, 0, 20),
		cleanText("description", &req.Description, 0, maxDescriptionLen),
		cleanText("website", &req.Website, 0, 200),
		checkWebsite(req.Website),
		cleanText("contact_email", &req.ContactEmail, 0, maxEmailLen),
		checkOptionalEmail("contact_email", req.ContactEmail),
		cleanText("contact_phone", &req.ContactPhone, 0, 30),
		cleanText("address_line", &req.AddressLine, 0, 200),
		cleanText("city", &req.City, 0, maxLabelLen),
		cleanText("region", &req.Region, 0, maxLabelLen),
		cleanText("postal_code", &req.PostalCode, 0, 20),
		checkCountry(req.Country),
		checkCoordinate("lat", req.Lat, 90),
		checkCoordinate("lng", req.Lng, 180),
	)
	if err != nil {
		return store.AssociationDetails{}, err
	}
	return store.AssociationDetails{
		Name: req.Name, LegalName: req.LegalName, TaxID: req.TaxID, Description: req.Description,
		Website: req.Website, ContactEmail: req.ContactEmail, ContactPhone: req.ContactPhone,
		AddressLine: req.AddressLine, City: req.City, Region: req.Region, PostalCode: req.PostalCode,
		Country: req.Country, Lat: *req.Lat, Lng: *req.Lng,
	}, nil
}

func checkWebsite(v string) error {
	if v == "" {
		return nil
	}
	u, err := url.Parse(v)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("website must be an http or https address")
	}
	return nil
}

func checkOptionalEmail(name, v string) error {
	if v == "" {
		return nil
	}
	if addr, err := mail.ParseAddress(v); err != nil || addr.Address != v {
		return fmt.Errorf("%s must be a valid address", name)
	}
	return nil
}

func checkCountry(v string) error {
	if !countryPattern.MatchString(v) {
		return errors.New("country must be a two-letter code such as MX")
	}
	return nil
}

// createAssociation handles POST /v1/associations: the association account
// registers its association, which waits for staff review.
func (s *server) createAssociation(w http.ResponseWriter, r *http.Request) {
	var req associationRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	d, err := req.details()
	if err != nil {
		writeInvalidBody(w, err)
		return
	}
	a, err := s.store.CreateAssociation(r.Context(), sessionFrom(r.Context()).user.ID, d)
	switch {
	case errors.Is(err, store.ErrHasAssociation):
		writeError(w, http.StatusConflict, "association_exists", "this account already registered an association; edit it with PUT /v1/associations/mine")
	case err != nil:
		s.internalError(w, r, err)
	default:
		writeJSON(w, http.StatusCreated, a)
	}
}

func (s *server) myAssociation(w http.ResponseWriter, r *http.Request) {
	a, err := s.store.MyAssociation(r.Context(), sessionFrom(r.Context()).user.ID)
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "no_association", "this account has not registered its association yet")
	case err != nil:
		s.internalError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, a)
	}
}

func (s *server) updateMyAssociation(w http.ResponseWriter, r *http.Request) {
	var req associationRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	d, err := req.details()
	if err != nil {
		writeInvalidBody(w, err)
		return
	}
	a, err := s.store.UpdateMyAssociation(r.Context(), sessionFrom(r.Context()).user.ID, d)
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "no_association", "this account has not registered its association yet")
	case errors.Is(err, store.ErrSuspended):
		writeError(w, http.StatusConflict, "suspended", "a suspended association can't be edited; contact the platform staff")
	case err != nil:
		s.internalError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, a)
	}
}

var associationStatuses = []string{
	store.AssociationPending, store.AssociationVerified, store.AssociationRejected, store.AssociationSuspended,
}

// listAssociationsForStaff handles GET /v1/staff/associations[?status=][&limit=].
func (s *server) listAssociationsForStaff(w http.ResponseWriter, r *http.Request) {
	v := r.URL.Query()
	status := v.Get("status")
	limit, err := intParam(v, "limit", 1, maxLimit, defaultLimit)
	err = errors.Join(err, checkOneOf("status", status, associationStatuses, false))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_query", oneLine(err))
		return
	}
	associations, err := s.store.ListAssociations(r.Context(), status, limit)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list(associations))
}

type reviewRequest struct {
	Status string `json:"status"`
	Note   string `json:"note"`
}

// reviewAssociation handles POST /v1/staff/associations/{id}/review: verify,
// reject or suspend. Rejecting and suspending need a note for the
// association.
func (s *server) reviewAssociation(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req reviewRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	minNote := 0
	if req.Status != store.AssociationVerified {
		minNote = 1
	}
	err := errors.Join(
		checkID("id", id, true),
		checkOneOf("status", req.Status,
			[]string{store.AssociationVerified, store.AssociationRejected, store.AssociationSuspended}, true),
		cleanText("note", &req.Note, minNote, 500),
	)
	if err != nil {
		writeInvalidBody(w, err)
		return
	}
	a, err := s.store.ReviewAssociation(r.Context(), sessionFrom(r.Context()).user.ID, id, req.Status, req.Note)
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "association_not_found", "no association has this id")
	case errors.Is(err, store.ErrInvalidTransition):
		writeError(w, http.StatusConflict, "invalid_transition", err.Error())
	case err != nil:
		s.internalError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, a)
	}
}
