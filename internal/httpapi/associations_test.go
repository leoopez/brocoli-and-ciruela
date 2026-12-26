package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/leoopez/brocoli-and-ciruela/internal/store"
)

// roleStore accepts any token as an account with the given role. Other calls
// panic unless overridden.
type roleStore struct {
	Store
	role string
}

func (s roleStore) UserBySession(context.Context, []byte) (store.User, error) {
	return store.User{ID: someID, Role: s.role}, nil
}

// Each route lets through only its roles; the rest get 403 before any other
// store call.
func TestRoutesCheckRole(t *testing.T) {
	routes := map[string][]string{
		"POST /v1/items":                                         {roleMember},
		"GET /v1/items":                                          {roleMember},
		"POST /v1/locations":                                     {roleMember},
		"POST /v1/matches":                                       {roleMember},
		"GET /v1/geocode":                                        {roleMember, roleAssociation},
		"POST /v1/associations":                                  {roleAssociation},
		"GET /v1/associations/mine":                              {roleAssociation},
		"PUT /v1/associations/mine":                              {roleAssociation},
		"POST /v1/listings":                                      {roleAssociation},
		"GET /v1/listings/mine":                                  {roleAssociation},
		"PUT /v1/listings/" + someID:                             {roleAssociation},
		"GET /v1/staff/associations":                             {roleStaff},
		"GET /v1/friends":                                        {roleMember},
		"POST /v1/friends":                                       {roleMember},
		"POST /v1/friends/" + someID + "/accept":                 {roleMember},
		"DELETE /v1/friends/" + someID:                           {roleMember},
		"GET /v1/gold-memberships":                               {roleMember},
		"POST /v1/associations/" + someID + "/gold-membership":   {roleMember},
		"DELETE /v1/associations/" + someID + "/gold-membership": {roleMember},
		"GET /v1/associations/mine/gold-members":                 {roleAssociation},
		"POST /v1/associations/mine/gold-members/" + someID + "/decision": {roleAssociation},
		"POST /v1/staff/associations/" + someID + "/review":               {roleStaff},
	}
	for route, allowed := range routes {
		method, target, _ := strings.Cut(route, " ")
		for _, role := range []string{roleMember, roleAssociation, roleStaff} {
			ok := false
			for _, a := range allowed {
				ok = ok || a == role
			}
			if ok {
				continue
			}
			rec := send(t, newTestServer(roleStore{role: role}), method, target, "tok", "{}")
			if rec.Code != http.StatusForbidden || errorCode(t, rec) != "forbidden" {
				t.Errorf("%s as %s: got %d %s, want 403", route, role, rec.Code, rec.Body)
			}
		}
	}
}

func TestAssociationValidation(t *testing.T) {
	const at = `"lat":19.4,"lng":-99.1`
	cases := []struct{ name, role, method, target, body, mentions string }{
		{"no name", roleAssociation, "POST", "/v1/associations", `{` + at + `}`, "name"},
		{"no position", roleAssociation, "POST", "/v1/associations", `{"name":"A"}`, "lat"},
		{"bad website", roleAssociation, "POST", "/v1/associations", `{"name":"A","website":"javascript:alert(1)",` + at + `}`, "website"},
		{"bad contact email", roleAssociation, "POST", "/v1/associations", `{"name":"A","contact_email":"nope",` + at + `}`, "contact_email"},
		{"bad country", roleAssociation, "PUT", "/v1/associations/mine", `{"name":"A","country":"Mexico",` + at + `}`, "country"},
		{"bad status filter", roleStaff, "GET", "/v1/staff/associations?status=gone", "", "status"},
		{"bad review status", roleStaff, "POST", "/v1/staff/associations/" + someID + "/review", `{"status":"pending"}`, "status"},
		{"reject without note", roleStaff, "POST", "/v1/staff/associations/" + someID + "/review", `{"status":"rejected"}`, "note"},
		{"review bad id", roleStaff, "POST", "/v1/staff/associations/x/review", `{"status":"verified"}`, "id must be a UUID"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := send(t, newTestServer(roleStore{role: c.role}), c.method, c.target, "tok", c.body)
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), c.mentions) {
				t.Fatalf("got %d %s, want 400 mentioning %q", rec.Code, rec.Body, c.mentions)
			}
		})
	}
}

// TestAssociationLifecycle signs an association up, has staff reject and then
// verify it, and checks that members see it only once it is verified.
func TestAssociationLifecycle(t *testing.T) {
	e := newEnv(t)
	email := fmt.Sprintf("assoc-%d@example.com", time.Now().UnixNano())
	e.t.Cleanup(func() {
		e.exec(`DELETE FROM associations WHERE id IN (
			SELECT m.association_id FROM association_members m JOIN users u ON u.id = m.user_id WHERE u.email = $1)`, email)
		e.exec(`DELETE FROM users WHERE email = $1`, email)
	})

	// The association's account, from its own sign-up.
	rec := send(t, e.h, "POST", "/v1/auth/signup/association", "",
		`{"email":"`+email+`","password":"correct horse","display_name":"Lucía"}`)
	signup := decode[authResponse](t, rec, http.StatusCreated)
	if signup.User.Role != roleAssociation {
		t.Fatalf("role = %q, want association", signup.User.Role)
	}
	assoc := signup.Token

	// It can't donate, and has no association yet.
	wantError(t, send(t, e.h, "GET", "/v1/items", assoc, ""), http.StatusForbidden, "forbidden")
	wantError(t, send(t, e.h, "GET", "/v1/associations/mine", assoc, ""), http.StatusNotFound, "no_association")

	// Registering it: pending, at 61N 11E, away from other test data.
	details := `{"name":" Patitas Unidas ","legal_name":"Patitas Unidas A.C.","tax_id":"pua123456ab1",
		"website":"https://patitas.example","contact_email":"hola@patitas.example","country":"no","lat":61,"lng":11}`
	rec = send(t, e.h, "POST", "/v1/associations", assoc, details)
	created := decode[store.Association](t, rec, http.StatusCreated)
	if created.Status != store.AssociationPending || created.Name != "Patitas Unidas" || *created.TaxID != "PUA123456AB1" ||
		created.Country != "NO" || created.AccountEmail != email || created.Lat != 61 || created.Lng != 11 {
		t.Fatalf("created: %+v", created)
	}
	wantError(t, send(t, e.h, "POST", "/v1/associations", assoc, details), http.StatusConflict, "association_exists")

	// Members can't see it or its needs yet.
	need := e.need(created.ID, "beds", "dog", "", 2)
	member := e.signup("assoc-member")
	visible := func() (associations, needs int) {
		rec := send(t, e.h, "GET", "/v1/associations/nearby?lat=61&lng=11&radius_m=1000", "", "")
		associations = len(decode[listResponse[store.NearbyAssociation]](t, rec, http.StatusOK).Data)
		rec = send(t, e.h, "GET", "/v1/needs/nearby?lat=61&lng=11&radius_m=1000", member, "")
		needs = len(decode[listResponse[store.NearbyNeed]](t, rec, http.StatusOK).Data)
		return
	}
	if a, n := visible(); a != 0 || n != 0 {
		t.Fatalf("pending association visible: %d associations, %d needs", a, n)
	}

	// Staff are made by hand.
	staffToken := e.signup("assoc-staff")
	staff := decode[map[string]store.User](t, send(t, e.h, "GET", "/v1/me", staffToken, ""), http.StatusOK)["user"]
	e.exec(`UPDATE users SET role = 'staff' WHERE id = $1`, staff.ID)
	wantError(t, send(t, e.h, "GET", "/v1/staff/associations", member, ""), http.StatusForbidden, "forbidden")

	rec = send(t, e.h, "GET", "/v1/staff/associations?status=pending&limit=100", staffToken, "")
	found := false
	for _, a := range decode[listResponse[store.Association]](t, rec, http.StatusOK).Data {
		found = found || a.ID == created.ID
	}
	if !found {
		t.Fatal("staff don't see the pending association")
	}

	// Rejected with a reason the association can read.
	review := func(status, note string) *store.Association {
		rec := send(t, e.h, "POST", "/v1/staff/associations/"+created.ID+"/review", staffToken,
			`{"status":"`+status+`","note":"`+note+`"}`)
		if rec.Code != http.StatusOK {
			wantError(t, rec, http.StatusConflict, "invalid_transition")
			return nil
		}
		a := decode[store.Association](t, rec, http.StatusOK)
		return &a
	}
	if a := review("rejected", "Falta el RFC"); a == nil || a.Status != store.AssociationRejected {
		t.Fatalf("reject: %+v", a)
	}
	rec = send(t, e.h, "GET", "/v1/associations/mine", assoc, "")
	if mine := decode[store.Association](t, rec, http.StatusOK); mine.ReviewNote == nil || *mine.ReviewNote != "Falta el RFC" {
		t.Fatalf("association can't read why: %+v", mine)
	}
	if a := review("suspended", "no"); a != nil {
		t.Fatal("suspended a rejected association")
	}

	// Editing a rejected association sends it back for review.
	rec = send(t, e.h, "PUT", "/v1/associations/mine", assoc, strings.Replace(details, "Patitas", "Patas", 1))
	if edited := decode[store.Association](t, rec, http.StatusOK); edited.Status != store.AssociationPending || edited.Name != "Patas Unidas" {
		t.Fatalf("edited: %+v", edited)
	}

	// Verified: now members see it and can offer to its need.
	if a := review("verified", ""); a == nil || a.Status != store.AssociationVerified || a.ReviewedAt == nil {
		t.Fatalf("verify: %+v", a)
	}
	if a, n := visible(); a != 1 || n != 1 {
		t.Fatalf("verified association: %d associations, %d needs visible, want 1 and 1", a, n)
	}

	// Suspended: hidden again, its needs take no offers, and it can't edit.
	if a := review("suspended", "Reportes de reventa"); a == nil || a.Status != store.AssociationSuspended {
		t.Fatalf("suspend: %+v", a)
	}
	if a, n := visible(); a != 0 || n != 0 {
		t.Fatalf("suspended association visible: %d associations, %d needs", a, n)
	}
	wantError(t, send(t, e.h, "PUT", "/v1/associations/mine", assoc, details), http.StatusConflict, "suspended")

	rec = send(t, e.h, "POST", "/v1/locations", member, `{"lat":61,"lng":11}`)
	decode[store.Location](t, rec, http.StatusCreated)
	rec = send(t, e.h, "POST", "/v1/items", member, `{"category":"beds","title":"Cama","species":"dog","condition":"good"}`)
	item := decode[store.Item](t, rec, http.StatusCreated)
	wantError(t, send(t, e.h, "POST", "/v1/matches", member, `{"item_id":"`+item.ID+`","need_id":"`+need+`"}`),
		http.StatusConflict, "need_closed")

	wantError(t, send(t, e.h, "POST", "/v1/staff/associations/"+someID+"/review", staffToken, `{"status":"verified"}`),
		http.StatusNotFound, "association_not_found")
}
