package telemetry

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
)

const parent = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"

func TestFromTraceparentContinuesTheCallersTrace(t *testing.T) {
	s := FromTraceparent(parent)
	if s.TraceID != "4bf92f3577b34da6a3ce929d0e0e4736" || s.ParentID != "00f067aa0ba902b7" {
		t.Fatalf("got %+v", s)
	}
	if len(s.SpanID) != 16 || s.SpanID == s.ParentID {
		t.Fatalf("span id %q", s.SpanID)
	}
	if got := FromTraceparent(s.Traceparent()); got.TraceID != s.TraceID || got.ParentID != s.SpanID {
		t.Fatalf("round trip: %+v from %+v", got, s)
	}
}

func TestFromTraceparentStartsANewTraceForBadHeaders(t *testing.T) {
	for _, h := range []string{
		"",
		"garbage",
		"01-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01", // unknown version
		"00-00000000000000000000000000000000-00f067aa0ba902b7-01", // zero trace id
		"00-4BF92F3577B34DA6A3CE929D0E0E4736-00f067aa0ba902b7-01", // upper case
		"00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7",    // no flags
	} {
		s := FromTraceparent(h)
		if s.ParentID != "" || len(s.TraceID) != 32 || s.TraceID == "4bf92f3577b34da6a3ce929d0e0e4736" {
			t.Errorf("%q: got %+v", h, s)
		}
	}
}

func TestPayloadRemovesSecrets(t *testing.T) {
	body := `{"email":"a@b.co","password":"hunter22","user":{"Token":"bcs_x"},` +
		`"note":"my token is bcs_abc-DEF_1, ok","items":[{"api_key":"k","title":"Bed"}]}`
	got, _ := json.Marshal(Payload([]byte(body), false, 4096))
	want := `{"email":"a@b.co","items":[{"api_key":"[REDACTED]","title":"Bed"}],` +
		`"note":"my token is [REDACTED], ok","password":"[REDACTED]","user":{"Token":"[REDACTED]"}}`
	if string(got) != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestPayloadPlaceholders(t *testing.T) {
	cases := []struct {
		body      string
		truncated bool
		want      any
	}{
		{"", false, nil},
		{"  ", false, nil},
		{"password=hunter22", false, "[omitted: 17 bytes, not JSON]"},
		{`{"password":"hun`, true, "[omitted: body over 65536 bytes]"},
		{`{"a":"0123456789"}`, false, `{"a":"0123…[8 more bytes]`},
	}
	for _, c := range cases {
		if got := Payload([]byte(c.body), c.truncated, 10); got != c.want {
			t.Errorf("%q: got %#v, want %#v", c.body, got, c.want)
		}
	}
}

func TestCaptureKeepsOnlyTheLimit(t *testing.T) {
	var c Capture
	n, _ := c.Write(bytes.Repeat([]byte("x"), CaptureLimit-1))
	m, _ := c.Write([]byte("yz"))
	if n+m != CaptureLimit+1 || len(c.Bytes()) != CaptureLimit || !c.Truncated {
		t.Fatalf("wrote %d, kept %d, truncated %v", n+m, len(c.Bytes()), c.Truncated)
	}
}

func TestHandlerAddsTraceAndUser(t *testing.T) {
	var out bytes.Buffer
	log := slog.New(NewHandler(slog.NewJSONHandler(&out, nil))).With("svc", "api")

	span := FromTraceparent(parent)
	ctx := WithUserSlot(WithSpan(context.Background(), span))
	SetUser(ctx, User{ID: "u1", Email: "a@b.co", Role: "owner"})
	log.InfoContext(ctx, "hello")
	log.Info("no context")

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	var first, second map[string]any
	_ = json.Unmarshal([]byte(lines[0]), &first)
	_ = json.Unmarshal([]byte(lines[1]), &second)
	if first["trace_id"] != span.TraceID || first["span_id"] != span.SpanID ||
		first["parent_span_id"] != span.ParentID || first["svc"] != "api" {
		t.Fatalf("first line: %s", lines[0])
	}
	if user, _ := first["user"].(map[string]any); user["id"] != "u1" || user["email"] != "a@b.co" {
		t.Fatalf("first line user: %s", lines[0])
	}
	if _, ok := second["trace_id"]; ok {
		t.Fatalf("second line: %s", lines[1])
	}
}
