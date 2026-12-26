package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/leoopez/brocoli-and-ciruela/internal/store"
)

const someID = "00000000-0000-0000-0000-00000000dead"

// loggedInStore accepts any token as a member's. Other calls panic unless
// overridden.
type loggedInStore struct{ Store }

func (loggedInStore) UserBySession(context.Context, []byte) (store.User, error) {
	return store.User{ID: someID, Role: roleMember}, nil
}

func TestDonationValidation(t *testing.T) {
	h := newTestServer(loggedInStore{})
	long := strings.Repeat("x", maxTitleLen+1)
	cases := []struct{ name, method, target, body, mentions string }{
		{"location without lat", "POST", "/v1/locations", `{"lng":1}`, "lat"},
		{"location out of range", "POST", "/v1/locations", `{"lat":1,"lng":181}`, "lng"},
		{"item blank title", "POST", "/v1/items", `{"category":"beds","title":" ","condition":"good"}`, "title"},
		{"item long title", "POST", "/v1/items", `{"category":"beds","title":"` + long + `","condition":"good"}`, "title"},
		{"item NUL in title", "POST", "/v1/items", `{"category":"beds","title":"a\u0000b","condition":"good"}`, "title"},
		{"item no condition", "POST", "/v1/items", `{"category":"beds","title":"Bed"}`, "condition"},
		{"item bad size", "POST", "/v1/items", `{"category":"beds","title":"Bed","condition":"good","size":"huge"}`, "size"},
		{"item zero quantity", "POST", "/v1/items", `{"category":"beds","title":"Bed","condition":"good","quantity":0}`, "quantity"},
		{"item bad location id", "POST", "/v1/items", `{"category":"beds","title":"Bed","condition":"good","pickup_location_id":"1"}`, "pickup_location_id"},
		{"match bad ids", "POST", "/v1/matches", `{"item_id":"x","need_id":"y"}`, "item_id must be a UUID; need_id"},
		{"match zero quantity", "POST", "/v1/matches", `{"item_id":"` + someID + `","need_id":"` + someID + `","quantity":0}`, "quantity"},
		{"needs without position", "GET", "/v1/needs/nearby", "", "lat"},
		{"needs bad species", "GET", "/v1/needs/nearby?lat=1&lng=1&species=dragon", "", "species"},
		{"items bad limit", "GET", "/v1/items?limit=0", "", "limit"},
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

func TestDonationRoutesNeedLogin(t *testing.T) {
	h := newTestServer(&fakeStore{})
	for _, route := range []string{
		"POST /v1/locations", "GET /v1/locations", "POST /v1/items", "GET /v1/items", "POST /v1/items/" + someID + "/photos",
		"POST /v1/matches", "GET /v1/matches",
	} {
		method, target, _ := strings.Cut(route, " ")
		if rec := send(t, h, method, target, "", ""); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s: got %d, want 401", route, rec.Code)
		}
	}
}

// --- against a real database ---

type env struct {
	t    *testing.T
	h    http.Handler
	pool *pgxpool.Pool
}

func newEnv(t *testing.T) env {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	pool, err := store.Connect(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return env{t, newTestServer(store.New(pool)), pool}
}

func (e env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.pool.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatal(err)
	}
}

func (e env) scalar(sql string, args ...any) string {
	e.t.Helper()
	var v string
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		e.t.Fatal(err)
	}
	return v
}

func (e env) signup(name string) string {
	e.t.Helper()
	email := fmt.Sprintf("%s-%d@example.com", name, time.Now().UnixNano())
	rec := send(e.t, e.h, "POST", "/v1/auth/signup", "", `{"email":"`+email+`","password":"correct horse","display_name":"T"}`)
	e.t.Cleanup(func() { e.exec(`DELETE FROM users WHERE email = $1`, email) })
	return decode[authResponse](e.t, rec, http.StatusCreated).Token
}

// association adds an association with the given status at 60N 10E, far
// from the seeded one in Madrid.
func (e env) association(status string) string {
	id := e.scalar(`INSERT INTO associations (name, country, location, status)
		VALUES ('Test Association', 'NO', ST_SetSRID(ST_MakePoint(10, 60), 4326)::geography, $1::association_status)
		RETURNING id::text`, status)
	e.t.Cleanup(func() { e.exec(`DELETE FROM associations WHERE id = $1`, id) })
	return id
}

func (e env) need(associationID, category, species, size string, quantity int) string {
	return e.scalar(`INSERT INTO needs (association_id, category_id, title, species, size, quantity_requested)
		SELECT $1, id, 'Need', $3::pet_species, NULLIF($4, '')::item_size, $5 FROM categories WHERE slug = $2
		RETURNING id::text`, associationID, category, species, size, quantity)
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder, status int) T {
	t.Helper()
	var v T
	if rec.Code != status {
		t.Fatalf("got %d %s, want %d", rec.Code, rec.Body, status)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func wantError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status || errorCode(t, rec) != code {
		t.Fatalf("got %d %s, want %d %s", rec.Code, rec.Body, status, code)
	}
}

const bedBody = `{"category":"beds","title":"Dog bed","species":"dog","size":"m","condition":"good","quantity":3}`

func TestLocationsAndItems(t *testing.T) {
	e := newEnv(t)
	ana, ben := e.signup("ana"), e.signup("ben")

	wantError(t, send(t, e.h, "POST", "/v1/items", ana, bedBody), 422, "location_not_found")

	home := decode[store.Location](t, send(t, e.h, "POST", "/v1/locations", ana, `{"lat":60.01,"lng":10.02}`), 201)
	if !home.IsDefault || home.Label != "Home" || home.Lat != 60.01 || home.Lng != 10.02 {
		t.Fatalf("first location: %+v", home)
	}
	work := decode[store.Location](t, send(t, e.h, "POST", "/v1/locations", ana, `{"label":"Work","lat":60.1,"lng":10,"is_default":true}`), 201)
	locs := decode[listResponse[store.Location]](t, send(t, e.h, "GET", "/v1/locations", ana, ""), 200).Data
	if len(locs) != 2 || locs[0].ID != work.ID || !locs[0].IsDefault || locs[1].IsDefault {
		t.Fatalf("new default should replace the old one: %+v", locs)
	}

	item := decode[store.Item](t, send(t, e.h, "POST", "/v1/items", ana, bedBody), 201)
	if *item.PickupLocationID != work.ID || item.Category != "beds" || *item.Size != "m" || item.Quantity != 3 || item.Status != "available" {
		t.Fatalf("item: %+v", item)
	}
	rec := send(t, e.h, "POST", "/v1/items", ana, `{"category":"toys","title":"Ball","condition":"new","pickup_location_id":"`+home.ID+`"}`)
	ball := decode[store.Item](t, rec, 201)
	if *ball.PickupLocationID != home.ID || ball.Species != "any" || ball.Size != nil || ball.Quantity != 1 {
		t.Fatalf("defaults: %+v", ball)
	}
	if strings.Contains(rec.Body.String(), `"lat"`) {
		t.Fatal("item response exposes coordinates")
	}
	wantError(t, send(t, e.h, "POST", "/v1/items", ana, `{"category":"nope","title":"X","condition":"new"}`), 422, "category_not_found")

	// Ben can neither use nor see what belongs to Ana.
	wantError(t, send(t, e.h, "POST", "/v1/items", ben, `{"category":"toys","title":"X","condition":"new","pickup_location_id":"`+home.ID+`"}`), 422, "location_not_found")
	for _, target := range []string{"/v1/locations", "/v1/items", "/v1/matches"} {
		if got := send(t, e.h, "GET", target, ben, "").Body.String(); got != "{\"data\":[]}\n" {
			t.Fatalf("%s as Ben: %s", target, got)
		}
	}
	if items := decode[listResponse[store.Item]](t, send(t, e.h, "GET", "/v1/items?limit=1", ana, ""), 200).Data; len(items) != 1 || items[0].ID != ball.ID {
		t.Fatalf("newest item first: %+v", items)
	}
}

func TestNearbyNeeds(t *testing.T) {
	e := newEnv(t)
	association := e.association("verified")
	dogBed := e.need(association, "beds", "dog", "m", 5)
	anyBed := e.need(association, "beds", "any", "", 1)
	toy := e.need(association, "toys", "cat", "", 2)
	expired := e.need(association, "beds", "dog", "", 1)
	closed := e.need(association, "beds", "dog", "", 1)
	e.exec(`UPDATE needs SET expires_at = now() - interval '1 day' WHERE id = $1`, expired)
	e.exec(`UPDATE needs SET status = 'closed' WHERE id = $1`, closed)
	e.exec(`UPDATE needs SET urgency = 'high', quantity_fulfilled = 2, status = 'partially_fulfilled' WHERE id = $1`, dogBed)

	cases := []struct {
		query string
		want  []string
	}{
		{"", []string{dogBed, anyBed, toy}},
		{"&category=beds", []string{dogBed, anyBed}},
		{"&species=cat", []string{anyBed, toy}},
		{"&species=any", []string{dogBed, anyBed, toy}},
		{"&category=beds&size=l", []string{anyBed}},
		{"&category=nope", nil},
	}
	for _, c := range cases {
		needs := decode[listResponse[store.NearbyNeed]](t, send(t, e.h, "GET", "/v1/needs/nearby?lat=60.01&lng=10"+c.query, "", ""), 200).Data
		got := map[string]store.NearbyNeed{}
		for _, n := range needs {
			got[n.ID] = n
		}
		if len(got) != len(c.want) {
			t.Fatalf("%q: got %+v, want %d needs", c.query, needs, len(c.want))
		}
		for _, id := range c.want {
			if _, ok := got[id]; !ok {
				t.Fatalf("%q: need %s missing from %+v", c.query, id, needs)
			}
		}
		if c.query == "" {
			if n := needs[0]; n.ID != dogBed || n.StillNeeded != 3 || n.DistanceM < 1000 || n.DistanceM > 1250 {
				t.Fatalf("most urgent first, with details: %+v", n)
			}
		}
	}
}

func TestProposeMatch(t *testing.T) {
	e := newEnv(t)
	ana, ben := e.signup("ana"), e.signup("ben")
	association := e.association("verified")
	bed := e.need(association, "beds", "dog", "m", 2)
	catBed := e.need(association, "beds", "cat", "", 1)
	largeBed := e.need(association, "beds", "dog", "l", 1)
	toy := e.need(association, "toys", "any", "", 1)
	closed := e.need(association, "beds", "dog", "", 1)
	e.exec(`UPDATE needs SET status = 'closed' WHERE id = $1`, closed)

	send(t, e.h, "POST", "/v1/locations", ana, `{"lat":60.01,"lng":10}`)
	item := decode[store.Item](t, send(t, e.h, "POST", "/v1/items", ana, bedBody), 201)
	offer := func(token, itemID, needID, extra string) *httptest.ResponseRecorder {
		return send(t, e.h, "POST", "/v1/matches", token, `{"item_id":"`+itemID+`","need_id":"`+needID+`"`+extra+`}`)
	}

	wantError(t, offer(ben, item.ID, bed, ""), 404, "item_not_found")
	wantError(t, offer(ana, item.ID, someID, ""), 404, "need_not_found")
	wantError(t, offer(ana, item.ID, closed, ""), 409, "need_closed")
	wantError(t, offer(ana, item.ID, catBed, ""), 422, "not_compatible")
	wantError(t, offer(ana, item.ID, largeBed, ""), 422, "not_compatible")
	wantError(t, offer(ana, item.ID, toy, ""), 422, "not_compatible")
	wantError(t, offer(ana, item.ID, bed, `,"quantity":3`), 422, "quantity_too_large")

	// An item with no stated size does not fit a need that asks for one.
	noSize := decode[store.Item](t, send(t, e.h, "POST", "/v1/items", ana, `{"category":"beds","title":"Bed","condition":"good"}`), 201)
	wantError(t, offer(ana, noSize.ID, bed, ""), 422, "not_compatible")

	// The same offer sent several times at once creates exactly one match.
	recs := make([]*httptest.ResponseRecorder, 5)
	var wg sync.WaitGroup
	for i := range recs {
		wg.Go(func() { recs[i] = offer(ana, item.ID, bed, "") })
	}
	wg.Wait()
	var match store.Match
	created := 0
	for _, rec := range recs {
		if rec.Code == http.StatusCreated {
			created++
			match = decode[store.Match](t, rec, 201)
		} else {
			wantError(t, rec, 409, "already_offered")
		}
	}
	if created != 1 {
		t.Fatalf("%d offers created, want 1", created)
	}
	// The item has 3 and the need wants 2.
	if match.Quantity != 2 || match.Status != "proposed" || *match.NeedID != bed || match.AssociationID != association {
		t.Fatalf("match: %+v", match)
	}
	if n := e.scalar(`SELECT count(*)::text FROM match_events WHERE match_id = $1 AND from_status IS NULL AND to_status = 'proposed'`, match.ID); n != "1" {
		t.Fatalf("%s history rows, want 1", n)
	}
	if got := decode[listResponse[store.Match]](t, send(t, e.h, "GET", "/v1/matches", ana, ""), 200).Data; len(got) != 1 || got[0].ID != match.ID {
		t.Fatalf("my matches: %+v", got)
	}

	e.exec(`UPDATE items SET status = 'withdrawn' WHERE id = $1`, noSize.ID)
	wantError(t, offer(ana, noSize.ID, bed, ""), 409, "item_unavailable")
}
