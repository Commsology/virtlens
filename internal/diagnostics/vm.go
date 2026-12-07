package diagnostics

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/neil1taylor/virtlens/internal/health"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// launcherVM is the VM a virt-launcher pod runs, from the pod's name:
// virt-launcher-<VM>-<five characters>. It is "" for any other pod.
func launcherVM(pod string) string {
	rest, ok := strings.CutPrefix(pod, "virt-launcher-")
	if !ok {
		return ""
	}
	i := strings.LastIndex(rest, "-")
	if i <= 0 {
		return ""
	}
	return rest[:i]
}

// claimNames are the claims and data volumes a VM mounts or creates.
func claimNames(vm snapshot.Object) []string {
	var out []string
	for _, v := range vm.Map("spec", "template", "spec").List("volumes") {
		for _, n := range []string{v.Str("persistentVolumeClaim", "claimName"), v.Str("dataVolume", "name")} {
			if n != "" && !slices.Contains(out, n) {
				out = append(out, n)
			}
		}
	}
	for _, t := range vm.Map("spec").List("dataVolumeTemplates") {
		if n := t.Str("metadata", "name"); n != "" && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

func inNamespace(objs []snapshot.Object, ns string, keep func(snapshot.Object) bool) []snapshot.Object {
	var out []snapshot.Object
	for _, o := range objs {
		if o.Str("metadata", "namespace") == ns && keep(o) {
			out = append(out, o)
		}
	}
	return out
}

func conditions(o snapshot.Object) []any {
	out := []any{}
	for _, c := range o.List("status", "conditions") {
		out = append(out, map[string]any(c))
	}
	return out
}

func (b *builder) vm(ctx context.Context) error {
	ns, name := b.in.Subject.Namespace, b.in.Subject.Name
	s, a := b.snap, b.a
	vm, vmi := s.VM(ns, name), s.VMI(ns, name)
	claims := claimNames(vm)
	if err := b.one(ctx, "objects/virtualmachine.json", "the VM, as the cluster holds it, without cloud-init or sysprep content", snapshot.ResVMs, ns, vm, ""); err != nil {
		return err
	}
	const stopped = "the VM is not running, so it has no instance"
	if err := b.one(ctx, "objects/virtualmachineinstance.json", "the running instance of the VM", snapshot.ResVMIs, ns, vmi, stopped); err != nil {
		return err
	}
	pods := inNamespace(s.Pods(), ns, func(p snapshot.Object) bool { return launcherVM(p.Str("metadata", "name")) == name })
	if err := b.list(ctx, "objects/launcher-pods.json", "the VM's launcher pods, reduced to name, node, phase and readiness", snapshot.ResPods, ns, pods); err != nil {
		return err
	}
	byName := func(o snapshot.Object) bool { return slices.Contains(claims, o.Str("metadata", "name")) }
	if err := b.list(ctx, "objects/persistentvolumeclaims.json", "the claims the VM mounts", snapshot.ResPVCs, ns, inNamespace(s.Of(snapshot.ResPVCs), ns, byName)); err != nil {
		return err
	}
	if err := b.list(ctx, "objects/datavolumes.json", "the data volumes the VM mounts or creates", snapshot.ResDataVolumes, ns, inNamespace(s.Of(snapshot.ResDataVolumes), ns, byName)); err != nil {
		return err
	}
	migs := inNamespace(s.Of(snapshot.ResVMIMs), ns, func(m snapshot.Object) bool { return m.Str("spec", "vmiName") == name })
	if err := b.list(ctx, "objects/migrations.json", "the live migrations of the VM the cluster still holds", snapshot.ResVMIMs, ns, migs); err != nil {
		return err
	}
	node := vmi.Str("status", "nodeName")
	switch {
	case vmi == nil:
		a.notKnown(a.fixed("objects/node.json"), "the node the VM runs on", "the VM is not running, so it is on no node")
	case node == "":
		a.notKnown(a.fixed("objects/node.json"), "the node the VM runs on", "the instance has not been placed on a node")
	default:
		if err := b.nodeObject(ctx, "objects/node.json", "the node the VM runs on", node); err != nil {
			return err
		}
	}
	if err := b.vmConditions(ctx, vm, vmi); err != nil {
		return err
	}
	if ok, why := b.readable(snapshot.ResEvents, ns); !ok {
		a.notKnown(a.fixed("events.json"), "events about the VM", why)
	} else {
		rows := b.eventRows(func(c map[string]tables.Cell) bool {
			if str(c["namespace"]) != ns {
				return false
			}
			if str(c["vm"]) == name {
				return true
			}
			k := str(c["kind"])
			return (k == "PersistentVolumeClaim" || k == "DataVolume") && slices.Contains(claims, str(c["object"]))
		})
		if err := a.list(ctx, a.fixed("events.json"), "events about the VM, its instance, its migrations, its launcher pods and its claims, from the last 24 hours the cluster still held", rows, ""); err != nil {
			return err
		}
	}
	res := tables.HealthOf(s)
	f := map[string]any{"findings": []findingOut{}, "nodeFindings": []findingOut{}, "notices": notices(res.Notices)}
	var own []findingOut
	for _, x := range findingsOf(res.About("VirtualMachine", ns, name), health.ObjectRef{Kind: "VirtualMachine", Namespace: ns, Name: name}) {
		if x.ObjectKind != "Node" {
			own = append(own, x)
		}
	}
	if own != nil {
		f["findings"] = own
	}
	if node != "" {
		f["nodeFindings"] = findingsOf(res.About("Node", "", node), health.ObjectRef{Kind: "Node", Name: node})
	}
	if err := a.object(ctx, a.fixed("findings.json"), "the health findings about the VM and its node", f); err != nil {
		return err
	}
	return b.logs(ctx, pods, snapshot.ResPods, ns, "compute", "logs/virt-launcher.log", "the VM has no launcher pod in what you may read")
}

func notices(n []string) []string {
	if n == nil {
		return []string{}
	}
	return n
}

// nodeObject writes the node's object without its list of cached images, which
// is long and says nothing about a fault.
func (b *builder) nodeObject(ctx context.Context, rel, what, node string) error {
	n := nodeOf(b.snap, node)
	if ok, why := b.readable(snapshot.ResNodes, ""); !ok {
		b.a.notKnown(b.a.fixed(rel), what, why)
		return nil
	}
	if n == nil {
		b.a.notKnown(b.a.fixed(rel), what, "the node is not in what you may read")
		return nil
	}
	out := tidy(withoutImages(n))
	return b.a.object(ctx, b.a.fixed(rel), what+" (its list of cached images is left out)", out)
}

func (b *builder) vmConditions(ctx context.Context, vm, vmi snapshot.Object) error {
	c := map[string]any{"printableStatus": vm.Str("status", "printableStatus"), "virtualMachine": conditions(vm)}
	switch {
	case vmi != nil:
		c["instancePhase"] = vmi.Str("status", "phase")
		c["instance"] = conditions(vmi)
	default:
		c["instance"] = nil
		c["instanceReason"] = "the VM is not running, so it has no instance"
		if ok, why := b.readable(snapshot.ResVMIs, b.in.Subject.Namespace); !ok {
			c["instanceReason"] = why
		}
	}
	return b.a.object(ctx, b.a.fixed("conditions.json"), "the conditions of the VM and of its instance", c)
}

// logs reads the log of each pod, up to maxLogs, or lists one part as not known
// when there is no pod to read.
func (b *builder) logs(ctx context.Context, pods []snapshot.Object, resource, ns, container, none, noneReason string) error {
	if b.in.Logs == nil {
		b.a.notKnown(b.a.fixed(none), "the log of the pod", noCluster)
		return nil
	}
	if ok, why := b.readable(resource, ns); !ok {
		b.a.notKnown(b.a.fixed(none), "the log of the pod", why)
		return nil
	}
	if len(pods) == 0 {
		b.a.notKnown(b.a.fixed(none), "the log of the pod", noneReason)
		return nil
	}
	for i, p := range pods {
		if i == maxLogs {
			b.a.notKnown(b.a.fixed("logs/more-pods"), "the logs of further pods", fmt.Sprintf("%d more pods were not read; a bundle reads at most %d logs", len(pods)-maxLogs, maxLogs))
			break
		}
		pod := p.Str("metadata", "name")
		if err := b.log(ctx, b.a.name("logs", pod, ".log"), p.Str("metadata", "namespace"), pod, container); err != nil {
			return err
		}
	}
	return nil
}
