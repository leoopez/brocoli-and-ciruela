package telemetry

import (
	"context"
	"log/slog"
	"sync"
)

// User is who a request acts as, for the logs.
type User struct {
	ID    string
	Email string
	Role  string
}

// userSlot is filled in by the auth middleware, which runs inside the logging
// middleware and so cannot hand its context back out.
type userSlot struct {
	mu   sync.Mutex
	user *User
}

type userKey struct{}

// WithUserSlot returns a context in which SetUser records the request's user.
func WithUserSlot(ctx context.Context) context.Context {
	return context.WithValue(ctx, userKey{}, &userSlot{})
}

// SetUser records who the request acts as. Every later log line of the
// request, and the request log itself, carries it.
func SetUser(ctx context.Context, u User) {
	if slot, ok := ctx.Value(userKey{}).(*userSlot); ok {
		slot.mu.Lock()
		slot.user = &u
		slot.mu.Unlock()
	}
}

// UserFrom returns the user SetUser recorded, if any.
func UserFrom(ctx context.Context) (User, bool) {
	slot, ok := ctx.Value(userKey{}).(*userSlot)
	if !ok {
		return User{}, false
	}
	slot.mu.Lock()
	defer slot.mu.Unlock()
	if slot.user == nil {
		return User{}, false
	}
	return *slot.user, true
}

// Handler adds the context's trace and user to each record. Log with the
// *Context methods (InfoContext and so on) for it to see them.
type Handler struct {
	slog.Handler
}

// NewHandler wraps h.
func NewHandler(h slog.Handler) *Handler { return &Handler{Handler: h} }

func (h *Handler) Handle(ctx context.Context, r slog.Record) error {
	if s, ok := SpanFrom(ctx); ok {
		r.AddAttrs(slog.String("trace_id", s.TraceID), slog.String("span_id", s.SpanID))
		if s.ParentID != "" {
			r.AddAttrs(slog.String("parent_span_id", s.ParentID))
		}
	}
	if u, ok := UserFrom(ctx); ok {
		r.AddAttrs(slog.Group("user",
			slog.String("id", u.ID), slog.String("email", u.Email), slog.String("role", u.Role)))
	}
	return h.Handler.Handle(ctx, r)
}

func (h *Handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &Handler{Handler: h.Handler.WithAttrs(attrs)}
}

func (h *Handler) WithGroup(name string) slog.Handler {
	return &Handler{Handler: h.Handler.WithGroup(name)}
}
