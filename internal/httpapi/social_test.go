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

func TestSocialValidation(t *testing.T) {
	member := newTestServer(roleStore{role: roleMember})
	association := newTestServer(roleStore{role: roleAssociation})
	long := strings.Repeat("x", maxGoldMessageLen+1)
	cases := []struct {
		name                           string
		h                              http.Handler
		method, target, body, mentions string
	}{
		{"friend without email", member, "POST", "/v1/friends", `{}`, "email"},
		{"friend bad email", member, "POST", "/v1/friends", `{"email":"ana"}`, "email must be a valid address"},
		{"accept bad id", member, "POST", "/v1/friends/x/accept", ``, "user_id must be a UUID"},
		{"remove bad id", member, "DELETE", "/v1/friends/x", ``, "user_id must be a UUID"},
		{"apply bad id", member, "POST", "/v1/associations/x/gold-membership", `{}`, "id must be a UUID"},
		{"apply long message", member, "POST", "/v1/associations/" + someID + "/gold-membership", `{"message":"` + long + `"}`, "message"},
		{"leave bad id", member, "DELETE", "/v1/associations/x/gold-membership", ``, "id must be a UUID"},
		{"decide bad status", association, "POST", "/v1/associations/mine/gold-members/" + someID + "/decision", `{"status":"pending"}`, "status"},
		{"decide bad id", association, "POST", "/v1/associations/mine/gold-members/x/decision", `{"status":"active"}`, "id must be a UUID"},
		{"friend email and id", member, "POST", "/v1/friends", `{"email":"a@example.com","user_id":"` + someID + `"}`, "not both"},
		{"friend bad user id", member, "POST", "/v1/friends", `{"user_id":"x"}`, "user_id must be a UUID"},
		{"people without lat", member, "GET", "/v1/people/nearby?lng=1", ``, "lat"},
		{"people long name", member, "GET", "/v1/people/nearby?lat=1&lng=1&q=" + strings.Repeat("x", maxNameSearchLen+1), ``, "q must be"},
		{"discoverable missing", member, "PUT", "/v1/me/discoverable", `{}`, "discoverable is required"},
		{"list bad status", association, "GET", "/v1/associations/mine/gold-members?status=gold", ``, "status"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := send(t, c.h, c.method, c.target, "tok", c.body)
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), c.mentions) {
				t.Fatalf("got %d %s, want 400 mentioning %q", rec.Code, rec.Body, c.mentions)
			}
		})
	}
}

// member signs up a member and returns their token, email and id.
func (e env) member(name string) (token, email, id string) {
	e.t.Helper()
	email = fmt.Sprintf("%s-%d@example.com", name, time.Now().UnixNano())
	rec := send(e.t, e.h, "POST", "/v1/auth/signup", "", `{"email":"`+email+`","password":"correct horse","display_name":"`+name+`"}`)
	e.t.Cleanup(func() { e.exec(`DELETE FROM users WHERE email = $1`, email) })
	res := decode[authResponse](e.t, rec, http.StatusCreated)
	return res.Token, email, res.User.ID
}

func TestFriends(t *testing.T) {
	e := newEnv(t)
	ana, anaEmail, anaID := e.member("Ana")
	ben, benEmail, benID := e.member("Ben")
	cy, _, cyID := e.member("Cy")
	shop, shopID := e.associationAccount("friend-shop", "verified")
	shopEmail := e.scalar(`SELECT u.email::text FROM users u JOIN association_members m ON m.user_id = u.id
		WHERE m.association_id = $1`, shopID)

	add := func(token, email string) *httptest.ResponseRecorder {
		return send(t, e.h, "POST", "/v1/friends", token, `{"email":"`+email+`"}`)
	}
	friends := func(token string) []store.Friend {
		return decode[listResponse[store.Friend]](t, send(t, e.h, "GET", "/v1/friends", token, ""), http.StatusOK).Data
	}

	wantError(t, add(ana, "nobody@example.com"), http.StatusNotFound, "member_not_found")
	wantError(t, add(ana, shopEmail), http.StatusNotFound, "member_not_found")
	wantError(t, add(ana, strings.ToUpper(anaEmail)), http.StatusUnprocessableEntity, "cannot_friend_self")
	wantError(t, send(t, e.h, "GET", "/v1/friends", shop, ""), http.StatusForbidden, "forbidden")

	// Ana asks Ben; each sees it from their side, by name only.
	asked := decode[store.Friend](t, add(ana, benEmail), http.StatusCreated)
	if asked.UserID != benID || asked.DisplayName != "Ben" || asked.Status != store.FriendOutgoing {
		t.Fatalf("asked: %+v", asked)
	}
	wantError(t, add(ana, benEmail), http.StatusConflict, "already_asked")
	if got := friends(ben); len(got) != 1 || got[0].UserID != anaID || got[0].Status != store.FriendIncoming {
		t.Fatalf("Ben's list: %+v", got)
	}
	if strings.Contains(send(t, e.h, "GET", "/v1/friends", ben, "").Body.String(), "@") {
		t.Fatal("friends list shows an email")
	}
	wantError(t, send(t, e.h, "POST", "/v1/friends/"+benID+"/accept", ana, ""), http.StatusConflict, "not_yours_to_accept")

	// Ben accepts, by accepting or by asking back.
	accepted := decode[store.Friend](t, send(t, e.h, "POST", "/v1/friends/"+anaID+"/accept", ben, ""), http.StatusOK)
	if accepted.Status != store.FriendAccepted {
		t.Fatalf("accepted: %+v", accepted)
	}
	wantError(t, add(ana, benEmail), http.StatusConflict, "already_friends")

	add(cy, anaEmail)
	if f := decode[store.Friend](t, add(ana, e.scalar(`SELECT email::text FROM users WHERE id = $1`, cyID)), http.StatusCreated); f.Status != store.FriendAccepted {
		t.Fatalf("asking back should accept: %+v", f)
	}
	got := friends(ana)
	if len(got) != 2 || got[0].DisplayName != "Ben" || got[1].DisplayName != "Cy" {
		t.Fatalf("Ana's friends: %+v", got)
	}

	// Removing works from either side, once.
	if rec := send(t, e.h, "DELETE", "/v1/friends/"+anaID, ben, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("remove: %d %s", rec.Code, rec.Body)
	}
	wantError(t, send(t, e.h, "DELETE", "/v1/friends/"+benID, ana, ""), http.StatusNotFound, "friend_not_found")
	if got := friends(ana); len(got) != 1 || got[0].UserID != cyID {
		t.Fatalf("after removing Ben: %+v", got)
	}
}

func TestGoldMembers(t *testing.T) {
	e := newEnv(t)
	ana, _, anaID := e.member("Ana")
	ben, _, _ := e.member("Ben")
	shop, shopID := e.associationAccount("gold-shop", "verified")
	other, _ := e.associationAccount("gold-other", "verified")
	_, pendingID := e.associationAccount("gold-pending", "pending")

	apply := func(token, id, body string) *httptest.ResponseRecorder {
		return send(t, e.h, "POST", "/v1/associations/"+id+"/gold-membership", token, body)
	}
	applicants := func(token, query string) []store.GoldMember {
		rec := send(t, e.h, "GET", "/v1/associations/mine/gold-members"+query, token, "")
		return decode[listResponse[store.GoldMember]](t, rec, http.StatusOK).Data
	}
	decide := func(token, id, status string) *httptest.ResponseRecorder {
		return send(t, e.h, "POST", "/v1/associations/mine/gold-members/"+id+"/decision", token, `{"status":"`+status+`"}`)
	}

	wantError(t, apply(ana, pendingID, `{}`), http.StatusNotFound, "association_not_found")
	wantError(t, apply(ana, someID, `{}`), http.StatusNotFound, "association_not_found")
	wantError(t, apply(shop, shopID, `{}`), http.StatusForbidden, "forbidden")

	// Ana has handed one donation to the association, which it sees.
	send(t, e.h, "POST", "/v1/locations", ana, `{"lat":62,"lng":12}`)
	item := decode[store.Item](t, send(t, e.h, "POST", "/v1/items", ana, bedBody), http.StatusCreated)
	e.exec(`INSERT INTO matches (item_id, association_id, status, completed_at) VALUES ($1, $2, 'completed', now())`, item.ID, shopID)

	g := decode[store.GoldMembership](t, apply(ana, shopID, `{"message":" I walk dogs there "}`), http.StatusCreated)
	if g.AssociationID != shopID || g.AssociationName != "gold-shop" || g.Status != store.GoldPending || *g.Message != "I walk dogs there" {
		t.Fatalf("applied: %+v", g)
	}
	wantError(t, apply(ana, shopID, `{}`), http.StatusConflict, "already_applied")
	decode[store.GoldMembership](t, apply(ben, shopID, `{}`), http.StatusCreated)

	list := applicants(shop, "")
	if len(list) != 2 || list[0].UserID != anaID || list[0].Donations != 1 || list[1].Donations != 0 || list[0].Status != store.GoldPending {
		t.Fatalf("applicants, oldest pending first: %+v", list)
	}
	if got := applicants(other, ""); len(got) != 0 {
		t.Fatalf("another association sees %d applicants", len(got))
	}
	wantError(t, decide(other, list[0].ID, "active"), http.StatusNotFound, "gold_membership_not_found")

	// Approve Ana, decline Ben.
	if m := decode[store.GoldMember](t, decide(shop, list[0].ID, "active"), http.StatusOK); m.Status != store.GoldActive || m.DecidedAt == nil {
		t.Fatalf("approved: %+v", m)
	}
	decode[store.GoldMember](t, decide(shop, list[1].ID, "declined"), http.StatusOK)
	wantError(t, decide(shop, list[1].ID, "active"), http.StatusConflict, "invalid_transition")
	wantError(t, apply(ana, shopID, `{}`), http.StatusConflict, "already_gold")
	if got := applicants(shop, "?status=active"); len(got) != 1 || got[0].UserID != anaID {
		t.Fatalf("active: %+v", got)
	}
	mine := decode[listResponse[store.GoldMembership]](t, send(t, e.h, "GET", "/v1/gold-memberships", ana, ""), http.StatusOK).Data
	if len(mine) != 1 || mine[0].Status != store.GoldActive {
		t.Fatalf("Ana's memberships: %+v", mine)
	}

	// A declined member can apply again; Ben can't erase the decision by leaving.
	wantError(t, send(t, e.h, "DELETE", "/v1/associations/"+shopID+"/gold-membership", ben, ""), http.StatusNotFound, "gold_membership_not_found")
	if again := decode[store.GoldMembership](t, apply(ben, shopID, `{}`), http.StatusCreated); again.Status != store.GoldPending || again.DecidedAt != nil {
		t.Fatalf("applied again: %+v", again)
	}

	// Ana leaves; a suspended association can't decide.
	if rec := send(t, e.h, "DELETE", "/v1/associations/"+shopID+"/gold-membership", ana, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("leave: %d %s", rec.Code, rec.Body)
	}
	if got := applicants(shop, "?status=active"); len(got) != 0 {
		t.Fatalf("still active after leaving: %+v", got)
	}
	e.exec(`UPDATE associations SET status = 'suspended' WHERE id = $1`, shopID)
	wantError(t, decide(shop, applicants(shop, "")[0].ID, "active"), http.StatusForbidden, "not_verified")
	if mine := decode[listResponse[store.GoldMembership]](t, send(t, e.h, "GET", "/v1/gold-memberships", ben, ""), http.StatusOK).Data; len(mine) != 0 {
		t.Fatalf("a suspended association is still listed: %+v", mine)
	}
}

func TestNearbyPeople(t *testing.T) {
	e := newEnv(t)
	ana, _, anaID := e.member("Ana")
	ben, _, benID := e.member("Ben")
	cy, _, cyID := e.member("Cy")
	dee, _, deeID := e.member("Dee")
	_, _, hidID := e.member("Hidden")

	// Everyone lives around a point no other test uses; Dee 40 km away.
	home := func(id string, lat, lng float64) {
		e.exec(`INSERT INTO owner_locations (user_id, label, location, city, is_default)
			VALUES ($1, 'Home', ST_SetSRID(ST_MakePoint($3, $2), 4326)::geography, 'Testville', true)`, id, lat, lng)
	}
	home(anaID, -44.0, 171.0)
	home(benID, -44.0, 171.02)  // about 1.6 km east
	home(cyID, -44.0, 171.06)   // about 5 km
	home(deeID, -44.36, 171.0)  // about 40 km
	home(hidID, -44.0, 171.01)  // close, but not discoverable

	setDiscoverable := func(token string, on bool) store.User {
		body := fmt.Sprintf(`{"discoverable":%t}`, on)
		return decode[struct{ User store.User }](t, send(t, e.h, "PUT", "/v1/me/discoverable", token, body), http.StatusOK).User
	}
	for _, tok := range []string{ben, cy, dee} {
		if u := setDiscoverable(tok, true); !u.Discoverable {
			t.Fatalf("not discoverable: %+v", u)
		}
	}
	// Ben and Cy are friends, so Cy is a mutual friend once Ana befriends Cy.
	send(t, e.h, "POST", "/v1/friends", ben, `{"user_id":"`+cyID+`"}`)
	send(t, e.h, "POST", "/v1/friends", cy, `{"user_id":"`+benID+`"}`)

	nearby := func(query string) []store.NearbyMember {
		target := "/v1/people/nearby?lat=-44&lng=171&radius_m=10000" + query
		return decode[listResponse[store.NearbyMember]](t, send(t, e.h, "GET", target, ana, ""), http.StatusOK).Data
	}
	people := nearby("")
	if len(people) != 2 || people[0].UserID != benID || people[1].UserID != cyID {
		t.Fatalf("want Ben then Cy (not Ana, Hidden or Dee), got %+v", people)
	}
	if people[0].DistanceKm != 2 || people[0].Status != nil || people[0].City == nil || *people[0].City != "Testville" {
		t.Fatalf("Ben: %+v", people[0])
	}
	if got := nearby("&q=c"); len(got) != 1 || got[0].UserID != cyID {
		t.Fatalf("name search: %+v", got)
	}
	if got := nearby("&q=%25"); len(got) != 0 {
		t.Fatalf("%% is literal, got %+v", got)
	}

	// Connecting by id works for discoverable members only.
	wantError(t, send(t, e.h, "POST", "/v1/friends", ana, `{"user_id":"`+hidID+`"}`), http.StatusNotFound, "member_not_found")
	asked := decode[store.Friend](t, send(t, e.h, "POST", "/v1/friends", ana, `{"user_id":"`+cyID+`"}`), http.StatusCreated)
	if asked.Status != store.FriendOutgoing {
		t.Fatalf("asked: %+v", asked)
	}
	send(t, e.h, "POST", "/v1/friends/"+anaID+"/accept", cy, "")
	people = nearby("")
	if s := people[1].Status; s == nil || *s != store.FriendAccepted {
		t.Fatalf("Cy status: %+v", people[1])
	}
	if people[0].MutualFriends != 1 {
		t.Fatalf("Ben should share Cy with Ana: %+v", people[0])
	}

	// Turning it off hides them, but existing friends can still reach them by id.
	setDiscoverable(cy, false)
	if got := nearby(""); len(got) != 1 || got[0].UserID != benID {
		t.Fatalf("after Cy hid: %+v", got)
	}
	wantError(t, send(t, e.h, "POST", "/v1/friends", ana, `{"user_id":"`+cyID+`"}`), http.StatusConflict, "already_friends")
}
