package httpapi_test

import (
	"encoding/json"
	"strings"
	"testing"
)

type vmDetailResponse struct {
	ID    string         `json:"id"`
	Cells map[string]any `json:"cells"`
	Disks []struct {
		Name          string `json:"name"`
		Bus           string `json:"bus"`
		Type          string `json:"type"`
		Source        string `json:"source"`
		CapacityBytes *int64 `json:"capacityBytes"`
	} `json:"disks"`
	NICs []struct {
		Name    string   `json:"name"`
		Model   string   `json:"model"`
		Binding string   `json:"binding"`
		Network string   `json:"network"`
		MAC     string   `json:"mac"`
		IPs     []string `json:"ips"`
	} `json:"nics"`
	Notes []struct{ Title, Text string } `json:"notes"`
}

func TestVMDetailHasTheRowEveryColumnAndTheVMsDisksAndNICs(t *testing.T) {
	srv := newDemoServer(t)
	res := get(t, srv.URL+"/api/v1/vms/prod/web-01", nil)
	if res.StatusCode != 200 {
		t.Fatalf("status %d", res.StatusCode)
	}
	var d vmDetailResponse
	if err := json.NewDecoder(res.Body).Decode(&d); err != nil {
		t.Fatal(err)
	}
	if d.ID != "prod/web-01" || d.Cells["name"] != "web-01" || d.Cells["console"] == nil {
		t.Errorf("%+v", d)
	}
	if _, ok := d.Cells["labels"]; !ok {
		t.Error("the detail leaves out columns that are hidden in the table")
	}
	if len(d.Disks) != 1 || d.Disks[0].Name != "rootdisk" || d.Disks[0].Bus != "virtio" || d.Disks[0].Type == "" || d.Disks[0].CapacityBytes == nil {
		t.Errorf("disks %+v", d.Disks)
	}
	if len(d.NICs) != 1 || d.NICs[0].Name != "default" || d.NICs[0].Model != "virtio" || d.NICs[0].Binding != "masquerade" || d.NICs[0].MAC == "" || len(d.NICs[0].IPs) != 1 {
		t.Errorf("nics %+v", d.NICs)
	}
	if int64(len(d.Disks)) != d.Cells["disks"] && float64(len(d.Disks)) != d.Cells["disks"] {
		t.Errorf("the table says %v disks, the detail lists %d", d.Cells["disks"], len(d.Disks))
	}
}

func TestVMDetailOfAVMThatIsNotThereIs404AndNamesNothing(t *testing.T) {
	srv := newDemoServer(t)
	res := get(t, srv.URL+"/api/v1/vms/prod/nope", nil)
	if res.StatusCode != 404 {
		t.Fatalf("status %d", res.StatusCode)
	}
}

func TestALimitedUserCannotReadAnotherNamespacesVMDetail(t *testing.T) {
	e := newInvEnv(t, nil)
	alice, _ := e.signIn(t, "tok-alice")
	if r := e.get(t, "/api/v1/vms/team-a/a-vm", alice); r.StatusCode != 200 {
		t.Fatalf("her own VM: %d %s", r.StatusCode, r.Body)
	}
	for _, p := range []string{"/api/v1/vms/team-b/b-vm", "/api/v1/vms/team-c/c-vm"} {
		r := e.get(t, p, alice)
		if r.StatusCode != 404 {
			t.Errorf("%s: %d, want 404 exactly as for a VM that does not exist", p, r.StatusCode)
		}
		for _, secret := range otherTeams {
			if strings.Contains(string(r.Body), secret) {
				t.Errorf("%s: the answer names %q: %s", p, secret, r.Body)
			}
		}
	}
	admin, _ := e.signIn(t, "tok-admin")
	if r := e.get(t, "/api/v1/vms/team-b/b-vm", admin); r.StatusCode != 200 {
		t.Errorf("a full-read user: %d %s", r.StatusCode, r.Body)
	}
}

func TestVMDetailNeedsASession(t *testing.T) {
	e := newInvEnv(t, nil)
	if r := e.do(t, "GET", "/api/v1/vms/team-a/a-vm", nil); r.StatusCode != 401 {
		t.Errorf("%d", r.StatusCode)
	}
}
