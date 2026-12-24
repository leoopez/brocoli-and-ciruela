package httpapi

import (
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/leoopez/brocoli-and-ciruela/internal/telemetry"
)

// TraceIDHeader tells the caller which trace its request was logged under.
const TraceIDHeader = "X-Trace-Id"

// privatePaths are routes whose query and payloads are never logged, since
// they are someone's home address.
var privatePaths = map[string]bool{"/v1/geocode": true}

// omitted stands in for what a private route's log leaves out.
const omitted = "[omitted: private]"

type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
	body   *telemetry.Capture // nil when payloads are not logged
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(p []byte) (int, error) {
	n, err := r.ResponseWriter.Write(p)
	r.bytes += n
	if r.body != nil {
		_, _ = r.body.Write(p[:n])
	}
	return n, err
}

// observe starts the request's span, continuing the caller's trace when it
// sends a traceparent header, and logs the request when it ends: who made it,
// as which user, and, unless turned off, the payloads both ways with secrets
// removed. Log lines written during the request carry the same trace id.
func (s *server) observe(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		span := telemetry.FromTraceparent(r.Header.Get(telemetry.Header))
		ctx := telemetry.WithUserSlot(telemetry.WithSpan(r.Context(), span))
		r = r.WithContext(ctx)
		w.Header().Set(TraceIDHeader, span.TraceID)

		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		var reqBody *telemetry.Capture
		var body io.Reader
		if s.payloads {
			reqBody, rec.body = &telemetry.Capture{}, &telemetry.Capture{}
			body = io.TeeReader(r.Body, reqBody)
			r.Body = readCloser{body, r.Body}
		}

		next.ServeHTTP(rec, r)

		attrs := []any{
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration_ms", time.Since(start).Milliseconds(),
			"response_bytes", rec.bytes,
			slog.Group("client",
				"remote_addr", r.RemoteAddr,
				"forwarded_for", r.Header.Get("X-Forwarded-For"),
				"user_agent", r.UserAgent(),
			),
		}
		private := privatePaths[r.URL.Path]
		switch {
		case r.URL.RawQuery == "":
		case private:
			attrs = append(attrs, "query", omitted)
		default:
			attrs = append(attrs, "query", r.URL.RawQuery)
		}
		if s.payloads && private {
			attrs = append(attrs, "request_body", omitted, "response_body", omitted)
		} else if s.payloads {
			// Read what the handler left, so a request turned away before its
			// body was read is still logged with it.
			_, _ = io.Copy(io.Discard, io.LimitReader(body, telemetry.CaptureLimit+1))
			attrs = append(attrs,
				"request_body", telemetry.Payload(reqBody.Bytes(), reqBody.Truncated, s.payloadMax),
				"response_body", telemetry.Payload(rec.body.Bytes(), rec.body.Truncated, s.payloadMax),
			)
		}
		level := slog.LevelInfo
		if rec.status >= 500 {
			level = slog.LevelError
		}
		s.log.Log(ctx, level, "request", attrs...)
	})
}

type readCloser struct {
	io.Reader
	io.Closer
}

func (s *server) recoverPanics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				s.log.ErrorContext(r.Context(), "panic", "method", r.Method, "path", r.URL.Path, "panic", v)
				writeError(w, http.StatusInternalServerError, "internal", "something went wrong")
			}
		}()
		next.ServeHTTP(w, r)
	})
}
