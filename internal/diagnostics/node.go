package diagnostics

import (
	"context"
	"strings"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/health"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

func withoutImages(n snapshot.Object) map[string]any {
	out := map[string]any(fixtures.WithoutContent(n))
	if st, ok := out["status"].(map[string]any); ok {
		delete(st, "images")
	}
	return out
}

func (b *builder) node(ctx context.Context) error {
	name := b.in.Subject.Name
	s, a := b.snap, b.a
	if err := b.nodeObject(ctx, "objects/node.json", "the node", name); err != nil {
		return err
	}
	onNode := func(o snapshot.Object) bool { return o.Str("spec", "nodeName") == name }
	var handlers, pods []snapshot.Object
	for _, p := range s.Pods() {
		if !onNode(p) {
			continue
		}
		pods = append(pods, p)
		if p.Str("metadata", "labels", "kubevirt.io") == "virt-handler" {
			handlers = append(handlers, p)
		}
	}
	if err := b.list(ctx, "objects/virt-handler-pods.json", "the virt-handler pods on the node, reduced to name, phase and readiness", snapshot.ResPods, "", handlers); err != nil {
		return err
	}
	if err := b.list(ctx, "objects/pods.json", "every pod on the node you may read, reduced to name, phase and readiness", snapshot.ResPods, "", pods); err != nil {
		return err
	}
	var vmis, migs []snapshot.Object
	for _, v := range s.VMIs() {
		if v.Str("status", "nodeName") == name {
			vmis = append(vmis, v)
		}
	}
	for _, m := range s.Of(snapshot.ResVMIMs) {
		st := m.Map("status", "migrationState")
		if st.Str("sourceNode") == name || st.Str("targetNode") == name {
			migs = append(migs, m)
		}
	}
	if err := b.list(ctx, "objects/virtualmachineinstances.json", "the instances running on the node, without cloud-init or sysprep content", snapshot.ResVMIs, "", vmis); err != nil {
		return err
	}
	if err := b.list(ctx, "objects/migrations.json", "the live migrations that name the node as source or target", snapshot.ResVMIMs, "", migs); err != nil {
		return err
	}
	var conds []any
	if n := nodeOf(s, name); n != nil {
		conds = conditions(n)
	}
	if err := a.object(ctx, a.fixed("conditions.json"), "the conditions of the node", map[string]any{"conditions": conds}); err != nil {
		return err
	}
	if err := b.nodeEvents(ctx, name, pods); err != nil {
		return err
	}
	res := tables.HealthOf(s)
	f := map[string]any{"findings": findingsOf(res.About("Node", "", name), health.ObjectRef{Kind: "Node", Name: name}), "notices": notices(res.Notices)}
	if err := a.object(ctx, a.fixed("findings.json"), "the health findings about the node", f); err != nil {
		return err
	}
	return b.logs(ctx, handlers, snapshot.ResPods, "", "virt-handler", "logs/virt-handler.log", "no virt-handler pod on this node is in what you may read")
}

// nodeEvents are the events the events table holds that the node raised, or
// that are about a launcher pod on it. Events about the node itself are not
// read, and the manifest says so.
func (b *builder) nodeEvents(ctx context.Context, node string, pods []snapshot.Object) error {
	a := b.a
	const rel = "events.json"
	const what = "events the node raised or that are about a launcher pod on it, from the last 24 hours the cluster still held"
	if ok, why := b.readable(snapshot.ResEvents, ""); !ok {
		a.notKnown(a.fixed(rel), what, why)
		return nil
	}
	onNode := map[string]bool{}
	for _, p := range pods {
		onNode[p.Str("metadata", "namespace")+"/"+p.Str("metadata", "name")] = true
	}
	rows := b.eventRows(func(c map[string]tables.Cell) bool {
		if strings.HasSuffix(str(c["source"]), "("+node+")") {
			return true
		}
		return str(c["kind"]) == "Pod" && onNode[str(c["namespace"])+"/"+str(c["object"])]
	})
	return a.list(ctx, a.fixed(rel), what, rows, "VirtLens reads only events about VMs, instances, migrations, data volumes, claims and launcher pods, so events about the node itself are not known")
}
