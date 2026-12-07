package demo

import "time"

// checkups adds what KubeVirt checkups leave on the demo cluster: the ConfigMap that holds each one's input and
// result and the Job that ran it. It draws no random numbers. Every time is from the moment the inventory was taken:
//
//	prod/virtlens-latency-0a1b2c3d4e   started by VirtLens, avg 0.177 ms, max 0.244 ms                Succeeded
//	prod/virtlens-latency-1b2c3d4e5f   started by VirtLens, 5 packets sent and none came back          Failed
//	prod/virtlens-storage-2c3d4e5f6a   started by VirtLens, finished 12 minutes after it started       Succeeded
//	dev/virtlens-latency-3d4e5f6a7b    started by VirtLens 2 minutes ago, reported its start           Running
//	dev/virtlens-storage-4e5f6a7b8c    started by VirtLens 20 minutes ago, never reported a start      Not started
//	data/kubevirt-vm-latency-checkup-config   made in the console, Job past its deadline               Timed out
//	edge/storage-checkup-config        made by hand, reported a start, its Job is gone                 Not known
//
// The two that did not start or finish say what a real cluster says: a Job that is active with a pod that cannot pull
// its image, and a Job with the condition Failed and the reason DeadlineExceeded.
func (g *gen) checkups() {
	at := func(d time.Duration) string { return base.Add(d).Format(time.RFC3339) }
	const (
		latencyImage = "registry.redhat.io/container-native-virtualization/vm-network-latency-checkup-rhel9:v4.21.0"
		storageImage = "registry.redhat.io/container-native-virtualization/kubevirt-storage-checkup-rhel9:v4.19"
	)
	managed := func(typ, run string) map[string]any {
		return map[string]any{"kiagnose/checkup-type": typ, "app.kubernetes.io/managed-by": "virtlens-checkup", "virtlens.io/checkup-run": run}
	}
	plain := func(typ string) map[string]any { return map[string]any{"kiagnose/checkup-type": typ} }
	configMap := func(ns, name string, labels map[string]any, image string, created time.Duration, data map[string]any) {
		md := map[string]any{"name": name, "namespace": ns, "creationTimestamp": at(created), "labels": labels}
		if image != "" {
			md["annotations"] = map[string]any{"virtlens.io/checkup-image": image}
		}
		g.add("", "v1", "configmaps", map[string]any{"metadata": md, "data": data})
	}
	job := func(ns, name, configMapName, typ, image string, created time.Duration, status map[string]any) {
		g.add("batch", "v1", "jobs", map[string]any{
			"metadata": map[string]any{"name": name, "namespace": ns, "creationTimestamp": at(created), "labels": plain(typ)},
			"spec": map[string]any{"activeDeadlineSeconds": int64(900), "template": map[string]any{"spec": map[string]any{"containers": []any{map[string]any{
				"name": "checkup", "image": image,
				"env": []any{map[string]any{"name": "CONFIGMAP_NAME", "value": configMapName}, map[string]any{"name": "CONFIGMAP_NAMESPACE", "value": ns}}}}}}},
			"status": status,
		})
	}
	complete := map[string]any{"conditions": []any{map[string]any{"type": "Complete", "status": "True"}}}
	const minute = time.Minute

	configMap("prod", "virtlens-latency-0a1b2c3d4e", managed("kubevirt-vm-latency", "0a1b2c3d4e"), latencyImage, -3*time.Hour, map[string]any{
		"spec.timeout": "5m", "spec.param.networkAttachmentDefinitionNamespace": "prod", "spec.param.networkAttachmentDefinitionName": "blue-network",
		"spec.param.sampleDurationSeconds": "5", "spec.param.maxDesiredLatencyMilliseconds": "10",
		"status.succeeded": "true", "status.failureReason": "", "status.startTimestamp": at(-3*time.Hour + 7*time.Second), "status.completionTimestamp": at(-3*time.Hour + 19*time.Second),
		"status.result.minLatencyNanoSec": "135000", "status.result.avgLatencyNanoSec": "177000", "status.result.maxLatencyNanoSec": "244000",
		"status.result.measurementDurationSec": "5", "status.result.sourceNode": "node-1", "status.result.targetNode": "node-2",
	})
	job("prod", "virtlens-latency-0a1b2c3d4e", "virtlens-latency-0a1b2c3d4e", "kubevirt-vm-latency", latencyImage, -3*time.Hour, complete)

	configMap("prod", "virtlens-latency-1b2c3d4e5f", managed("kubevirt-vm-latency", "1b2c3d4e5f"), latencyImage, -2*time.Hour, map[string]any{
		"spec.timeout": "5m", "spec.param.networkAttachmentDefinitionNamespace": "prod", "spec.param.networkAttachmentDefinitionName": "green-network",
		"status.succeeded": "false", "status.failureReason": "run: failed to run check: failed due to connectivity issue: 5 packets transmitted, 0 packets received",
		"status.startTimestamp": at(-2*time.Hour + 6*time.Second), "status.completionTimestamp": at(-2*time.Hour + 40*time.Second),
	})
	job("prod", "virtlens-latency-1b2c3d4e5f", "virtlens-latency-1b2c3d4e5f", "kubevirt-vm-latency", latencyImage, -2*time.Hour, map[string]any{"failed": int64(1), "conditions": []any{map[string]any{"type": "Failed", "status": "True", "reason": "BackoffLimitExceeded"}}})

	configMap("prod", "virtlens-storage-2c3d4e5f6a", managed("kubevirt-storage", "2c3d4e5f6a"), storageImage, -90*minute, map[string]any{
		"spec.timeout": "10m", "spec.param.storageClass": "ocs-storagecluster-ceph-rbd-virtualization",
		"status.succeeded": "true", "status.failureReason": "", "status.startTimestamp": at(-90*minute + 9*time.Second), "status.completionTimestamp": at(-78*minute + 9*time.Second),
		"status.result.pvcBound": "true", "status.result.defaultStorageClass": "ocs-storagecluster-ceph-rbd-virtualization",
		"status.result.vmBootFromGoldenImage": `VMI "vmi-under-test-dhkb8" successfully booted`, "status.result.vmLiveMigration": `VMI "vmi-under-test-dhkb8" migration completed`,
	})
	job("prod", "virtlens-storage-2c3d4e5f6a", "virtlens-storage-2c3d4e5f6a", "kubevirt-storage", storageImage, -90*minute, complete)

	configMap("dev", "virtlens-latency-3d4e5f6a7b", managed("kubevirt-vm-latency", "3d4e5f6a7b"), latencyImage, -2*minute, map[string]any{
		"spec.timeout": "5m", "spec.param.networkAttachmentDefinitionNamespace": "dev", "spec.param.networkAttachmentDefinitionName": "blue-network",
		"status.startTimestamp": at(-2*minute + 5*time.Second),
	})
	job("dev", "virtlens-latency-3d4e5f6a7b", "virtlens-latency-3d4e5f6a7b", "kubevirt-vm-latency", latencyImage, -2*minute, map[string]any{"active": int64(1), "startTime": at(-2 * minute)})

	configMap("dev", "virtlens-storage-4e5f6a7b8c", managed("kubevirt-storage", "4e5f6a7b8c"), storageImage, -20*minute, map[string]any{"spec.timeout": "10m"})
	job("dev", "virtlens-storage-4e5f6a7b8c", "virtlens-storage-4e5f6a7b8c", "kubevirt-storage", storageImage, -20*minute, map[string]any{"active": int64(1), "startTime": at(-20 * minute)})

	configMap("data", "kubevirt-vm-latency-checkup-config", plain("kubevirt-vm-latency"), "", -26*time.Hour, map[string]any{
		"spec.timeout": "5m", "spec.param.networkAttachmentDefinitionNamespace": "data", "spec.param.networkAttachmentDefinitionName": "blue-network",
		"status.startTimestamp": at(-26*time.Hour + 4*time.Second),
	})
	job("data", "kubevirt-vm-latency-checkup", "kubevirt-vm-latency-checkup-config", "kubevirt-vm-latency", latencyImage, -26*time.Hour, map[string]any{"failed": int64(1), "conditions": []any{
		map[string]any{"type": "Failed", "status": "True", "reason": "DeadlineExceeded"}}})

	configMap("edge", "storage-checkup-config", plain("kubevirt-storage"), "", -2*24*time.Hour, map[string]any{
		"spec.timeout": "10m", "status.startTimestamp": at(-2*24*time.Hour + 8*time.Second),
	})
}
