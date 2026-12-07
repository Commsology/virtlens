package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"time"

	"github.com/neil1taylor/virtlens/internal/session"
)

const requestIDHeader = "X-Request-Id"

// requestID is the id the server gave the request being answered, for an error body to repeat. It reads the
// response header, which observed sets first, so a handler needs no request to find it.
func requestID(w http.ResponseWriter) string { return w.Header().Get(requestIDHeader) }

// statusWriter remembers the status and the size of an answer for the log line.
type statusWriter struct {
	http.ResponseWriter
	status int
	bytes  int64
}

// Unwrap lets http.ResponseController reach the connection through the recorder.
func (s *statusWriter) Unwrap() http.ResponseWriter { return s.ResponseWriter }

func (s *statusWriter) WriteHeader(code int) {
	if s.status == 0 {
		s.status = code
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusWriter) Write(b []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}
	n, err := s.ResponseWriter.Write(b)
	s.bytes += int64(n)
	return n, err
}

// userNote is where a guard leaves the name of the signed-in user for the request's log line. Only the name is kept:
// the session, and the token in it, never reach the logger.
type userNote struct{ name string }

type userNoteKey struct{}

// withSession hands the session to the handlers in the context and leaves the user's name for the request log.
func withSession(ctx context.Context, sess *session.Session) context.Context {
	if n, ok := ctx.Value(userNoteKey{}).(*userNote); ok {
		n.name = sess.User.Name
	}
	return context.WithValue(ctx, ctxKey{}, sess)
}

// observed gives every request a fresh id, sent back in X-Request-Id, and writes one log line when it ends.
// An id the caller sent is not reused: a log line would then carry text the caller chose. The line holds the
// id, method, path, status, size, duration and, for a signed-in request, the user's name, and nothing from the query string, the headers or the body.
// Probes are logged at debug level so the kubelet's calls do not fill the log. A nil logger logs nothing.
func observed(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var raw [16]byte
		_, _ = rand.Read(raw[:])
		id := hex.EncodeToString(raw[:])
		w.Header().Set(requestIDHeader, id)
		sw := &statusWriter{ResponseWriter: w}
		note := &userNote{}
		r = r.WithContext(context.WithValue(r.Context(), userNoteKey{}, note))
		start := time.Now()
		next.ServeHTTP(sw, r)
		if log == nil {
			return
		}
		if sw.status == 0 {
			sw.status = http.StatusOK
		}
		level := slog.LevelInfo
		if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
			level = slog.LevelDebug
		}
		attrs := []any{"requestId", id, "method", r.Method, "path", r.URL.Path,
			"status", sw.status, "bytes", sw.bytes, "durationMs", time.Since(start).Milliseconds()}
		if note.name != "" {
			attrs = append(attrs, "user", note.name)
		}
		log.Log(r.Context(), level, "request", attrs...)
	})
}
