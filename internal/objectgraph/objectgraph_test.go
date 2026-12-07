package objectgraph

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"k8s.io/client-go/rest"
)

// graphJSON is the shape KubeVirt's source gives ObjectGraphNode (types.go, main
// branch: objectReference with apiGroup, kind, name and namespace; labels;
// optional; children). Not seen on a cluster.
const graphJSON = `{
 "objectReference":{"apiGroup":"kubevirt.io","kind":"VirtualMachine","name":"web-01","namespace":"prod"},
 "labels":{"kubevirt.io/dependency-type":"Compute"},
 "children":[
  {"objectReference":{"apiGroup":"kubevirt.io","kind":"VirtualMachineInstance","name":"web-01","namespace":"prod"},
   "children":[{"objectReference":{"kind":"Pod","name":"virt-launcher-web-01-abcde","namespace":"prod"}}]},
  {"objectReference":{"apiGroup":"instancetype.kubevirt.io","kind":"VirtualMachineClusterInstancetype","name":"u1.medium"},"optional":true},
  {"objectReference":{"apiGroup":"k8s.cni.cncf.io","kind":"NetworkAttachmentDefinition","name":"vlan-10","namespace":"prod"},"optional":true}
 ]}`

func TestAGraphIsParsedAsATreeOfObjectReferences(t *testing.T) {
	root, err := Parse([]byte(graphJSON))
	if err != nil {
		t.Fatal(err)
	}
	if root.Kind != "VirtualMachine" || root.Group != "kubevirt.io" || root.Namespace != "prod" || root.Name != "web-01" || root.Optional {
		t.Fatalf("root = %+v", root)
	}
	if len(root.Children) != 3 {
		t.Fatalf("children = %+v", root.Children)
	}
	vmi := root.Children[0]
	if vmi.Kind != "VirtualMachineInstance" || len(vmi.Children) != 1 || vmi.Children[0].Kind != "Pod" || vmi.Children[0].Group != "" {
		t.Errorf("vmi = %+v", vmi)
	}
	it := root.Children[1]
	if it.Kind != "VirtualMachineClusterInstancetype" || it.Namespace != "" || !it.Optional {
		t.Errorf("cluster instance type = %+v", it)
	}
}

func TestAnAnswerThatIsNotAGraphIsAnErrorNotAnEmptyGraph(t *testing.T) {
	for name, raw := range map[string]string{
		"not json":      `<html>`,
		"no reference":  `{"children":[]}`,
		"no kind":       `{"objectReference":{"name":"a"}}`,
		"no name":       `{"objectReference":{"kind":"VirtualMachine"}}`,
		"a bad child":   `{"objectReference":{"kind":"VirtualMachine","name":"a"},"children":[{"objectReference":{"kind":"Pod"}}]}`,
		"empty answer":  ``,
		"null":          `null`,
		"an array":      `[]`,
		"children type": `{"objectReference":{"kind":"VirtualMachine","name":"a"},"children":{}}`,
	} {
		if root, err := Parse([]byte(raw)); err == nil {
			t.Errorf("%s: read as %+v", name, root)
		}
	}
}

type seen struct {
	method, path, token string
}

func serve(t *testing.T, code int, body string) (*rest.Config, func() []seen) {
	t.Helper()
	var mu sync.Mutex
	var calls []seen
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls = append(calls, seen{r.Method, r.URL.Path, strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")})
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return &rest.Config{Host: srv.URL, BearerToken: "tok-alice"}, func() []seen {
		mu.Lock()
		defer mu.Unlock()
		return append([]seen(nil), calls...)
	}
}

func status(code int, reason, msg string) string {
	b, _ := json.Marshal(map[string]any{"kind": "Status", "apiVersion": "v1", "status": "Failure", "message": msg, "reason": reason, "code": code})
	return string(b)
}

func TestTheReadIsOneGetOfTheVMsObjectGraphWithTheCallersToken(t *testing.T) {
	cfg, calls := serve(t, 200, graphJSON)
	res, err := Reader{}.Read(context.Background(), cfg, "prod", "web-01")
	if err != nil {
		t.Fatal(err)
	}
	if res.State != OK || res.Root == nil || res.Root.Name != "web-01" {
		t.Fatalf("result = %+v", res)
	}
	if string(res.Raw) == "" {
		t.Error("the answer was not kept for a capture")
	}
	got := calls()
	if len(got) != 1 || got[0].method != "GET" || got[0].token != "tok-alice" ||
		got[0].path != "/apis/subresources.kubevirt.io/v1/namespaces/prod/virtualmachines/web-01/objectgraph" {
		t.Fatalf("calls = %+v", got)
	}
}

func TestEachWayTheClusterAnswersIsAStateWithTheClustersOwnReason(t *testing.T) {
	gate := "ObjectGraph feature gate not enabled: Unable to return object graph."
	for _, c := range []struct {
		name   string
		code   int
		body   string
		state  State
		reason string
	}{
		{"gate off (seen on the lab, OpenShift Virtualization 4.21)", 400, status(400, "BadRequest", gate), Off, "feature gate"},
		{"an API that is not served", 404, status(404, "NotFound", "the server could not find the requested resource"), Absent, "could not find"},
		{"no right", 403, status(403, "Forbidden", `User "alice" cannot get resource "virtualmachines/objectgraph"`), Refused, "virtualmachines/objectgraph"},
		{"not signed in", 401, status(401, "Unauthorized", "Unauthorized"), Refused, "virtualmachines/objectgraph"},
		{"another bad request", 400, status(400, "BadRequest", "bad options"), Failed, "bad options"},
		{"the cluster failed", 500, status(500, "InternalError", "could not build"), Failed, "could not build"},
		{"an answer that is not a graph", 200, `{"hello":"world"}`, Failed, "could not read"},
	} {
		cfg, _ := serve(t, c.code, c.body)
		res, err := Reader{}.Read(context.Background(), cfg, "prod", "web-01")
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if res.State != c.state || !strings.Contains(res.Reason, c.reason) || res.Root != nil {
			t.Errorf("%s: %+v", c.name, res)
		}
	}
}

func TestANameThatIsNotAKubernetesNameNeverReachesAPath(t *testing.T) {
	cfg, calls := serve(t, 200, graphJSON)
	for _, c := range [][2]string{{"../x", "web"}, {"prod", "a/b"}, {"prod", ""}, {"", "web"}, {"Prod", "web"}, {"prod", "web?x=1"}} {
		if _, err := (Reader{}).Read(context.Background(), cfg, c[0], c[1]); err == nil {
			t.Errorf("%q %q was read", c[0], c[1])
		}
	}
	if n := len(calls()); n != 0 {
		t.Fatalf("%d calls were made", n)
	}
}

func TestRecordedAnswersAreReadByVM(t *testing.T) {
	set := FromRecorded(map[string]json.RawMessage{
		"prod/web-01/objectgraph": json.RawMessage(graphJSON),
		"prod/web-02/objectgraph": json.RawMessage(`{"nope":1}`),
		"prod/web-01/guestosinfo": json.RawMessage(`{}`),
	})
	if r := set.Of("prod", "web-01"); r == nil || r.State != OK || r.Root == nil {
		t.Errorf("web-01 = %+v", r)
	}
	if r := set.Of("prod", "web-02"); r == nil || r.State != Failed || !strings.Contains(r.Reason, "could not read") {
		t.Errorf("web-02 = %+v", r)
	}
	if r := set.Of("prod", "web-03"); r != nil {
		t.Errorf("web-03 = %+v, want not read", r)
	}
	var none *Set
	if none.Of("prod", "web-01") != nil {
		t.Error("a nil set knows a VM")
	}
}

func TestAnEmptyApiGroupAndNamespaceAreReadAsNoneJustAsMissingOnesAre(t *testing.T) {
	// KubeVirt writes apiGroup "" for a core object and namespace "" for a cluster-wide one (a Go string, not a pointer, in the answer).
	root, err := Parse([]byte(`{"objectReference":{"apiGroup":"kubevirt.io","kind":"VirtualMachine","name":"a","namespace":"ns"},
	 "children":[{"objectReference":{"apiGroup":"","kind":"Pod","name":"p","namespace":"ns"}},
	             {"objectReference":{"apiGroup":"instancetype.kubevirt.io","kind":"VirtualMachineClusterInstancetype","name":"u1","namespace":""},"optional":true}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if p := root.Children[0]; p.Group != "" || p.Namespace != "ns" {
		t.Errorf("pod %+v", p)
	}
	if it := root.Children[1]; it.Namespace != "" || !it.Optional || it.Group != "instancetype.kubevirt.io" {
		t.Errorf("instance type %+v", it)
	}
}

func TestAnExpiredTokenIsNotSaidToBeALackOfRights(t *testing.T) {
	cfg, _ := serve(t, 401, status(401, "Unauthorized", "Unauthorized"))
	res, err := Reader{}.Read(context.Background(), cfg, "prod", "web-01")
	if err != nil {
		t.Fatal(err)
	}
	if res.State != Refused || strings.Contains(res.Reason, "rights do not allow") || !strings.Contains(res.Reason, "expired") {
		t.Errorf("result %+v", res)
	}
	cfg, _ = serve(t, 403, status(403, "Forbidden", "no"))
	res, _ = Reader{}.Read(context.Background(), cfg, "prod", "web-01")
	if !strings.Contains(res.Reason, "rights do not allow") {
		t.Errorf("403 result %+v", res)
	}
}
