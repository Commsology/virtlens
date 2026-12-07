package httpapi

import (
	"net/http"

	"github.com/neil1taylor/virtlens/internal/mcp"
)

// mcpPath is the streamable HTTP endpoint of the MCP server: POST only.
const mcpPath = "/mcp"

// mcpEndpoint puts the MCP server behind the same sign-in as the rest of the API.
// Every tool call is a read of this server's own GET routes, made with the
// Authorization header the client sent, so a tool sees what that user may see.
//
//   - Demo mode has no sign-in and nothing private.
//   - Single-user mode (--kubeconfig) answers on loopback only, as the whole server does.
//   - In a pod the endpoint takes only Authorization: Bearer. The proxy's header
//     arrives with a browser's cookie, which another site can make a browser send,
//     and this endpoint answers POSTs.
//   - With a sign-in page the session is a cookie, which an MCP client does not
//     have and a web page could be made to send: the endpoint is refused.
func (a *authn) mcpEndpoint(h http.Handler) http.Handler {
	if a == nil {
		return h
	}
	switch {
	case a.auth.Single != nil:
		return a.guard(h.ServeHTTP)
	case a.auth.InCluster != nil:
		return a.guard(func(w http.ResponseWriter, r *http.Request) {
			if src, _ := r.Context().Value(sourceKey{}).(credentialSource); src != fromBearer {
				writeError(w, http.StatusForbidden, "The MCP endpoint takes only an Authorization: Bearer header with your own token.")
				return
			}
			h.ServeHTTP(w, r)
		})
	}
	if a.m != nil {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			writeError(w, http.StatusForbidden, "The MCP endpoint is not offered by a server of several clusters: a tool call would not say which cluster it is about. Use the virtlens mcp command, one cluster at a time.")
		})
	}
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusForbidden, "The MCP endpoint is not offered when people sign in on a page (--login). Run VirtLens with --in-cluster and send a bearer token, or use the virtlens mcp command on your own machine.")
	})
}

// newMCP builds the endpoint. With a kubeconfig's own credentials (single-user
// mode) it answers only on a loopback host name, in the server itself as well as
// in the whole server's own host check, so that neither is the only defence.
func newMCP(a *authn, api http.Handler, version string) http.Handler {
	return mcp.New(mcp.Config{API: api, Version: version, LoopbackOnly: a != nil && a.auth.Single != nil}).HTTPHandler()
}
