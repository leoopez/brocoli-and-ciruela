package httpapi

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/leoopez/brocoli-and-ciruela/internal/geocode"
	"github.com/leoopez/brocoli-and-ciruela/internal/telemetry"
)

const callerTrace = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"

// logged serves one request and returns the response and the request's log line.
func logged(t *testing.T, st Store, req *http.Request, opts ...Option) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	var out bytes.Buffer
	log := slog.New(telemetry.NewHandler(slog.NewJSONHandler(&out, nil)))
	rec := httptest.NewRecorder()
	New(st, log, opts...).ServeHTTP(rec, req)

	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("log line is not JSON: %s", line)
		}
		if entry["msg"] == "request" {
			return rec, entry
		}
	}
	t.Fatalf("no request log in:\n%s", out.String())
	return nil, nil
}

func TestRequestLogContinuesTheTraceAndHidesSecrets(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/signup",
		strings.NewReader(`{"email":"a@b.co","password":"hunter22","display_name":" "}`))
	req.Header.Set("traceparent", callerTrace)
	req.Header.Set("User-Agent", "donation-agent/test")

	rec, entry := logged(t, &fakeStore{}, req)

	if entry["trace_id"] != "4bf92f3577b34da6a3ce929d0e0e4736" || entry["parent_span_id"] != "00f067aa0ba902b7" {
		t.Fatalf("trace: %v", entry)
	}
	if rec.Header().Get(TraceIDHeader) != entry["trace_id"] {
		t.Fatalf("%s header %q", TraceIDHeader, rec.Header().Get(TraceIDHeader))
	}
	body, _ := entry["request_body"].(map[string]any)
	if body["password"] != telemetry.Redacted || body["email"] != "a@b.co" {
		t.Fatalf("request_body: %v", entry["request_body"])
	}
	if resp, _ := entry["response_body"].(map[string]any); resp["error"] == nil {
		t.Fatalf("response_body: %v", entry["response_body"])
	}
	client, _ := entry["client"].(map[string]any)
	if entry["status"] != float64(400) || client["user_agent"] != "donation-agent/test" {
		t.Fatalf("entry: %v", entry)
	}
}

func TestRequestLogNamesTheUser(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/v1/items", strings.NewReader(`{"title":"Bed"}`))
	req.Header.Set("Authorization", "Bearer bcs_secret")

	_, entry := logged(t, loggedInStore{}, req)

	if user, _ := entry["user"].(map[string]any); user["id"] != someID {
		t.Fatalf("user: %v", entry["user"])
	}
	if len(entry["trace_id"].(string)) != 32 || entry["parent_span_id"] != nil {
		t.Fatalf("a request without traceparent starts a trace: %v", entry)
	}
	if line, _ := json.Marshal(entry); strings.Contains(string(line), "bcs_secret") {
		t.Fatalf("token logged: %s", line)
	}
}

func TestRequestLogWithoutPayloads(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/signup", strings.NewReader(`{"email":"a@b.co"}`))
	_, entry := logged(t, &fakeStore{}, req, LogPayloads(false, 0))
	if _, ok := entry["request_body"]; ok {
		t.Fatalf("payload logged: %v", entry)
	}
}

func TestRequestLogLeavesOutAddresses(t *testing.T) {
	g := &fakeGeocoder{places: []geocode.Place{{Name: "Calle de Serrano 1, Madrid", Lat: 40.4, Lng: -3.7}}}
	req := httptest.NewRequest(http.MethodGet, "/v1/geocode?q=Calle+de+Serrano+1", nil)
	req.Header.Set("Authorization", "Bearer tok")

	_, entry := logged(t, loggedInStore{}, req, WithGeocoder(g))

	if line, _ := json.Marshal(entry); strings.Contains(string(line), "Serrano") {
		t.Fatalf("address logged: %s", line)
	}
	if entry["query"] != omitted || entry["response_body"] != omitted || entry["status"] != float64(200) {
		t.Fatalf("entry: %v", entry)
	}
}
