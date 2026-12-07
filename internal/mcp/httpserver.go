package mcp

import (
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// MaxMessageBytes is the largest message either transport accepts.
const MaxMessageBytes = 1 << 20

// HTTPHandler is the streamable HTTP endpoint. It answers POST only, one message
// per request, always as a single JSON object; it opens no stream, keeps no
// session and mints no session id. It does not sign anyone in: whoever mounts it
// puts the sign-in guard in front, and the caller's Authorization header is the
// credential every read is made with.
func (s *Server) HTTPHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			writeReply(w, failure(nil, http.StatusMethodNotAllowed, errInvalidRequest, "The MCP endpoint answers POST only.", nil))
			return
		}
		if s.cfg.LoopbackOnly && !loopbackHost(r.Host) {
			writeReply(w, failure(nil, http.StatusForbidden, errInvalidRequest, "This server answers only on localhost.", nil))
			return
		}
		if o := r.Header.Get("Origin"); o != "" && !sameOrigin(o, r.Host) {
			writeReply(w, failure(nil, http.StatusForbidden, errInvalidRequest, "This origin may not use the MCP endpoint.", nil))
			return
		}
		if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
			writeReply(w, failure(nil, http.StatusUnsupportedMediaType, errInvalidRequest, "Send the message as application/json.", nil))
			return
		}
		// A client that sends headers and stalls must not hold this goroutine. A
		// connection that cannot set a deadline (a test recorder) has no body to stall.
		_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(s.cfg.BodyTimeout))
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxMessageBytes))
		if err != nil {
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				writeReply(w, failure(nil, http.StatusRequestTimeout, errParse, "The message did not arrive in time.", nil))
				return
			}
			var tooBig *http.MaxBytesError
			if errors.As(err, &tooBig) {
				writeReply(w, failure(nil, http.StatusRequestEntityTooLarge, errInvalidRequest, "The message is larger than 1 MiB.", nil))
				return
			}
			writeReply(w, failure(nil, http.StatusBadRequest, errParse, "The message could not be read.", nil))
			return
		}
		auth := r.Header.Get("Authorization")
		remote := r.RemoteAddr
		if host, _, err := net.SplitHostPort(remote); err == nil {
			remote = host
		}
		c := caller{key: callerKey(auth, remote), header: http.Header{}, host: r.Host, remote: r.RemoteAddr}
		if auth != "" {
			c.header.Set("Authorization", auth)
		}
		h := &headers{}
		h.version, h.hasVersion = r.Header.Get("MCP-Protocol-Version"), r.Header.Get("MCP-Protocol-Version") != ""
		h.method, h.hasMethod = r.Header.Get("Mcp-Method"), r.Header.Get("Mcp-Method") != ""
		if n := r.Header.Get("Mcp-Name"); n != "" {
			h.name, h.hasName = decodeName(n)
		}
		writeReply(w, s.handle(r.Context(), raw, c, h))
	})
}

// loopbackHost says a Host header names this machine.
func loopbackHost(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// sameOrigin says an Origin is this server's own host. On its own it passes a
// rebound name (Origin and Host both evil.example); a server that holds one
// person's credentials is therefore also given LoopbackOnly.
func sameOrigin(origin, host string) bool {
	u, err := url.Parse(origin)
	return err == nil && u.Host != "" && strings.EqualFold(u.Host, host)
}

func writeReply(w http.ResponseWriter, r reply) {
	if r.body == nil {
		w.WriteHeader(r.status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(r.status)
	_, _ = w.Write(r.body)
}
