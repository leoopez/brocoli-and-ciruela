package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/leoopez/brocoli-and-ciruela/internal/store"
)

func send(t *testing.T, h http.Handler, method, target, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func errorCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body errorBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("not an error body: %s", rec.Body)
	}
	return body.Error.Code
}

// Validation happens before any store call; the fake panics if one is made.
func TestSignupValidation(t *testing.T) {
	h := newTestServer(&fakeStore{})
	cases := map[string]string{
		"not json":          `nope`,
		"unknown field":     `{"email":"a@b.co","password":"12345678","display_name":"A","admin":true}`,
		"two objects":       `{"email":"a@b.co"}{}`,
		"bad email":         `{"email":"not-an-email","password":"12345678","display_name":"A"}`,
		"email with name":   `{"email":"A <a@b.co>","password":"12345678","display_name":"A"}`,
		"short password":    `{"email":"a@b.co","password":"1234567","display_name":"A"}`,
		"long password":     `{"email":"a@b.co","password":"` + strings.Repeat("x", 129) + `","display_name":"A"}`,
		"blank name":        `{"email":"a@b.co","password":"12345678","display_name":"   "}`,
		"admin role":        `{"email":"a@b.co","password":"12345678","display_name":"A","role":"admin"}`,
		"unknown role":      `{"email":"a@b.co","password":"12345678","display_name":"A","role":"cat"}`,
		"oversized payload": `{"email":"` + strings.Repeat("a", maxBodyBytes) + `"}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			rec := send(t, h, http.MethodPost, "/v1/auth/signup", "", body)
			if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "invalid_body" {
				t.Fatalf("got %d %s", rec.Code, rec.Body)
			}
		})
	}
}

func TestProtectedRouteNeedsBearerToken(t *testing.T) {
	h := newTestServer(&fakeStore{})
	for _, header := range []string{"", "Bearer", "Bearer   ", "Basic dXNlcjpwYXNz", "bcs_abc"} {
		req := httptest.NewRequest(http.MethodGet, "/v1/me", nil)
		if header != "" {
			req.Header.Set("Authorization", header)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized || rec.Header().Get("WWW-Authenticate") == "" {
			t.Errorf("Authorization %q: got %d", header, rec.Code)
		}
	}
}

// TestAuthFlow runs sign-up, login and logout against a real database.
func TestAuthFlow(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	pool, err := store.Connect(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	h := newTestServer(store.New(pool))

	email := fmt.Sprintf("auth-test-%d@example.com", time.Now().UnixNano())
	t.Cleanup(func() { pool.Exec(context.Background(), `DELETE FROM users WHERE email = $1`, email) })

	// Sign up.
	rec := send(t, h, http.MethodPost, "/v1/auth/signup", "",
		`{"email":"`+email+`","password":"correct horse","display_name":" Ana "}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("signup: %d %s", rec.Code, rec.Body)
	}
	var signup authResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &signup); err != nil {
		t.Fatal(err)
	}
	if signup.User.Role != "owner" || signup.User.DisplayName != "Ana" || signup.User.EmailVerified || signup.Token == "" {
		t.Fatalf("signup response: %+v", signup)
	}
	if d := time.Until(signup.ExpiresAt); d < sessionTTL-time.Minute || d > sessionTTL {
		t.Fatalf("expires_at %v is not about 30 days out", signup.ExpiresAt)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("token response may be cached")
	}

	// The token works.
	rec = send(t, h, http.MethodGet, "/v1/me", signup.Token, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), signup.User.ID) {
		t.Fatalf("me: %d %s", rec.Code, rec.Body)
	}

	// Same email again, in different case: rejected.
	rec = send(t, h, http.MethodPost, "/v1/auth/signup", "",
		`{"email":"`+strings.ToUpper(email)+`","password":"another one","display_name":"B"}`)
	if rec.Code != http.StatusConflict || errorCode(t, rec) != "email_taken" {
		t.Fatalf("duplicate signup: %d %s", rec.Code, rec.Body)
	}

	// Wrong password, unknown email, and a seeded account with no password all look the same.
	for _, body := range []string{
		`{"email":"` + email + `","password":"wrong horse"}`,
		`{"email":"nobody-here@example.com","password":"correct horse"}`,
		`{"email":"owner@example.com","password":""}`,
	} {
		rec = send(t, h, http.MethodPost, "/v1/auth/login", "", body)
		if rec.Code != http.StatusUnauthorized || errorCode(t, rec) != "invalid_credentials" {
			t.Fatalf("bad login %s: %d %s", body, rec.Code, rec.Body)
		}
	}

	// Log in with the right password, email in different case: a second, different token.
	rec = send(t, h, http.MethodPost, "/v1/auth/login", "",
		`{"email":"`+strings.ToUpper(email)+`","password":"correct horse"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("login: %d %s", rec.Code, rec.Body)
	}
	var login authResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &login); err != nil {
		t.Fatal(err)
	}
	if login.Token == signup.Token || login.User.ID != signup.User.ID {
		t.Fatalf("login response: %+v", login)
	}

	// Logging out ends only that session.
	if rec = send(t, h, http.MethodPost, "/v1/auth/logout", login.Token, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("logout: %d %s", rec.Code, rec.Body)
	}
	if rec = send(t, h, http.MethodGet, "/v1/me", login.Token, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("me after logout: %d", rec.Code)
	}
	if rec = send(t, h, http.MethodGet, "/v1/me", signup.Token, ""); rec.Code != http.StatusOK {
		t.Fatalf("other session should survive: %d", rec.Code)
	}

	// Expired sessions are rejected.
	if _, err := pool.Exec(context.Background(),
		`UPDATE sessions SET expires_at = now() - interval '1 second'
		 WHERE user_id = $1`, signup.User.ID); err != nil {
		t.Fatal(err)
	}
	if rec = send(t, h, http.MethodGet, "/v1/me", signup.Token, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("me with expired session: %d", rec.Code)
	}
}
