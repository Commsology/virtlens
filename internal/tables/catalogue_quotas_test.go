package tables_test

import (
	"slices"
	"testing"

	"github.com/neil1taylor/virtlens/internal/tables"
)

func TestAQuotaIsOneRowPerResourceWithUsedHardAndPercent(t *testing.T) {
	rows := catSnap{of: map[string][]string{cQuotas: {
		`{"metadata":{"name":"compute","namespace":"prod"},"spec":{"hard":{"cpu":"20"},"scopes":["NotTerminating"]},
		  "status":{"hard":{"cpu":"10","memory":"64Gi","pods":"20","count/virtualmachines.kubevirt.io":"10","requests.storage":"0"},
		            "used":{"cpu":"2500m","memory":"16Gi","pods":"25","count/virtualmachines.kubevirt.io":"3","requests.storage":"0"}}}`,
		// Not yet filled in by the quota controller: only the spec says what is allowed.
		`{"metadata":{"name":"new","namespace":"dev"},"spec":{"hard":{"cpu":"4","memory":"8Gi"}}}`,
		`{"metadata":{"name":"half","namespace":"dev"},"status":{"hard":{"cpu":"4","memory":"8Gi"},"used":{"cpu":"1"}}}`,
	}}}.rows(t, "quotas")
	catWant(t, "quotas", rows, map[string]map[string]tables.Cell{
		// 2500m of 10 is 25 per cent, held as hundredths: 2500.
		"prod/compute/cpu":    {"namespace": "prod", "name": "compute", "resource": "cpu", "used": "2500m", "hard": "10", "percent": int64(2500), "scopes": "NotTerminating"},
		"prod/compute/memory": {"used": "16Gi", "hard": "64Gi", "percent": int64(2500)},
		// More used than allowed is shown as it is: 25 of 20 is 125 per cent.
		"prod/compute/pods": {"percent": int64(12500)},
		"prod/compute/count/virtualmachines.kubevirt.io": {"used": "3", "hard": "10", "percent": int64(3000)},
		// A hard limit of 0 has no percentage.
		"prod/compute/requests.storage": {"hard": "0", "used": "0", "percent": nil},
		"dev/new/cpu":                   {"hard": "4", "used": nil, "percent": nil, "scopes": nil},
		"dev/new/memory":                {"hard": "8Gi", "used": nil, "percent": nil},
		// One resource with a use and one with none.
		"dev/half/cpu":    {"used": "1", "percent": int64(2500)},
		"dev/half/memory": {"used": nil, "hard": "8Gi", "percent": nil},
	})
	if _, found := rows["prod/compute/cpu/spec"]; found || len(rows) != 9 {
		t.Errorf("%d rows: the spec's cpu of 20 must not add a row beside the status's 10", len(rows))
	}
}

func TestAQuotaNotFilledInAndOneWithNoResourcesAreHandled(t *testing.T) {
	rows := catSnap{of: map[string][]string{cQuotas: {`{"metadata":{"name":"empty","namespace":"dev"}}`}}}.rows(t, "quotas")
	if len(rows) != 1 {
		t.Fatalf("%v", rows)
	}
	for id, c := range rows {
		if id != "dev/empty" || c["resource"] != nil || c["used"] != nil || c["hard"] != nil || c["percent"] != nil || c["name"] != "empty" {
			t.Errorf("%s: %v (a quota that limits nothing is one row with no resource, not no row)", id, c)
		}
	}
}

func TestALimitRangeIsOneRowPerTypeAndResource(t *testing.T) {
	rows := catSnap{of: map[string][]string{cLimits: {`{"metadata":{"name":"defaults","namespace":"prod"},"spec":{"limits":[
	  {"type":"Container","default":{"cpu":"500m","memory":"512Mi"},"defaultRequest":{"cpu":"100m","memory":"128Mi"},"max":{"cpu":"2","memory":"2Gi"},"min":{"cpu":"50m"},"maxLimitRequestRatio":{"cpu":"10"}},
	  {"type":"PersistentVolumeClaim","max":{"storage":"500Gi"},"min":{"storage":"1Gi"}}]}}`,
		`{"metadata":{"name":"none","namespace":"dev"},"spec":{"limits":[]}}`}}}.rows(t, "limits")
	catWant(t, "limits", rows, map[string]map[string]tables.Cell{
		"prod/defaults/Container/cpu": {"namespace": "prod", "name": "defaults", "type": "Container", "resource": "cpu", "default": "500m", "defaultRequest": "100m", "min": "50m", "max": "2", "maxLimitRequestRatio": "10"},
		// memory has no minimum and no ratio: not known, not 0.
		"prod/defaults/Container/memory":              {"default": "512Mi", "defaultRequest": "128Mi", "min": nil, "max": "2Gi", "maxLimitRequestRatio": nil},
		"prod/defaults/PersistentVolumeClaim/storage": {"type": "PersistentVolumeClaim", "max": "500Gi", "min": "1Gi", "default": nil},
		"dev/none": {"name": "none", "type": nil, "resource": nil},
	})
	if len(rows) != 4 {
		t.Errorf("%d rows", len(rows))
	}
}

func TestTheQuotaAndLimitTablesDefineTheirColumns(t *testing.T) {
	if got, want := catColumns(t, "quotas"), []string{"namespace", "name", "resource", "used", "hard", "percent", "scopes", "console"}; !slices.Equal(got, want) {
		t.Errorf("quotas %v", got)
	}
	if got, want := catColumns(t, "limits"), []string{"namespace", "name", "type", "resource", "default", "defaultRequest", "min", "max", "maxLimitRequestRatio", "console"}; !slices.Equal(got, want) {
		t.Errorf("limits %v", got)
	}
	if c, _ := catTable(t, "quotas").Column("percent"); c.Type != tables.TypeRatio || c.Filter != tables.FilterRange || c.Unit != "%" {
		t.Errorf("percent %+v", c)
	}
	if catTable(t, "quotas").Needs != "resourcequotas" || catTable(t, "limits").Needs != "limitranges" {
		t.Error("each reads its own kind")
	}
}
