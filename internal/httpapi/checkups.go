package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/neil1taylor/virtlens/internal/checkups"
	"github.com/neil1taylor/virtlens/internal/session"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// The checkup routes exist only when the server is started with --enable-checkups (spec D11), and only with a collector
// and a signed-in user: they are the one place VirtLens writes to a cluster. Without the flag none is registered, so
// the method gate answers 405 to a POST and nothing can reach the runner.
const (
	checkupPreflightPath = "/api/v1/checkups/preflight"
	checkupRunPath       = "/api/v1/checkups/run"
	checkupDeletePath    = "/api/v1/checkups/delete"

	maxCheckupBody       = 8 << 10
	checkupCallTimeout   = 60 * time.Second
	preflightsPerMinute  = 30
	checkupCSRFRefusal   = "The request was refused. Reload the page and try again."
	checkupNoCredentials = "Your session has ended. Sign in again."
)

var checkupPosts = []string{checkupPreflightPath, checkupRunPath, checkupDeletePath}

func newCheckupAPI(runner *checkups.Runner, now func() time.Time, inputs func(*http.Request) (*snapshot.Snapshot, error), failed func(http.ResponseWriter, *http.Request, error)) *checkupAPI {
	return &checkupAPI{runner: runner, confirm: checkups.NewConfirmations(now), inputs: inputs, failed: failed, limit: newLimiter(preflightsPerMinute, now)}
}

type checkupAPI struct {
	runner  *checkups.Runner
	confirm *checkups.Confirmations
	inputs  func(*http.Request) (*snapshot.Snapshot, error)
	failed  func(http.ResponseWriter, *http.Request, error)
	limit   *limiter
}

// sessionCSRFOK checks the CSRF token on a request that changes state. A request authenticated by a bearer token in a
// pod cannot be forged from another site, so it needs none.
func sessionCSRFOK(r *http.Request, sess *session.Session) bool {
	return !csrfNeeded(r) || sess.CSRFToken != "" && equal(sess.CSRFToken, r.Header.Get(csrfHeader))
}

// readBody decodes a small JSON body that holds exactly the fields of v and nothing else, and answers the request
// itself when it cannot.
func readBody(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxCheckupBody)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	err := dec.Decode(v)
	if err == nil {
		if _, more := dec.Token(); !errors.Is(more, io.EOF) {
			err = errors.New("more than one value")
		}
	}
	var tooBig *http.MaxBytesError
	switch {
	case err == nil:
		return true
	case errors.As(err, &tooBig):
		writeError(w, http.StatusRequestEntityTooLarge, "The request is too large.")
	default:
		writeError(w, http.StatusBadRequest, "The request was not understood: it must be a JSON object with only the fields of the checkup form.")
	}
	return false
}

type checkupProblemJSON struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func writeProblems(w http.ResponseWriter, ps []checkups.Problem) {
	out := make([]checkupProblemJSON, len(ps))
	for i, p := range ps {
		out[i] = checkupProblemJSON{p.Field, p.Message}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusUnprocessableEntity)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": "The request cannot run as it stands.", "problems": out, "requestId": requestID(w)})
}

var refusalStatus = map[checkups.Code]int{
	checkups.CodePermissions: http.StatusPreconditionFailed, checkups.CodeBusy: http.StatusConflict, checkups.CodeLimit: http.StatusTooManyRequests,
	checkups.CodeForbidden: http.StatusForbidden, checkups.CodeNotFound: http.StatusNotFound, checkups.CodeRunning: http.StatusConflict,
	checkups.CodeFailed: http.StatusBadGateway, checkups.CodeInvalid: http.StatusBadRequest,
}

// writeRefusal answers with what the runner refused and why; any other error is a failure to reach the cluster.
func writeRefusal(w http.ResponseWriter, err error) {
	var ref *checkups.Refusal
	if !errors.As(err, &ref) {
		writeError(w, http.StatusBadGateway, "VirtLens could not reach the cluster. Nothing was changed. Try again in a moment.")
		return
	}
	status := refusalStatus[ref.Code]
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	out := map[string]string{"error": ref.Message, "code": string(ref.Code), "requestId": requestID(w)}
	if ref.YAML != "" {
		out["yaml"] = ref.YAML
	}
	_ = json.NewEncoder(w).Encode(out)
}

// inputsOf is what the caller may choose from, with the administrator's allow-list of namespaces on it.
func (c *checkupAPI) inputsOf(snap *snapshot.Snapshot) checkups.Inputs {
	in := checkups.InputsFrom(snap)
	in.Allowed = c.runner.Namespaces()
	return in
}

type checkupBody struct {
	checkups.Request
	ConfirmNamespace string `json:"confirmNamespace"`
	ConfirmToken     string `json:"confirmToken"`
}

type deleteBody struct {
	Namespace string `json:"namespace"`
	RunID     string `json:"runId"`
}

// entry makes the three handlers share what they check first: the session, the CSRF token and the credentials.
func (c *checkupAPI) entry(next func(w http.ResponseWriter, r *http.Request, sess *session.Session)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess := sessionOf(r)
		if !sessionCSRFOK(r, sess) {
			writeError(w, http.StatusForbidden, checkupCSRFRefusal)
			return
		}
		next(w, r, sess)
	}
}

func (c *checkupAPI) preflight(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	if !c.limit.allow(sess.User.Name + "|" + sess.Cluster) {
		w.Header().Set("Retry-After", "60")
		writeError(w, http.StatusTooManyRequests, "Too many checks of a checkup in a minute. Wait a minute and try again.")
		return
	}
	var req checkups.Request
	if !readBody(w, r, &req) {
		return
	}
	snap, err := c.inputs(r)
	if err != nil {
		c.failed(w, r, err)
		return
	}
	plan, problems := checkups.NewPlan(req, c.inputsOf(snap), c.runner.Images())
	if plan == nil {
		writeProblems(w, problems)
		return
	}
	cfg, ok := sess.Credentials()
	if !ok {
		writeError(w, http.StatusUnauthorized, checkupNoCredentials)
		return
	}
	defer session.Wipe(cfg)
	ctx, cancel := context.WithTimeout(r.Context(), checkupCallTimeout)
	defer cancel()
	perms, err := c.runner.Permissions(ctx, cfg, plan.Kind, plan.Namespace)
	if err != nil {
		writeRefusal(w, err)
		return
	}
	type objectJSON struct {
		Kind    string `json:"kind"`
		Name    string `json:"name"`
		Purpose string `json:"purpose"`
	}
	var objects []objectJSON
	for _, o := range plan.Objects() {
		objects = append(objects, objectJSON{o.Kind, o.Name, o.Purpose})
	}
	writeJSON(w, map[string]any{
		"plan": map[string]any{
			"kind": string(plan.Kind), "title": plan.Title, "namespace": plan.Namespace, "image": plan.Image, "timeoutMinutes": plan.TimeoutMinutes,
			"serviceAccount": plan.ServiceAccount(), "objects": objects, "notes": plan.Notes(),
		},
		"permissions":      perms,
		"confirmNamespace": plan.Namespace,
		"confirmToken":     c.confirm.Issue(sess.User.Name, sess.Cluster, plan.Request),
	})
}

func (c *checkupAPI) run(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var body checkupBody
	if !readBody(w, r, &body) {
		return
	}
	if body.ConfirmNamespace != body.Namespace || body.Namespace == "" {
		writeError(w, http.StatusBadRequest, "Type the name of the namespace, "+body.Namespace+", exactly, to confirm.")
		return
	}
	snap, err := c.inputs(r)
	if err != nil {
		c.failed(w, r, err)
		return
	}
	plan, problems := checkups.NewPlan(body.Request, c.inputsOf(snap), c.runner.Images())
	if plan == nil {
		writeProblems(w, problems)
		return
	}
	if err := c.confirm.Redeem(body.ConfirmToken, sess.User.Name, sess.Cluster, plan.Request); err != nil {
		writeError(w, http.StatusForbidden, err.Error())
		return
	}
	cfg, ok := sess.Credentials()
	if !ok {
		writeError(w, http.StatusUnauthorized, checkupNoCredentials)
		return
	}
	defer session.Wipe(cfg)
	ctx, cancel := context.WithTimeout(r.Context(), checkupCallTimeout)
	defer cancel()
	started, err := c.runner.Start(ctx, cfg, sess.User.Name, plan)
	if err != nil {
		writeRefusal(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"runId": started.RunID, "namespace": started.Namespace, "configMap": started.ConfigMap, "job": started.Job, "image": started.Image,
	})
}

func (c *checkupAPI) delete(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var body deleteBody
	if !readBody(w, r, &body) {
		return
	}
	cfg, ok := sess.Credentials()
	if !ok {
		writeError(w, http.StatusUnauthorized, checkupNoCredentials)
		return
	}
	defer session.Wipe(cfg)
	ctx, cancel := context.WithTimeout(r.Context(), checkupCallTimeout)
	defer cancel()
	deleted, err := c.runner.Delete(ctx, cfg, sess.User.Name, body.Namespace, body.RunID)
	if err != nil {
		writeRefusal(w, err)
		return
	}
	writeJSON(w, map[string]any{"deleted": deleted.Objects})
}
