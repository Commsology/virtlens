package auditlog

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/neil1taylor/virtlens/internal/platformns"
)

// Entry is one request the API server answered, from an audit line.
type Entry struct {
	At time.Time
	// ID is the audit ID: it finds the record in the log store even after the object is gone.
	ID                                string
	Verb, Resource, Subresource, Name string
	Namespace                         string
	// User is who the request is credited to: the user the request was made on behalf
	// of when it was impersonated, otherwise the account that made it.
	User string
	// ActedThrough is the account that made the request when it was made on behalf of User.
	ActedThrough string
	// Cluster says the request was made by a platform service account (the cluster itself).
	Cluster bool
	// Client is Browser, Command line, Other program or Not recorded. The user agent itself is not kept.
	Client  string
	Code    int
	Message string
}

type rawLine struct {
	AuditID string `json:"auditID"`
	Verb    string `json:"verb"`
	User    struct {
		Username string `json:"username"`
	} `json:"user"`
	Impersonated *struct {
		Username string `json:"username"`
	} `json:"impersonatedUser"`
	UserAgent string `json:"userAgent"`
	ObjectRef struct {
		Resource, Subresource, Name, Namespace string
	} `json:"objectRef"`
	Received string `json:"requestReceivedTimestamp"`
	Status   struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"responseStatus"`
}

// ParseLine reads one audit line. at is the log store's own time for it, used when the
// line holds none. A line that is not an audit event about an object is skipped.
func ParseLine(line string, at time.Time) (Entry, bool) {
	var r rawLine
	if json.Unmarshal([]byte(line), &r) != nil || r.Verb == "" || r.ObjectRef.Resource == "" || r.User.Username == "" {
		return Entry{}, false
	}
	e := Entry{At: at, ID: r.AuditID, Verb: r.Verb, Resource: r.ObjectRef.Resource, Subresource: r.ObjectRef.Subresource, Name: r.ObjectRef.Name,
		Namespace: r.ObjectRef.Namespace, User: r.User.Username, Client: clientType(r.UserAgent), Code: r.Status.Code, Message: r.Status.Message}
	if t, err := time.Parse(time.RFC3339Nano, r.Received); err == nil {
		e.At = t
	}
	if r.Impersonated != nil && r.Impersonated.Username != "" {
		e.User, e.ActedThrough = r.Impersonated.Username, r.User.Username
	} else {
		e.Cluster = platformAccount(r.User.Username)
	}
	return e, true
}

// platformAccount is a service account of a platform namespace, by its exact name.
func platformAccount(user string) bool {
	rest, ok := strings.CutPrefix(user, "system:serviceaccount:")
	if !ok {
		return false
	}
	ns, _, ok := strings.Cut(rest, ":")
	return ok && platformns.Is(ns)
}

func clientType(agent string) string {
	a := strings.ToLower(agent)
	switch {
	case a == "":
		return "Not recorded"
	case strings.HasPrefix(a, "mozilla/"):
		return "Browser"
	case strings.HasPrefix(a, "oc/"), strings.HasPrefix(a, "kubectl/"), strings.HasPrefix(a, "virtctl/"):
		return "Command line"
	}
	return "Other program"
}
