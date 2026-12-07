package checkups_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/checkups"
	"sigs.k8s.io/yaml"
)

func names(read bool, n ...string) checkups.Names { return checkups.Names{Read: read, Names: n} }

// teamA is what a user of namespace team-a may read.
func teamA() checkups.Inputs {
	return checkups.Inputs{
		Namespaces:     checkups.Names{Read: true, Names: []string{"team-a"}},
		Nodes:          names(true, "node-1", "node-2", "node-3"),
		StorageClasses: names(true, "ceph-rbd", "local"),
		NADs:           names(true, "team-a/blue", "team-b/other"),
	}
}

func problemsOf(ps []checkups.Problem) string {
	var out []string
	for _, p := range ps {
		out = append(out, p.Field+": "+p.Message)
	}
	return strings.Join(out, " | ")
}

func TestANamespaceIsAKubernetesNameAndNeverASystemOne(t *testing.T) {
	for _, ok := range []string{"a", "team-a", "a-b-1", strings.Repeat("a", 63)} {
		if err := checkups.ValidateNamespace(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "Team", "a_b", "-a", "a-", strings.Repeat("a", 64), "a/b", "a..b", "a b", "a\nb", "a;b", "..", "kube-system", "kube-public", "kube-node-lease", "kube-x",
		"openshift", "openshift-cnv", "openshift-virtualization-os-images", "default"} {
		if err := checkups.ValidateNamespace(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	for _, near := range []string{"kubernetes", "kubevirt-test", "openshifty", "my-openshift-app", "mykube-system"} {
		if err := checkups.ValidateNamespace(near); err != nil {
			t.Errorf("%q is not a system namespace: %v", near, err)
		}
	}
}

func TestANetworkLatencyRequestIsCheckedAgainstWhatTheUserCanRead(t *testing.T) {
	good := checkups.Request{Kind: checkups.NetworkLatency, Namespace: "team-a", NetworkAttachmentDefinition: "blue", SampleDurationSeconds: 10,
		MaxDesiredLatencyMilliseconds: 20, SourceNode: "node-1", TargetNode: "node-2", TimeoutMinutes: 5}
	if _, ps := checkups.NewPlan(good, teamA(), checkups.DefaultImages()); len(ps) != 0 {
		t.Fatalf("a good request: %s", problemsOf(ps))
	}
	for name, tc := range map[string]struct {
		tune func(*checkups.Request, *checkups.Inputs)
		want string
	}{
		"namespace not the user's": {func(r *checkups.Request, _ *checkups.Inputs) { r.Namespace = "team-b" }, "namespace"},
		"system namespace": {func(r *checkups.Request, i *checkups.Inputs) {
			r.Namespace = "kube-system"
			i.Namespaces = checkups.Names{Read: true, All: true}
		}, "namespace"},
		"unknown kind":               {func(r *checkups.Request, _ *checkups.Inputs) { r.Kind = "dpdk" }, "kind"},
		"NAD missing":                {func(r *checkups.Request, _ *checkups.Inputs) { r.NetworkAttachmentDefinition = "" }, "networkAttachmentDefinition"},
		"NAD of another namespace":   {func(r *checkups.Request, _ *checkups.Inputs) { r.NetworkAttachmentDefinition = "other" }, "networkAttachmentDefinition"},
		"NAD not valid name":         {func(r *checkups.Request, _ *checkups.Inputs) { r.NetworkAttachmentDefinition = "blue\n  image: evil" }, "networkAttachmentDefinition"},
		"NADs not readable":          {func(_ *checkups.Request, i *checkups.Inputs) { i.NADs = checkups.Names{Reason: "refused"} }, "networkAttachmentDefinition"},
		"sample too long":            {func(r *checkups.Request, _ *checkups.Inputs) { r.SampleDurationSeconds = 301 }, "sampleDurationSeconds"},
		"sample negative":            {func(r *checkups.Request, _ *checkups.Inputs) { r.SampleDurationSeconds = -1 }, "sampleDurationSeconds"},
		"sample not under timeout":   {func(r *checkups.Request, _ *checkups.Inputs) { r.SampleDurationSeconds = 300; r.TimeoutMinutes = 5 }, "timeoutMinutes"},
		"max latency too big":        {func(r *checkups.Request, _ *checkups.Inputs) { r.MaxDesiredLatencyMilliseconds = 60001 }, "maxDesiredLatencyMilliseconds"},
		"max latency negative":       {func(r *checkups.Request, _ *checkups.Inputs) { r.MaxDesiredLatencyMilliseconds = -5 }, "maxDesiredLatencyMilliseconds"},
		"source alone":               {func(r *checkups.Request, _ *checkups.Inputs) { r.TargetNode = "" }, "targetNode"},
		"target alone":               {func(r *checkups.Request, _ *checkups.Inputs) { r.SourceNode = "" }, "sourceNode"},
		"same node twice":            {func(r *checkups.Request, _ *checkups.Inputs) { r.TargetNode = "node-1" }, "targetNode"},
		"node the user cannot see":   {func(r *checkups.Request, _ *checkups.Inputs) { r.SourceNode = "node-9" }, "sourceNode"},
		"nodes not readable":         {func(_ *checkups.Request, i *checkups.Inputs) { i.Nodes = checkups.Names{Reason: "refused"} }, "sourceNode"},
		"timeout too long":           {func(r *checkups.Request, _ *checkups.Inputs) { r.TimeoutMinutes = 31 }, "timeoutMinutes"},
		"timeout negative":           {func(r *checkups.Request, _ *checkups.Inputs) { r.TimeoutMinutes = -1 }, "timeoutMinutes"},
		"a storage field on latency": {func(r *checkups.Request, _ *checkups.Inputs) { r.StorageClass = "ceph-rbd" }, "storageClass"},
	} {
		r, in := good, teamA()
		tc.tune(&r, &in)
		plan, ps := checkups.NewPlan(r, in, checkups.DefaultImages())
		if plan != nil || !strings.Contains(problemsOf(ps), tc.want+":") {
			t.Errorf("%s: plan %v, problems %q (want one on %s)", name, plan != nil, problemsOf(ps), tc.want)
		}
	}
}

func TestAStorageRequestTakesAReadableStorageClassAndNothingOfTheLatencyCheckup(t *testing.T) {
	good := checkups.Request{Kind: checkups.Storage, Namespace: "team-a", StorageClass: "ceph-rbd", TimeoutMinutes: 15}
	if _, ps := checkups.NewPlan(good, teamA(), checkups.DefaultImages()); len(ps) != 0 {
		t.Fatalf("%s", problemsOf(ps))
	}
	none := checkups.Request{Kind: checkups.Storage, Namespace: "team-a"}
	if p, ps := checkups.NewPlan(none, teamA(), checkups.DefaultImages()); len(ps) != 0 || p.TimeoutMinutes != 10 {
		t.Errorf("the default class and timeout: %s, %+v", problemsOf(ps), p)
	}
	for name, tune := range map[string]func(*checkups.Request, *checkups.Inputs){
		"class unknown": func(r *checkups.Request, _ *checkups.Inputs) { r.StorageClass = "gold" },
		"class injection": func(r *checkups.Request, _ *checkups.Inputs) {
			r.StorageClass = "ceph-rbd\nspec.param.skipTeardown: always"
		},
		"classes not read":    func(_ *checkups.Request, i *checkups.Inputs) { i.StorageClasses = checkups.Names{Reason: "refused"} },
		"timeout too long":    func(r *checkups.Request, _ *checkups.Inputs) { r.TimeoutMinutes = 61 },
		"a latency field":     func(r *checkups.Request, _ *checkups.Inputs) { r.NetworkAttachmentDefinition = "blue" },
		"a latency node":      func(r *checkups.Request, _ *checkups.Inputs) { r.SourceNode = "node-1" },
		"a latency threshold": func(r *checkups.Request, _ *checkups.Inputs) { r.MaxDesiredLatencyMilliseconds = 5 },
	} {
		r, in := good, teamA()
		tune(&r, &in)
		if p, ps := checkups.NewPlan(r, in, checkups.DefaultImages()); p != nil || len(ps) == 0 {
			t.Errorf("%s: accepted", name)
		}
	}
	noClassCheck := teamA()
	noClassCheck.StorageClasses = checkups.Names{Reason: "refused"}
	if _, ps := checkups.NewPlan(none, noClassCheck, checkups.DefaultImages()); len(ps) != 0 {
		t.Errorf("no storage class asked for, so none needs checking: %s", problemsOf(ps))
	}
}

func fullLatency() checkups.Request {
	return checkups.Request{Kind: checkups.NetworkLatency, Namespace: "team-a", NetworkAttachmentDefinition: "blue", SampleDurationSeconds: 10,
		MaxDesiredLatencyMilliseconds: 20, SourceNode: "node-1", TargetNode: "node-2", TimeoutMinutes: 6}
}

func TestTheObjectsAreBuiltFromTheValidatedRequestAndAFixedImageAndNothingElse(t *testing.T) {
	images := checkups.Images{checkups.NetworkLatency: "registry.example/latency:v4.21.0", checkups.Storage: "registry.example/storage@sha256:" + strings.Repeat("a", 64)}
	plan, ps := checkups.NewPlan(fullLatency(), teamA(), images)
	if len(ps) != 0 {
		t.Fatal(problemsOf(ps))
	}
	cm, job := plan.Build("0123456789")
	raw, _ := json.Marshal(cm)
	var c struct {
		Metadata struct {
			Name, Namespace string
			Labels          map[string]string
			Annotations     map[string]string
		}
		Data map[string]string
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	if c.Metadata.Name != "virtlens-latency-0123456789" || c.Metadata.Namespace != "team-a" {
		t.Errorf("%+v", c.Metadata)
	}
	for k, v := range map[string]string{"kiagnose/checkup-type": "kubevirt-vm-latency", "app.kubernetes.io/managed-by": "virtlens-checkup", "virtlens.io/checkup-run": "0123456789"} {
		if c.Metadata.Labels[k] != v {
			t.Errorf("label %s = %q", k, c.Metadata.Labels[k])
		}
	}
	if len(c.Metadata.Labels) != 3 || c.Metadata.Annotations["virtlens.io/checkup-image"] != "registry.example/latency:v4.21.0" {
		t.Errorf("labels %v annotations %v", c.Metadata.Labels, c.Metadata.Annotations)
	}
	want := map[string]string{
		"spec.timeout": "6m", "spec.param.networkAttachmentDefinitionNamespace": "team-a", "spec.param.networkAttachmentDefinitionName": "blue",
		"spec.param.sampleDurationSeconds": "10", "spec.param.maxDesiredLatencyMilliseconds": "20", "spec.param.sourceNode": "node-1", "spec.param.targetNode": "node-2",
	}
	if fmt.Sprint(c.Data) != fmt.Sprint(want) {
		t.Errorf("data %v, want %v", c.Data, want)
	}

	jraw, _ := json.Marshal(job)
	var j struct {
		Metadata struct {
			Name, Namespace string
			Labels          map[string]string
		}
		Spec struct {
			BackoffLimit            int
			TTLSecondsAfterFinished int64 `json:"ttlSecondsAfterFinished"`
			ActiveDeadlineSeconds   int64 `json:"activeDeadlineSeconds"`
			Template                struct {
				Spec struct {
					ServiceAccountName string
					RestartPolicy      string
					Volumes            []any
					HostNetwork        bool
					Containers         []map[string]any
				}
			}
		}
	}
	if err := json.Unmarshal(jraw, &j); err != nil {
		t.Fatal(err)
	}
	s := j.Spec
	if j.Metadata.Name != c.Metadata.Name || j.Metadata.Namespace != "team-a" || j.Metadata.Labels["virtlens.io/checkup-run"] != "0123456789" || j.Metadata.Labels["kiagnose/checkup-type"] != "kubevirt-vm-latency" || len(j.Metadata.Labels) != 3 {
		t.Errorf("job metadata %+v", j.Metadata)
	}
	if s.BackoffLimit != 0 || s.TTLSecondsAfterFinished != 86400 || s.ActiveDeadlineSeconds != 6*60+300 {
		t.Errorf("backoff %d ttl %d deadline %d", s.BackoffLimit, s.TTLSecondsAfterFinished, s.ActiveDeadlineSeconds)
	}
	if s.Template.Spec.ServiceAccountName != "vm-latency-checkup-sa" || s.Template.Spec.RestartPolicy != "Never" || len(s.Template.Spec.Volumes) != 0 || s.Template.Spec.HostNetwork {
		t.Errorf("pod spec %+v", s.Template.Spec)
	}
	if len(s.Template.Spec.Containers) != 1 {
		t.Fatalf("containers %v", s.Template.Spec.Containers)
	}
	c0 := s.Template.Spec.Containers[0]
	if c0["image"] != "registry.example/latency:v4.21.0" || c0["command"] != nil || c0["args"] != nil {
		t.Errorf("container %v", c0)
	}
	sc, _ := json.Marshal(c0["securityContext"])
	if string(sc) != `{"allowPrivilegeEscalation":false,"capabilities":{"drop":["ALL"]},"runAsNonRoot":true,"seccompProfile":{"type":"RuntimeDefault"}}` {
		t.Errorf("securityContext %s", sc)
	}
	env, _ := json.Marshal(c0["env"])
	if string(env) != `[{"name":"CONFIGMAP_NAMESPACE","value":"team-a"},{"name":"CONFIGMAP_NAME","value":"virtlens-latency-0123456789"},{"name":"POD_UID","valueFrom":{"fieldRef":{"fieldPath":"metadata.uid"}}}]` {
		t.Errorf("env %s", env)
	}

	storage, _ := checkups.NewPlan(checkups.Request{Kind: checkups.Storage, Namespace: "team-a", StorageClass: "ceph-rbd", TimeoutMinutes: 12}, teamA(), images)
	scm, sjob := storage.Build("abcdef0123")
	sdata, _ := json.Marshal(scm["data"])
	if string(sdata) != `{"spec.param.storageClass":"ceph-rbd","spec.timeout":"12m"}` {
		t.Errorf("storage data %s", sdata)
	}
	sj, _ := json.Marshal(sjob)
	if !strings.Contains(string(sj), `"image":"registry.example/storage@sha256:`) || !strings.Contains(string(sj), `"serviceAccountName":"storage-checkup-sa"`) || !strings.Contains(string(sj), `"name":"virtlens-storage-abcdef0123"`) {
		t.Errorf("storage job %s", sj)
	}
}

// A request holds no image, command or environment: whatever it holds, the Job's image is the configured one.
func TestNoRequestCanChangeTheImageTheCommandOrTheEnvironmentOfTheJob(t *testing.T) {
	images := checkups.DefaultImages()
	for _, evil := range []string{"x\"\n  image: evil", "$(IMAGE)", "{{.image}}", "a b", "blue; rm -rf /", "../../etc", "blue,other", "BLUE"} {
		r := fullLatency()
		r.NetworkAttachmentDefinition = evil
		if p, _ := checkups.NewPlan(r, teamA(), images); p != nil {
			t.Errorf("a NAD named %q was accepted", evil)
		}
		r = fullLatency()
		r.SourceNode = evil
		if p, _ := checkups.NewPlan(r, teamA(), images); p != nil {
			t.Errorf("a node named %q was accepted", evil)
		}
	}
	for _, kind := range []checkups.Kind{checkups.NetworkLatency, checkups.Storage} {
		req := checkups.Request{Kind: kind, Namespace: "team-a", NetworkAttachmentDefinition: "blue"}
		if kind == checkups.Storage {
			req.NetworkAttachmentDefinition = ""
		}
		plan, ps := checkups.NewPlan(req, teamA(), images)
		if plan == nil {
			t.Fatal(problemsOf(ps))
		}
		_, job := plan.Build("0123456789")
		raw, _ := json.Marshal(job)
		if !strings.Contains(string(raw), `"image":"`+images[kind]+`"`) {
			t.Errorf("%s: %s", kind, raw)
		}
	}
}

func TestTheDefaultImagesAreValidAndAnImageThatIsNotAReferenceIsRefused(t *testing.T) {
	if err := checkups.DefaultImages().Validate(); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []checkups.Kind{checkups.NetworkLatency, checkups.Storage} {
		if checkups.DefaultImages()[kind] == "" {
			t.Errorf("no default image for %s", kind)
		}
	}
	for _, bad := range []string{"", "no-tag-or-digest", "registry.example/x:", "registry.example/x:tag with space", "http://registry.example/x:1", "registry.example/x:1;rm", "registry.example/x:1\nimage: y",
		"registry.example/x@sha256:short", "-registry/x:1", "registry.example/x:1 --privileged", "UPPER/x:1"} {
		imgs := checkups.DefaultImages()
		imgs[checkups.Storage] = bad
		if err := imgs.Validate(); err == nil {
			t.Errorf("%q was accepted as an image", bad)
		}
	}
	missing := checkups.DefaultImages()
	delete(missing, checkups.NetworkLatency)
	if err := missing.Validate(); err == nil {
		t.Error("a missing image was accepted")
	}
}

func TestThePermissionsAreServiceAccountRoleAndRoleBindingObjectsOnlyAndNameTheNamespace(t *testing.T) {
	for _, kind := range []checkups.Kind{checkups.NetworkLatency, checkups.Storage} {
		text := checkups.PermissionsYAML(kind, "team-a")
		n := 0
		for _, doc := range strings.Split(text, "\n---\n") {
			if strings.TrimSpace(strings.Trim(doc, "-\n")) == "" {
				continue
			}
			var o struct {
				Kind     string
				Metadata struct{ Name, Namespace string }
			}
			if err := yaml.Unmarshal([]byte(doc), &o); err != nil {
				t.Fatalf("%s: %v\n%s", kind, err, doc)
			}
			if o.Kind != "ServiceAccount" && o.Kind != "Role" && o.Kind != "RoleBinding" || o.Metadata.Namespace != "team-a" || o.Metadata.Name == "" {
				t.Errorf("%s: %+v", kind, o)
			}
			n++
		}
		want := map[checkups.Kind]int{checkups.NetworkLatency: 5, checkups.Storage: 3}[kind]
		if n != want {
			t.Errorf("%s: %d objects, want %d", kind, n, want)
		}
	}
	if !strings.Contains(checkups.PermissionsYAML(checkups.Storage, "team-a"), "cluster-reader") {
		t.Errorf("the storage checkup's cluster-reader binding, which only an administrator can make, is not named")
	}
}

func TestAListOfNamesThatCouldNotBeReadIsNotTakenForOneThatHoldsTheName(t *testing.T) {
	in := teamA()
	in.Namespaces = checkups.Names{Reason: "no inventory was read"}
	if p, ps := checkups.NewPlan(fullLatency(), in, checkups.DefaultImages()); p != nil || !strings.Contains(problemsOf(ps), "namespace:") {
		t.Errorf("namespaces not read: %v %s", p != nil, problemsOf(ps))
	}
}

// The names a caller may use come from the cluster, but a name is checked as a Kubernetes name as well, so a list that
// held anything else could not carry it into the objects.
func TestAnAllowedNameThatIsNotAKubernetesNameIsStillRefused(t *testing.T) {
	const evil = "blue\n  image: evil"
	in := teamA()
	in.NADs = names(true, "team-a/"+evil)
	in.Nodes = names(true, "node-1", evil)
	in.StorageClasses = names(true, evil)
	r := fullLatency()
	r.NetworkAttachmentDefinition = evil
	if p, _ := checkups.NewPlan(r, in, checkups.DefaultImages()); p != nil {
		t.Error("a network attachment definition that is not a name was accepted")
	}
	r = fullLatency()
	r.TargetNode = evil
	if p, _ := checkups.NewPlan(r, in, checkups.DefaultImages()); p != nil {
		t.Error("a node that is not a name was accepted")
	}
	if p, _ := checkups.NewPlan(checkups.Request{Kind: checkups.Storage, Namespace: "team-a", StorageClass: evil}, in, checkups.DefaultImages()); p != nil {
		t.Error("a storage class that is not a name was accepted")
	}
}
