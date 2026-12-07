package mcp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

func decodeBase64(s string) ([]byte, error) { return base64.StdEncoding.DecodeString(s) }

// toolResult is what a tool call returns, as the structured result and, as text,
// for clients that read only text. The cluster's own text is only ever inside
// Data (or in Error, when the API's message is passed on); the rest is fixed.
type toolResult struct {
	Notice    string          `json:"notice"`
	Tool      string          `json:"tool"`
	Untrusted bool            `json:"untrusted"`
	Status    *int            `json:"status,omitempty"`
	Refused   bool            `json:"refused"`
	Error     string          `json:"error,omitempty"`
	Data      json.RawMessage `json:"data,omitempty"`
}

// answer wraps a tool result as a successful JSON-RPC result. A tool's failure is
// a result with isError, so the model can read the reason and correct itself.
func answer(id json.RawMessage, r toolResult, isError, modern bool) reply {
	r.Notice = dataNotice
	text, _ := json.Marshal(r)
	return success(id, map[string]any{
		"content":           []map[string]any{{"type": "text", "text": string(text)}},
		"structuredContent": r,
		"isError":           isError,
	}, modern)
}

func refusal(id json.RawMessage, name, msg string, modern bool) reply {
	return answer(id, toolResult{Tool: name, Error: msg}, true, modern)
}

func (s *Server) callTool(ctx context.Context, id json.RawMessage, p params, c caller, modern bool) reply {
	t, ok := lookup(p.Name)
	if !ok {
		return failure(id, http.StatusOK, errInvalidParams, "Unknown tool: "+shorten(p.Name), nil)
	}
	if !s.rate.allow(c.key) {
		return refusal(id, t.name, fmt.Sprintf("This caller has made too many calls: at most %d tool calls a minute. Wait a minute and ask again, and ask for more at once with filters rather than many small calls.", s.cfg.CallsPerMinute), modern)
	}
	path, query, err := t.build(p.Arguments)
	if err != nil {
		return refusal(id, t.name, err.Error(), modern)
	}
	release, ok := s.acquire(c.key)
	if !ok {
		return refusal(id, t.name, "VirtLens is busy with tool calls, or you already have as many running as you may. Wait for one to finish and try again.", modern)
	}
	defer release()
	status, body, over := s.read(ctx, c, path, query)
	secrets := credentialsOf(c.header)
	res := toolResult{Tool: t.name, Untrusted: true, Status: &status, Refused: status == http.StatusForbidden}
	switch {
	case over:
		res.Status = nil
		res.Error = fmt.Sprintf("The answer is too large (more than %d bytes) and was not returned. Ask for less: narrow it with filters, fewer columns, a smaller pageSize or a namespace.", s.cfg.MaxResultBytes)
		return answer(id, res, true, modern)
	case status >= 200 && status < 300:
		if !json.Valid(body) {
			res.Error = "VirtLens gave an answer that is not readable data. Nothing is known about it."
			return answer(id, res, true, modern)
		}
		res.Data = json.RawMessage(scrub(body, secrets))
		return answer(id, res, false, modern)
	}
	var e struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(body, &e)
	if e.Error == "" {
		e.Error = fmt.Sprintf("VirtLens answered %d.", status)
	}
	res.Error = shorten500(scrub([]byte(e.Error), secrets))
	return answer(id, res, true, modern)
}

func shorten500(s string) string {
	if r := []rune(s); len(r) > 500 {
		return string(r[:500])
	}
	return s
}

// credentialsOf lists the secret values in the headers a call carried.
func credentialsOf(h http.Header) []string {
	var out []string
	for _, k := range []string{"Authorization", "X-Forwarded-Access-Token"} {
		v := strings.TrimSpace(h.Get(k))
		if scheme, rest, ok := strings.Cut(v, " "); ok && strings.EqualFold(scheme, "Bearer") {
			v = strings.TrimSpace(rest)
		}
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

// scrub removes the caller's credentials from text that is about to be returned,
// as a last guard: nothing in the API is meant to echo one.
func scrub(b []byte, secrets []string) string {
	s := string(b)
	for _, sec := range secrets {
		for _, form := range forms(sec) {
			s = strings.ReplaceAll(s, form, "[redacted]")
		}
	}
	return s
}

// forms lists the ways text carrying secret could come back: as it is, escaped
// for a URL or JSON, or Base64 encoded. The encoded forms are scrubbed only for a
// secret long enough that they cannot be a common word by chance.
func forms(secret string) []string {
	out := []string{secret}
	if len(secret) < 8 {
		return out
	}
	quoted, _ := json.Marshal(secret)
	out = append(out, url.QueryEscape(secret), url.PathEscape(secret), strings.Trim(string(quoted), `"`))
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.URLEncoding, base64.RawStdEncoding, base64.RawURLEncoding} {
		out = append(out, enc.EncodeToString([]byte(secret)))
	}
	return out
}

// read asks the API for one route with the caller's credentials. It only ever
// sends GET. over says the answer was larger than the limit.
func (s *Server) read(ctx context.Context, c caller, path string, query url.Values) (status int, body []byte, over bool) {
	ctx, cancel := context.WithTimeout(ctx, s.cfg.CallTimeout)
	defer cancel()
	target := "http://" + c.host + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return http.StatusInternalServerError, nil, false
	}
	req.Host, req.RemoteAddr = c.host, c.remote
	for _, k := range []string{"Authorization", "X-Forwarded-Access-Token"} {
		if v := c.header.Get(k); v != "" {
			req.Header.Set(k, v)
		}
	}
	w := &capped{header: http.Header{}, limit: s.cfg.MaxResultBytes, status: http.StatusOK}
	s.cfg.API.ServeHTTP(w, req)
	return w.status, w.buf, w.over
}

// capped collects an answer up to a limit and notes when there was more.
type capped struct {
	header http.Header
	status int
	wrote  bool
	buf    []byte
	limit  int
	over   bool
}

func (w *capped) Header() http.Header { return w.header }

func (w *capped) WriteHeader(code int) {
	if !w.wrote {
		w.wrote, w.status = true, code
	}
}

func (w *capped) Write(p []byte) (int, error) {
	w.WriteHeader(http.StatusOK)
	n := len(p)
	if room := w.limit - len(w.buf); n > room {
		w.over = true
		p = p[:max(room, 0)]
	}
	w.buf = append(w.buf, p...)
	return n, nil
}
