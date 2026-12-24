package telemetry

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// Redacted replaces secrets in logged payloads.
const Redacted = "[REDACTED]"

// CaptureLimit is how much of a body is kept for the logs. A body is only
// logged if all of it fits, since a cut-off JSON body can't be parsed and so
// can't have its secrets removed.
const CaptureLimit = 64 << 10

// Keys whose values are never logged, matched case-insensitively as substrings.
var secretKeys = []string{"password", "token", "secret", "authorization", "api_key", "apikey", "cookie"}

// Session tokens anywhere in a string value.
var sessionToken = regexp.MustCompile(`bcs_[A-Za-z0-9_-]+`)

// Payload returns a body as it should appear in the logs: parsed JSON with its
// secrets replaced, cut to maxBytes once encoded. It returns nil for an empty
// body, and a placeholder for one that is too large or not JSON.
func Payload(body []byte, truncated bool, maxBytes int) any {
	if len(bytes.TrimSpace(body)) == 0 && !truncated {
		return nil
	}
	if truncated {
		return fmt.Sprintf("[omitted: body over %d bytes]", CaptureLimit)
	}
	var v any
	if err := json.Unmarshal(body, &v); err != nil {
		return fmt.Sprintf("[omitted: %d bytes, not JSON]", len(body))
	}
	v = Redact(v)
	out, err := json.Marshal(v)
	if err != nil {
		return "[omitted: cannot encode]"
	}
	if len(out) > maxBytes {
		return string(out[:maxBytes]) + fmt.Sprintf("…[%d more bytes]", len(out)-maxBytes)
	}
	return json.RawMessage(out)
}

// Redact returns a copy of a decoded JSON value without its secrets.
func Redact(v any) any {
	switch v := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, val := range v {
			if IsSecretKey(k) {
				out[k] = Redacted
			} else {
				out[k] = Redact(val)
			}
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, val := range v {
			out[i] = Redact(val)
		}
		return out
	case string:
		return sessionToken.ReplaceAllString(v, Redacted)
	default:
		return v
	}
}

// IsSecretKey reports whether a field of this name holds a secret.
func IsSecretKey(key string) bool {
	k := strings.ToLower(key)
	for _, s := range secretKeys {
		if strings.Contains(k, s) {
			return true
		}
	}
	return false
}

// Capture is an io.Writer that keeps the first CaptureLimit bytes written.
type Capture struct {
	buf       bytes.Buffer
	Truncated bool
}

func (c *Capture) Write(p []byte) (int, error) {
	room := CaptureLimit - c.buf.Len()
	if len(p) > room {
		c.Truncated = true
		c.buf.Write(p[:max(room, 0)])
	} else {
		c.buf.Write(p)
	}
	return len(p), nil
}

// Bytes returns what was kept.
func (c *Capture) Bytes() []byte { return c.buf.Bytes() }
