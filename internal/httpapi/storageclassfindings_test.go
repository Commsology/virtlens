package httpapi_test

import (
	"encoding/json"
	"sort"
	"strings"
	"testing"
)

type classFindingsResponse struct {
	StorageClass string `json:"storageClass"`
	Findings     []struct {
		ID string `json:"id"`
	} `json:"findings"`
	Notices []string `json:"notices"`
}

func classFindings(t *testing.T, url string) (int, classFindingsResponse, string) {
	t.Helper()
	res := get(t, url, nil)
	b := activityBody(t, res)
	var v classFindingsResponse
	if res.StatusCode == 200 {
		if err := json.Unmarshal(b, &v); err != nil {
			t.Fatalf("%v: %.300s", err, b)
		}
	}
	return res.StatusCode, v, string(b)
}

// A storage class's findings are those about it and those that list it among their related
// objects (ST008 for a pool shared by several classes names each class that way), the same
// rule as for a node.
func TestAStorageClassFindingsAreThoseAboutItOrListingIt(t *testing.T) {
	srv := newDemoServer(t)
	_, all, _ := health(t, srv.URL+"/api/v1/health")
	sawAny := false
	for _, class := range []string{"ocs-storagecluster-ceph-rbd-virtualization", "ocs-storagecluster-cephfs", "ibmc-vpc-block-10iops-tier"} {
		var want []string
		for _, f := range all.Findings {
			about := f.ObjectKind == "StorageClass" && f.Object != nil && *f.Object == class
			for _, r := range f.Related {
				if r.Kind == "StorageClass" && r.Name == class {
					about = true
				}
			}
			if about {
				want = append(want, f.ID)
			}
		}
		code, got, body := classFindings(t, srv.URL+"/api/v1/storageclasses/"+class+"/findings")
		if code != 200 {
			t.Fatalf("%s: %d %s", class, code, body)
		}
		var ids []string
		for _, f := range got.Findings {
			ids = append(ids, f.ID)
		}
		sort.Strings(ids)
		sort.Strings(want)
		if got.StorageClass != class || strings.Join(ids, ",") != strings.Join(want, ",") {
			t.Errorf("%s: findings %v, the Health view has %v for it", class, ids, want)
		}
		if len(got.Notices) == 0 {
			t.Errorf("%s: the response must carry what the checks could not tell", class)
		}
		sawAny = sawAny || len(want) > 0
	}
	if !sawAny {
		t.Log("no demo class has a finding: only the empty-list rule was proven")
	}
}

func TestAStorageClassWithNoFindingsGetsAnEmptyListNotNull(t *testing.T) {
	srv := newDemoServer(t)
	code, got, body := classFindings(t, srv.URL+"/api/v1/storageclasses/ibmc-vpc-block-10iops-tier/findings")
	if code != 200 || len(got.Findings) != 0 || !strings.Contains(body, `"findings":[]`) {
		t.Fatalf("%d %s", code, body)
	}
}

func TestTheFindingsOfAStorageClassThatIsNotThereIs404AndNamesNothing(t *testing.T) {
	srv := newDemoServer(t)
	res := get(t, srv.URL+"/api/v1/storageclasses/nope/findings", nil)
	if res.StatusCode != 404 {
		t.Fatalf("status %d", res.StatusCode)
	}
	if body := activityBody(t, res); !strings.Contains(string(body), "No such storage class.") || strings.Contains(string(body), "nope") {
		t.Errorf("%s", body)
	}
	if res := get(t, srv.URL+"/api/v1/storageclasses/Not_A_Name/findings", nil); res.StatusCode != 404 {
		t.Errorf("a name that is not a Kubernetes name: %d", res.StatusCode)
	}
}

func TestAStorageClassALimitedUserCannotListIsTheSame404AsAMissingOne(t *testing.T) {
	e := newInvEnv(t, nil)
	alice, _ := e.signIn(t, "tok-alice")
	if r := e.do(t, "GET", "/api/v1/storageclasses/any/findings", nil); r.StatusCode != 401 {
		t.Errorf("without a session: %d", r.StatusCode)
	}
	f, m := e.get(t, "/api/v1/storageclasses/class-b/findings", alice), e.get(t, "/api/v1/storageclasses/nothing/findings", alice)
	if f.StatusCode != 404 || m.StatusCode != 404 || withoutRequestID(f.Body) != withoutRequestID(m.Body) || strings.Contains(string(f.Body), "class-b") {
		t.Errorf("a class alice cannot list: %d %s; a missing one: %d %s", f.StatusCode, f.Body, m.StatusCode, m.Body)
	}
}
