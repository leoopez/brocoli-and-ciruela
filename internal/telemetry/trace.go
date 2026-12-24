// Package telemetry carries a trace through the API's logs.
//
// A trace follows the W3C Trace Context format (the "traceparent" header), so
// one id ties together the web app's request, the donation agent's work and
// every Go API call it makes. Each service adds its own spans under it.
package telemetry

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strings"
)

// Header is the W3C Trace Context header.
const Header = "traceparent"

// Span identifies one unit of work within a trace.
type Span struct {
	TraceID  string // 32 lowercase hex characters
	SpanID   string // 16 lowercase hex characters
	ParentID string // the caller's span, empty for a root span
}

// Traceparent formats the span as a traceparent header value.
func (s Span) Traceparent() string {
	return "00-" + s.TraceID + "-" + s.SpanID + "-01"
}

// Child returns a new span in the same trace, under s.
func (s Span) Child() Span {
	return Span{TraceID: s.TraceID, SpanID: randomHex(8), ParentID: s.SpanID}
}

// FromTraceparent starts a span under the caller's span. With a missing or
// malformed header it starts a new trace.
func FromTraceparent(header string) Span {
	parts := strings.Split(strings.TrimSpace(header), "-")
	if len(parts) == 4 && parts[0] == "00" &&
		isHex(parts[1], 32) && isHex(parts[2], 16) && isHex(parts[3], 2) {
		return Span{TraceID: parts[1], SpanID: randomHex(8), ParentID: parts[2]}
	}
	return NewTrace()
}

// NewTrace starts a new trace with a root span.
func NewTrace() Span {
	return Span{TraceID: randomHex(16), SpanID: randomHex(8)}
}

type spanKey struct{}

// WithSpan returns a context carrying s.
func WithSpan(ctx context.Context, s Span) context.Context {
	return context.WithValue(ctx, spanKey{}, s)
}

// SpanFrom returns the context's span, if any.
func SpanFrom(ctx context.Context) (Span, bool) {
	s, ok := ctx.Value(spanKey{}).(Span)
	return s, ok
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b) // never fails, see crypto/rand docs
	return hex.EncodeToString(b)
}

// isHex reports whether s is n lowercase hex characters, not all zero, as the
// spec requires for ids.
func isHex(s string, n int) bool {
	if len(s) != n {
		return false
	}
	nonZero := false
	for _, c := range s {
		switch {
		case c == '0':
		case '1' <= c && c <= '9', 'a' <= c && c <= 'f':
			nonZero = true
		default:
			return false
		}
	}
	return nonZero || n == 2 // the flags field may be 00
}
