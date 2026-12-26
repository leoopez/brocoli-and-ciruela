package httpapi

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/leoopez/brocoli-and-ciruela/internal/store"
)

func TestListingValidation(t *testing.T) {
	h := newTestServer(roleStore{role: roleAssociation})
	const ok = `"category":"toys","title":"Ball","condition":"new"`
	cases := []struct{ name, method, target, body, mentions string }{
		{"no price", "POST", "/v1/listings", `{` + ok + `}`, "price_cents"},
		{"negative price", "POST", "/v1/listings", `{` + ok + `,"price_cents":-1}`, "price_cents"},
		{"price too high", "POST", "/v1/listings", `{` + ok + `,"price_cents":100001}`, "price_cents"},
		{"new with no stock", "POST", "/v1/listings", `{` + ok + `,"price_cents":0,"quantity":0}`, "quantity must be between 1"},
		{"no condition", "POST", "/v1/listings", `{"category":"toys","title":"Ball","price_cents":0}`, "condition"},
		{"bad status", "PUT", "/v1/listings/" + someID, `{` + ok + `,"price_cents":0,"status":"sold"}`, "status"},
		{"bad id", "PUT", "/v1/listings/x", `{` + ok + `,"price_cents":0}`, "id must be a UUID"},
		{"nearby without position", "GET", "/v1/listings/nearby", "", "lat"},
		{"nearby bad species", "GET", "/v1/listings/nearby?lat=1&lng=1&species=dragon", "", "species"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := send(t, h, c.method, c.target, "tok", c.body)
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), c.mentions) {
				t.Fatalf("got %d %s, want 400 mentioning %q", rec.Code, rec.Body, c.mentions)
			}
		})
	}
}

// associationAccount signs up an association account and registers its
// association at 62N 12E, away from other test data. It returns the token
// and the association's id.
func (e env) associationAccount(name string, status string) (string, string) {
	e.t.Helper()
	email := fmt.Sprintf("%s-%d@example.com", name, time.Now().UnixNano())
	e.t.Cleanup(func() {
		e.exec(`DELETE FROM associations WHERE id IN (
			SELECT m.association_id FROM association_members m JOIN users u ON u.id = m.user_id WHERE u.email = $1)`, email)
		e.exec(`DELETE FROM users WHERE email = $1`, email)
	})
	rec := send(e.t, e.h, "POST", "/v1/auth/signup/association", "",
		`{"email":"`+email+`","password":"correct horse","display_name":"T"}`)
	token := decode[authResponse](e.t, rec, http.StatusCreated).Token
	rec = send(e.t, e.h, "POST", "/v1/associations", token, `{"name":"`+name+`","country":"NO","lat":62,"lng":12}`)
	id := decode[store.Association](e.t, rec, http.StatusCreated).ID
	e.exec(`UPDATE associations SET status = $2::association_status WHERE id = $1`, id, status)
	return token, id
}

func TestShop(t *testing.T) {
	e := newEnv(t)
	shop, shopID := e.associationAccount("shop", "verified")
	pending, _ := e.associationAccount("shop-pending", "pending")
	other, _ := e.associationAccount("shop-other", "verified")
	member := e.signup("shopper")

	const ball = `{"category":"toys","title":" Pelota ","species":"dog","condition":"new","quantity":3,"price_cents":1500}`

	// Only a verified association lists, and only association accounts.
	wantError(t, send(t, e.h, "POST", "/v1/listings", pending, ball), http.StatusForbidden, "not_verified")
	wantError(t, send(t, e.h, "POST", "/v1/listings", member, ball), http.StatusForbidden, "forbidden")
	wantError(t, send(t, e.h, "POST", "/v1/listings", shop, strings.Replace(ball, "toys", "spaceships", 1)),
		http.StatusUnprocessableEntity, "category_not_found")

	rec := send(t, e.h, "POST", "/v1/listings", shop, ball)
	l := decode[store.Listing](t, rec, http.StatusCreated)
	if l.Title != "Pelota" || l.Quantity != 3 || l.PriceCents != 1500 || l.Currency != "MXN" || l.Status != store.ListingActive {
		t.Fatalf("created: %+v", l)
	}
	rec = send(t, e.h, "POST", "/v1/listings", shop,
		`{"category":"beds","title":"Cama","species":"cat","condition":"good","price_cents":0}`)
	free := decode[store.Listing](t, rec, http.StatusCreated)

	mine := decode[listResponse[store.Listing]](t, send(t, e.h, "GET", "/v1/listings/mine", shop, ""), http.StatusOK).Data
	if len(mine) != 2 || mine[0].ID != free.ID {
		t.Fatalf("mine, newest first: %+v", mine)
	}
	if theirs := decode[listResponse[store.Listing]](t, send(t, e.h, "GET", "/v1/listings/mine", other, ""), http.StatusOK).Data; len(theirs) != 0 {
		t.Fatalf("another association sees %d listings", len(theirs))
	}

	// Anyone sees in-stock listings nearby, without logging in.
	nearby := func(query string) []store.NearbyListing {
		rec := send(t, e.h, "GET", "/v1/listings/nearby?lat=62&lng=12&radius_m=1000"+query, "", "")
		return decode[listResponse[store.NearbyListing]](t, rec, http.StatusOK).Data
	}
	got := nearby("")
	if len(got) != 2 || got[0].AssociationID != shopID || got[0].AssociationName != "shop" || got[0].DistanceM != 0 {
		t.Fatalf("nearby: %+v", got)
	}
	if got := nearby("&category=toys&species=dog"); len(got) != 1 || got[0].ID != l.ID || got[0].PriceCents != 1500 {
		t.Fatalf("toys for dogs: %+v", got)
	}
	if got := nearby("&species=cat"); len(got) != 1 || got[0].ID != free.ID {
		t.Fatalf("for cats: %+v", got)
	}

	// Sold out and withdrawn listings are hidden; other associations can't edit them.
	edit := func(token, id, changes string) *httptest.ResponseRecorder {
		body := strings.Replace(ball, `"quantity":3`, changes, 1)
		return send(t, e.h, "PUT", "/v1/listings/"+id, token, body)
	}
	wantError(t, edit(other, l.ID, `"quantity":0`), http.StatusNotFound, "listing_not_found")
	if sold := decode[store.Listing](t, edit(shop, l.ID, `"quantity":0`), http.StatusOK); sold.Quantity != 0 || sold.Status != store.ListingActive {
		t.Fatalf("sold out: %+v", sold)
	}
	if got := nearby(""); len(got) != 1 || got[0].ID != free.ID {
		t.Fatalf("sold out still listed: %+v", got)
	}
	if back := decode[store.Listing](t, edit(shop, l.ID, `"quantity":2,"status":"withdrawn"`), http.StatusOK); back.Status != store.ListingWithdrawn {
		t.Fatalf("withdrawn: %+v", back)
	}
	if got := nearby(""); len(got) != 1 {
		t.Fatalf("withdrawn still listed: %+v", got)
	}
	// Leaving status out keeps it.
	if kept := decode[store.Listing](t, edit(shop, l.ID, `"quantity":2`), http.StatusOK); kept.Status != store.ListingWithdrawn {
		t.Fatalf("status changed without asking: %+v", kept)
	}

	// A suspended association's shop disappears, and it can't edit it.
	e.exec(`UPDATE associations SET status = 'suspended' WHERE id = $1`, shopID)
	if got := nearby(""); len(got) != 0 {
		t.Fatalf("suspended association's shop listed: %+v", got)
	}
	wantError(t, edit(shop, free.ID, `"quantity":1`), http.StatusForbidden, "not_verified")
	if still := decode[listResponse[store.Listing]](t, send(t, e.h, "GET", "/v1/listings/mine", shop, ""), http.StatusOK).Data; len(still) != 2 {
		t.Fatalf("suspended association can't see its own listings: %d", len(still))
	}
}
