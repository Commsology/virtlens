package tables_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

const idDVs = "datavolumes.cdi.kubevirt.io"

type cdSnap struct {
	vms, vmis, dvs []string
	refused        []string
}

func (c cdSnap) snapshot(t *testing.T) *snapshot.Snapshot {
	t.Helper()
	sc := snapshot.Scope{FullRead: true}
	for _, r := range c.refused {
		sc.Refusals = append(sc.Refusals, snapshot.Refusal{Resource: r, Role: "view"})
	}
	return &snapshot.Snapshot{Scope: sc, Objects: map[string][]snapshot.Object{idVMs: objs(t, c.vms...), idVMIs: objs(t, c.vmis...), idDVs: objs(t, c.dvs...)}}
}

func (c cdSnap) rows(t *testing.T) map[string]map[string]tables.Cell {
	t.Helper()
	return cellsOf(t, "cdroms", c.snapshot(t))
}

func cdVM(name, disks, volumes, extra string) string {
	return `{"metadata":{"name":"` + name + `","namespace":"team"},"spec":{` + extra + `"template":{"spec":{"domain":{"devices":{"disks":[` + disks + `]}},"volumes":[` + volumes + `]}}}}`
}

func TestACDROMDiskIsARowWithItsBusTrayAndTheVolumeBehindIt(t *testing.T) {
	rows := cdSnap{vms: []string{
		cdVM("v1", `{"name":"root","disk":{"bus":"virtio"}},{"name":"iso","cdrom":{"bus":"sata","tray":"open"},"bootOrder":2},{"name":"tools","cdrom":{"bus":"scsi"}}`,
			`{"name":"root","dataVolume":{"name":"v1-root"}},{"name":"iso","persistentVolumeClaim":{"claimName":"installer-iso"}},{"name":"tools","containerDisk":{"image":"quay.io/containerdisks/fedora:42"}}`, ""),
	}}.rows(t)
	if len(rows) != 2 {
		t.Fatalf("%d rows: %v (a disk that is not a CD-ROM is not a row)", len(rows), keys(rows))
	}
	for id, want := range map[string]map[string]tables.Cell{
		"team/v1/iso":   {"vm": "v1", "namespace": "team", "disk": "iso", "bus": "sata", "tray": "open", "volumeType": "persistentVolumeClaim", "volume": "installer-iso", "image": nil, "hotplug": "No", "node": nil},
		"team/v1/tools": {"bus": "scsi", "tray": "closed", "volumeType": "containerDisk", "volume": nil, "image": "quay.io/containerdisks/fedora:42"},
	} {
		for k, w := range want {
			if got := rows[id][k]; got != w {
				t.Errorf("%s %s = %#v, want %#v", id, k, got, w)
			}
		}
	}
}

func TestTheImageOfADataVolumeIsItsSourceWithNoCredentialInIt(t *testing.T) {
	dvs := []string{
		`{"metadata":{"name":"d-http","namespace":"team"},"spec":{"source":{"http":{"url":"https://user:secret@images.example.com/iso/fedora.iso?token=abc#frag","secretRef":"s"}}}}`,
		`{"metadata":{"name":"d-reg","namespace":"team"},"spec":{"source":{"registry":{"url":"docker://quay.io/org/disk:1"}}}}`,
		`{"metadata":{"name":"d-pvc","namespace":"team"},"spec":{"source":{"pvc":{"namespace":"golden","name":"base"}}}}`,
		`{"metadata":{"name":"d-up","namespace":"team"},"spec":{"source":{"upload":{}}}}`,
		`{"metadata":{"name":"d-blank","namespace":"team"},"spec":{"source":{"blank":{}}}}`,
		`{"metadata":{"name":"d-ref","namespace":"team"},"spec":{"sourceRef":{"kind":"DataSource","namespace":"openshift-virtualization-os-images","name":"win2k22"}}}`,
		`{"metadata":{"name":"d-none","namespace":"team"},"spec":{}}`,
	}
	var disks, vols []string
	for i, n := range []string{"d-http", "d-reg", "d-pvc", "d-up", "d-blank", "d-ref", "d-none"} {
		d := "cd" + string(rune('0'+i))
		disks = append(disks, `{"name":"`+d+`","cdrom":{"bus":"sata"}}`)
		vols = append(vols, `{"name":"`+d+`","dataVolume":{"name":"`+n+`"}}`)
	}
	rows := cdSnap{vms: []string{cdVM("v1", strings.Join(disks, ","), strings.Join(vols, ","), "")}, dvs: dvs}.rows(t)
	for id, want := range map[string]tables.Cell{
		"team/v1/cd0": "https://images.example.com/iso/fedora.iso", "team/v1/cd1": "docker://quay.io/org/disk:1", "team/v1/cd2": "pvc golden/base",
		"team/v1/cd3": "upload", "team/v1/cd4": "blank", "team/v1/cd5": "data source openshift-virtualization-os-images/win2k22", "team/v1/cd6": nil,
	} {
		if got := rows[id]["image"]; got != want {
			t.Errorf("%s image %#v, want %#v", id, got, want)
		}
		if rows[id]["volumeType"] != "dataVolume" {
			t.Errorf("%s volume type %v", id, rows[id]["volumeType"])
		}
	}
	if rows["team/v1/cd0"]["volume"] != "d-http" {
		t.Errorf("volume %v", rows["team/v1/cd0"]["volume"])
	}
}

func TestAnImageComesFromTheVMsOwnTemplateWhenTheDataVolumeIsGone(t *testing.T) {
	vm := cdVM("v1", `{"name":"iso","cdrom":{"bus":"sata"}}`, `{"name":"iso","dataVolume":{"name":"v1-iso"}}`,
		`"dataVolumeTemplates":[{"metadata":{"name":"v1-iso"},"spec":{"source":{"http":{"url":"https://example.com/a.iso"}}}}],`)
	if got := (cdSnap{vms: []string{vm}}).rows(t)["team/v1/iso"]["image"]; got != "https://example.com/a.iso" {
		t.Errorf("image %v", got)
	}
}

func TestAnEmptyDriveHotPluggedAndTheRunningInstanceAreRead(t *testing.T) {
	vm := cdVM("v1", `{"name":"empty","cdrom":{"bus":"sata"}},{"name":"hot","cdrom":{"bus":"sata"}}`,
		`{"name":"hot","persistentVolumeClaim":{"claimName":"c","hotpluggable":true}}`, "")
	vmi := `{"metadata":{"name":"v1","namespace":"team"},"spec":{"domain":{"devices":{"disks":[{"name":"empty","cdrom":{"bus":"sata","tray":"open"}},{"name":"hot","cdrom":{"bus":"sata"}},{"name":"late","cdrom":{"bus":"scsi"}}]}},
	  "volumes":[{"name":"late","persistentVolumeClaim":{"claimName":"late-iso"}}]},"status":{"nodeName":"node-2","volumeStatus":[{"name":"late","hotplugVolume":{"attachPodName":"hp-1"}}]}}`
	rows := cdSnap{vms: []string{vm}, vmis: []string{vmi}}.rows(t)
	if len(rows) != 3 {
		t.Fatalf("%v", keys(rows))
	}
	if e := rows["team/v1/empty"]; e["volumeType"] != nil || e["volume"] != nil || e["image"] != nil || e["tray"] != "open" || e["node"] != "node-2" {
		t.Errorf("empty drive %v (an empty drive has no volume, and the running instance's tray wins)", e)
	}
	if rows["team/v1/hot"]["hotplug"] != "Yes" {
		t.Errorf("hot %v", rows["team/v1/hot"])
	}
	if l := rows["team/v1/late"]; l["hotplug"] != "Yes" || l["volume"] != "late-iso" {
		t.Errorf("a drive that exists only on the running instance: %v", l)
	}
}

func TestTheCDROMTableIsPartialWhenDataVolumesCannotBeRead(t *testing.T) {
	tbl := netTable(t, "cdroms")
	s := cdSnap{refused: []string{idDVs}, vms: []string{cdVM("v1", `{"name":"iso","cdrom":{}}`, `{"name":"iso","dataVolume":{"name":"d"}}`, "")}}.snapshot(t)
	if st := tbl.State(s); st.Kind != tables.StatePartial || !strings.Contains(st.Message, idDVs) {
		t.Errorf("state %+v", st)
	}
	if st := tbl.State(&snapshot.Snapshot{Missing: []string{idVMs, idVMIs}}); st.Kind != tables.StateNotInstalled {
		t.Errorf("state %+v", st)
	}
	if tbl.Needs != idVMs {
		t.Errorf("needs %q", tbl.Needs)
	}
	if c, ok := tbl.Column("vm"); !ok || c.LinkTable != "vms" {
		t.Errorf("vm column %+v", c)
	}
}

// The collector keeps only the kind of a data volume's source, never its address.
func TestADataVolumeThatKeepsOnlyItsSourceKindShowsTheKindOrTheTemplatesAddress(t *testing.T) {
	kept := `{"metadata":{"name":"v1-iso","namespace":"team"},"spec":{"source":{"http":{}}}}`
	withTemplate := cdVM("v1", `{"name":"iso","cdrom":{"bus":"sata"}}`, `{"name":"iso","dataVolume":{"name":"v1-iso"}}`,
		`"dataVolumeTemplates":[{"metadata":{"name":"v1-iso"},"spec":{"source":{"http":{"url":"https://example.com/a.iso?x=1"}}}}],`)
	without := cdVM("v2", `{"name":"iso","cdrom":{"bus":"sata"}}`, `{"name":"iso","dataVolume":{"name":"v2-iso"}}`, "")
	rows := cdSnap{vms: []string{withTemplate, without}, dvs: []string{kept, `{"metadata":{"name":"v2-iso","namespace":"team"},"spec":{"source":{"registry":{}}}}`}}.rows(t)
	if got := rows["team/v1/iso"]["image"]; got != "https://example.com/a.iso" {
		t.Errorf("with a template: %v", got)
	}
	if got := rows["team/v2/iso"]["image"]; got != "registry" {
		t.Errorf("without one: %v", got)
	}
}

func TestTheImageHelpSaysTheAddressComesFromTheVMsTemplateAndMayBeOutOfDate(t *testing.T) {
	c, _ := netTable(t, "cdroms").Column("image")
	for _, w := range []string{"template", "edited"} {
		if !strings.Contains(c.Help, w) {
			t.Errorf("help %q lacks %q", c.Help, w)
		}
	}
}
