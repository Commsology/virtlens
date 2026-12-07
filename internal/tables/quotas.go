package tables

import (
	"math"
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// quotasTable is "quotas" in data-model.md: one row per resource of each
// ResourceQuota.
func quotasTable() Table {
	return Table{
		ID:    "quotas",
		Title: "Quotas",
		About: "One row per resource that a ResourceQuota limits, so a quota that limits cpu and memory gives two rows. It shows how much of each limit a namespace has used.",
		Columns: []Column{
			{Key: "namespace", Search: SearchText, Label: "Namespace", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The namespace the quota is in.",
				Source:  "metadata.namespace of the ResourceQuota.",
				Unknown: "Never. A ResourceQuota is always in a namespace."},
			{Key: "name", Search: SearchText, Label: "Quota", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The name of the ResourceQuota.",
				Source:  "metadata.name of the ResourceQuota.",
				Unknown: "Never. Every object has a name."},
			{Key: "resource", Label: "Resource", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "What the quota limits: cpu, memory, pods, requests.storage, or an object count such as count/virtualmachines.kubevirt.io.",
				Source:  "A key of status.hard of the ResourceQuota; spec.hard when status.hard is empty.",
				Unknown: "Not known for a quota that has no hard limit at all. It then gets one row with the resource, used, hard limit and % used cells not known."},
			{Key: "used", Label: "Used", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "What the namespace uses now, as the quota reports it. Empty before the quota controller has filled the quota in.",
				Source:  "status.used of the ResourceQuota, for this resource.",
				Unknown: "Not known when the quota has no used value for this resource, which is the case before the quota controller has filled the quota in. Not known for a quota that has no hard limit."},
			{Key: "hard", Label: "Hard limit", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The most the quota allows.",
				Source:  "status.hard of the ResourceQuota for this resource; spec.hard when status.hard is empty.",
				Unknown: "Not known only for a quota that has no hard limit at all."},
			{Key: "percent", Label: "% used", Type: TypeRatio, Unit: "%", Default: true, Filter: FilterRange, Sort: true,
				Help:    "Used as a percentage of the hard limit. Over 100 when more is used than is allowed (a limit lowered after the use). Empty when either is not known or the limit is 0.",
				Source:  "Worked out by VirtLens: used divided by hard limit, times 100, rounded to a hundredth of a percent. Both values are read as Kubernetes quantities.",
				Unknown: "Not known when the used value is not known, when either value cannot be read as a quantity, or when the hard limit is 0."},
			{Key: "scopes", Label: "Scopes", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "The scopes that decide which pods the quota counts, such as NotTerminating.",
				Source:  "spec.scopes of the ResourceQuota, joined with commas.",
				Unknown: "Not known when the quota has no scopes."},
		},
		Needs: snapshot.ResQuotas,
		Rows:  quotaRows,
	}
}

// percentOf is used as a percentage of hard, in hundredths of a percent.
func percentOf(used, hard string) Cell {
	u, ok1 := parseQuantity(used)
	h, ok2 := parseQuantity(hard)
	if !ok1 || !ok2 || h.IsZero() {
		return nil
	}
	return int64(math.Round(u.AsApproximateFloat64() / h.AsApproximateFloat64() * 10000))
}

func stringMap(o snapshot.Object, path ...string) map[string]string {
	out := map[string]string{}
	for k, v := range o.Map(path...) {
		if s, ok := v.(string); ok {
			out[k] = s
		}
	}
	return out
}

func sortedKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func quotaRows(s *snapshot.Snapshot) []Row {
	if s == nil {
		return nil
	}
	var rows []Row
	for _, q := range s.Of(snapshot.ResQuotas) {
		ns, name := q.Str("metadata", "namespace"), q.Str("metadata", "name")
		// The controller's status is what is enforced; the spec is what was asked for.
		hard := stringMap(q, "status", "hard")
		if len(hard) == 0 {
			hard = stringMap(q, "spec", "hard")
		}
		used := stringMap(q, "status", "used")
		var scopes []string
		if raw, _ := q.Map("spec")["scopes"].([]any); raw != nil {
			for _, v := range raw {
				if str, ok := v.(string); ok {
					scopes = append(scopes, str)
				}
			}
		}
		shared := map[string]Cell{"namespace": ns, "name": name, "scopes": nilIfEmpty(strings.Join(scopes, ", "))}
		if len(hard) == 0 {
			c := copyCells(shared)
			c["resource"], c["used"], c["hard"], c["percent"] = nil, nil, nil, nil
			rows = append(rows, Row{ID: ns + "/" + name, Cells: c})
			continue
		}
		for _, res := range sortedKeys(hard) {
			c := copyCells(shared)
			c["resource"], c["hard"] = res, hard[res]
			u, has := used[res]
			c["used"], c["percent"] = nil, nil
			if has {
				c["used"], c["percent"] = u, percentOf(u, hard[res])
			}
			rows = append(rows, Row{ID: ns + "/" + name + "/" + res, Cells: c})
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	return rows
}

// limitsTable is "limits" in data-model.md: one row per type and resource of each LimitRange.
func limitsTable() Table {
	return Table{
		ID:    "limits",
		Title: "Limit ranges",
		About: "One row per type and resource of each LimitRange: the default, minimum and maximum a namespace gives to containers, pods or volume claims.",
		Columns: []Column{
			{Key: "namespace", Search: SearchText, Label: "Namespace", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The namespace the limit range is in.",
				Source:  "metadata.namespace of the LimitRange.",
				Unknown: "Never. A LimitRange is always in a namespace."},
			{Key: "name", Search: SearchText, Label: "Limit range", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The name of the LimitRange.",
				Source:  "metadata.name of the LimitRange.",
				Unknown: "Never. Every object has a name."},
			{Key: "type", Label: "Type", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "What the limit applies to: Container, Pod or PersistentVolumeClaim.",
				Source:  "spec.limits[].type of the LimitRange.",
				Unknown: "Not known for a LimitRange that has no limits, or an entry that names no type."},
			{Key: "resource", Label: "Resource", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The resource the limit is about, such as cpu, memory or storage.",
				Source:  "A key found in default, defaultRequest, min, max or maxLimitRequestRatio of the entry in spec.limits.",
				Unknown: "Not known for a LimitRange that has no limits. It then gets one row."},
			{Key: "default", Label: "Default", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The limit a container gets when it sets none.",
				Source:  "spec.limits[].default of the LimitRange, for this resource.",
				Unknown: "Not known when the entry sets no default for this resource."},
			{Key: "defaultRequest", Label: "Default request", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The request a container gets when it sets none.",
				Source:  "spec.limits[].defaultRequest of the LimitRange, for this resource.",
				Unknown: "Not known when the entry sets no default request for this resource."},
			{Key: "min", Label: "Min", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The least a container, pod or claim may ask for.",
				Source:  "spec.limits[].min of the LimitRange, for this resource.",
				Unknown: "Not known when the entry sets no minimum for this resource."},
			{Key: "max", Label: "Max", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The most a container, pod or claim may ask for.",
				Source:  "spec.limits[].max of the LimitRange, for this resource.",
				Unknown: "Not known when the entry sets no maximum for this resource."},
			{Key: "maxLimitRequestRatio", Label: "Max limit/request ratio", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The most a limit may exceed the request, as a multiple.",
				Source:  "spec.limits[].maxLimitRequestRatio of the LimitRange, for this resource.",
				Unknown: "Not known when the entry sets no ratio for this resource."},
		},
		Needs: snapshot.ResLimitRanges,
		Rows:  limitRows,
	}
}

func limitRows(s *snapshot.Snapshot) []Row {
	if s == nil {
		return nil
	}
	fields := []string{"default", "defaultRequest", "min", "max", "maxLimitRequestRatio"}
	var rows []Row
	for _, lr := range s.Of(snapshot.ResLimitRanges) {
		ns, name := lr.Str("metadata", "namespace"), lr.Str("metadata", "name")
		limits := lr.List("spec", "limits")
		if len(limits) == 0 {
			c := map[string]Cell{"namespace": ns, "name": name, "type": nil, "resource": nil}
			for _, f := range fields {
				c[f] = nil
			}
			rows = append(rows, Row{ID: ns + "/" + name, Cells: c})
			continue
		}
		for _, l := range limits {
			typ := l.Str("type")
			byField := map[string]map[string]string{}
			resources := map[string]string{}
			for _, f := range fields {
				byField[f] = stringMap(l, f)
				for r := range byField[f] {
					resources[r] = ""
				}
			}
			for _, res := range sortedKeys(resources) {
				c := map[string]Cell{"namespace": ns, "name": name, "type": nilIfEmpty(typ), "resource": res}
				for _, f := range fields {
					c[f] = nilIfEmpty(byField[f][res])
				}
				rows = append(rows, Row{ID: ns + "/" + name + "/" + typ + "/" + res, Cells: c})
			}
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	return rows
}
