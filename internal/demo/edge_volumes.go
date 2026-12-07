package demo

// The edge cases of the Disks, CPU and Memory tables: every kind of volume and
// device, claims that are still binding, hot-plug with and without --persist,
// and every tuning setting the CPU and Memory tables show.
func init() {
	edgeCases["volumes"] = edge{
		vms: []string{
			// One of each kind of volume and device, running.
			`{"metadata":{"name":"vol-types","namespace":"vol"},"spec":{"runStrategy":"Always","template":{"spec":{"domain":{"cpu":{"cores":2},"memory":{"guest":"4Gi"},"devices":{"disks":[
			   {"name":"img","disk":{"bus":"virtio"},"bootOrder":1},
			   {"name":"boot","cdrom":{"bus":"sata"},"bootOrder":2},
			   {"name":"raw","lun":{"bus":"scsi"}},
			   {"name":"scratch","disk":{"bus":"virtio"},"cache":"none","io":"native","dedicatedIOThread":true},
			   {"name":"cloudinit","disk":{"bus":"virtio"}}]}},
			  "volumes":[{"name":"img","dataVolume":{"name":"vol-types-img"}},{"name":"boot","containerDisk":{"image":"quay.io/containerdisks/fedora:42"}},
			   {"name":"raw","hostDisk":{"path":"/var/disks/raw.img","type":"DiskOrCreate"}},{"name":"scratch","emptyDisk":{"capacity":"2Gi"}},
			   {"name":"cloudinit","cloudInitNoCloud":{}},{"name":"cfg","configMap":{"name":"app-config"}},{"name":"sec","secret":{"secretName":"app-secret"}},
			   {"name":"sa","serviceAccount":{"serviceAccountName":"default"}}]}}},"status":{"printableStatus":"Running"}}`,
			// Claims that are still binding, and a template written the old way.
			`{"metadata":{"name":"vol-binding","namespace":"vol"},"spec":{"runStrategy":"Halted",
			  "dataVolumeTemplates":[
			   {"metadata":{"name":"vol-binding-root"},"spec":{"storage":{"storageClassName":"template-class","resources":{"requests":{"storage":"40Gi"}}}}},
			   {"metadata":{"name":"vol-binding-old"},"spec":{"pvc":{"storageClassName":"old-class","volumeMode":"Filesystem","accessModes":["ReadWriteOnce"],"resources":{"requests":{"storage":"20Gi"}}}}}],
			  "template":{"spec":{"domain":{"cpu":{"cores":1},"memory":{"guest":"1Gi"},"devices":{"disks":[{"name":"root","disk":{"bus":"virtio"}},{"name":"old","disk":{"bus":"virtio"}}]}},
			   "volumes":[{"name":"root","dataVolume":{"name":"vol-binding-root"}},{"name":"old","dataVolume":{"name":"vol-binding-old"}}]}}},"status":{"printableStatus":"WaitingForVolumeBinding"}}`,
			// A data volume that is still importing, one that says its size the old way, and a claim nobody can read.
			`{"metadata":{"name":"vol-dv","namespace":"vol"},"spec":{"runStrategy":"Halted","template":{"spec":{"domain":{"cpu":{"cores":1},"memory":{"guest":"1Gi"},"devices":{"disks":[{"name":"a","disk":{"bus":"virtio"}},{"name":"b","disk":{"bus":"virtio"}},{"name":"c","disk":{"bus":"virtio"}}]}},
			  "volumes":[{"name":"a","dataVolume":{"name":"vol-dv-new"}},{"name":"b","dataVolume":{"name":"vol-dv-old"}},{"name":"c","persistentVolumeClaim":{"claimName":"vol-dv-unread"}}]}}},"status":{"printableStatus":"Stopped"}}`,
			// A volume kept in the VM when it was hot-plugged, one that is only on the instance, and a data volume kept hot-pluggable.
			`{"metadata":{"name":"vol-hotplug","namespace":"vol"},"spec":{"runStrategy":"Always","template":{"spec":{"domain":{"cpu":{"cores":2},"memory":{"guest":"4Gi"},"devices":{"disks":[
			   {"name":"root","disk":{"bus":"virtio"}},{"name":"kept","disk":{"bus":"scsi"}},{"name":"kept-dv","disk":{"bus":"scsi"}}]}},
			  "volumes":[{"name":"root","persistentVolumeClaim":{"claimName":"vol-hotplug-root"}},{"name":"kept","persistentVolumeClaim":{"claimName":"vol-hotplug-kept","hotpluggable":true}},
			   {"name":"kept-dv","dataVolume":{"name":"vol-hotplug-kept-dv","hotpluggable":true}}]}}},"status":{"printableStatus":"Running"}}`,
		},
		vmis: []string{
			`{"metadata":{"name":"vol-types","namespace":"vol"},"spec":{"domain":{"cpu":{"cores":2,"model":"host-model"},"memory":{"guest":"4Gi"},"devices":{"disks":[
			   {"name":"img","disk":{"bus":"virtio"},"bootOrder":1},{"name":"boot","cdrom":{"bus":"sata"},"bootOrder":2},{"name":"raw","lun":{"bus":"scsi"}},
			   {"name":"scratch","disk":{"bus":"virtio"},"cache":"none","io":"native","dedicatedIOThread":true},{"name":"cloudinit","disk":{"bus":"virtio"}}]}},
			  "volumes":[{"name":"img","dataVolume":{"name":"vol-types-img"}},{"name":"boot","containerDisk":{"image":"quay.io/containerdisks/fedora:42"}},
			   {"name":"raw","hostDisk":{"path":"/var/disks/raw.img","type":"DiskOrCreate"}},{"name":"scratch","emptyDisk":{"capacity":"2Gi"}},{"name":"cloudinit","cloudInitNoCloud":{}}]},
			 "status":{"nodeName":"node-1","phase":"Running","volumeStatus":[{"name":"img","target":"vda","persistentVolumeClaimInfo":{"claimName":"vol-types-img","capacity":{"storage":"32Gi"},"requests":{"storage":"30Gi"},"accessModes":["ReadWriteMany"],"volumeMode":"Block"}},
			   {"name":"cloudinit","target":"vdb","size":1048576}]}}`,
			`{"metadata":{"name":"vol-hotplug","namespace":"vol"},"spec":{"domain":{"cpu":{"cores":2,"model":"host-model"},"memory":{"guest":"4Gi"},"devices":{"disks":[
			   {"name":"root","disk":{"bus":"virtio"}},{"name":"kept","disk":{"bus":"scsi"}},{"name":"kept-dv","disk":{"bus":"scsi"}},{"name":"gone","disk":{"bus":"scsi"}},{"name":"gone-pvc","disk":{"bus":"scsi"}}]}},
			  "volumes":[{"name":"root","persistentVolumeClaim":{"claimName":"vol-hotplug-root"}},{"name":"kept","persistentVolumeClaim":{"claimName":"vol-hotplug-kept","hotpluggable":true}},
			   {"name":"kept-dv","dataVolume":{"name":"vol-hotplug-kept-dv","hotpluggable":true}},
			   {"name":"gone","dataVolume":{"name":"vol-hotplug-gone","hotpluggable":true}},{"name":"gone-pvc","persistentVolumeClaim":{"claimName":"vol-hotplug-gone-pvc","hotpluggable":true}}]},
			 "status":{"nodeName":"node-2","phase":"Running","volumeStatus":[{"name":"root","target":"vda","persistentVolumeClaimInfo":{"claimName":"vol-hotplug-root","capacity":{"storage":"20Gi"}}},
			   {"name":"kept","target":"sda","hotplugVolume":{"attachPodName":"hp-volume-aaaaa","attachPodUID":"00000000-0000-4000-8000-000000000001"},"persistentVolumeClaimInfo":{"claimName":"vol-hotplug-kept","capacity":{"storage":"10Gi"}}},
			   {"name":"kept-dv","target":"sdb","hotplugVolume":{"attachPodName":"hp-volume-bbbbb"}},
			   {"name":"gone","target":"sdc","hotplugVolume":{"attachPodName":"hp-volume-ccccc"},"persistentVolumeClaimInfo":{"claimName":"vol-hotplug-gone","capacity":{"storage":"5Gi"},"accessModes":["ReadWriteOnce"],"volumeMode":"Block"}},
			   {"name":"gone-pvc","target":"sdd","hotplugVolume":{"attachPodName":"hp-volume-ddddd"}}]}}`,
		},
		pvcs: []string{
			`{"metadata":{"name":"vol-types-img","namespace":"vol"},"spec":{"storageClassName":"ocs-storagecluster-ceph-rbd-virtualization","accessModes":["ReadWriteMany"],"volumeMode":"Block","resources":{"requests":{"storage":"30Gi"}}},"status":{"phase":"Bound","capacity":{"storage":"32Gi"}}}`,
			// Still binding: no capacity yet, so the size that was asked for.
			`{"metadata":{"name":"vol-binding-root","namespace":"vol"},"spec":{"storageClassName":"ibmc-vpc-block-10iops-tier","accessModes":["ReadWriteOnce"],"volumeMode":"Block","resources":{"requests":{"storage":"50Gi"}}},"status":{"phase":"Pending"}}`,
			`{"metadata":{"name":"vol-hotplug-root","namespace":"vol"},"spec":{"storageClassName":"ocs-storagecluster-ceph-rbd-virtualization","accessModes":["ReadWriteMany"],"volumeMode":"Block","resources":{"requests":{"storage":"20Gi"}}},"status":{"phase":"Bound","capacity":{"storage":"20Gi"}}}`,
			`{"metadata":{"name":"vol-hotplug-kept","namespace":"vol"},"spec":{"storageClassName":"ocs-storagecluster-ceph-rbd-virtualization","accessModes":["ReadWriteMany"],"volumeMode":"Block","resources":{"requests":{"storage":"10Gi"}}},"status":{"phase":"Bound","capacity":{"storage":"10Gi"}}}`,
		},
		datavolumes: []string{
			`{"metadata":{"name":"vol-dv-new","namespace":"vol"},"spec":{"storage":{"storageClassName":"ocs-storagecluster-ceph-rbd-virtualization","volumeMode":"Block","accessModes":["ReadWriteMany"],"resources":{"requests":{"storage":"15Gi"}}}},"status":{"phase":"ImportInProgress"}}`,
			`{"metadata":{"name":"vol-dv-old","namespace":"vol"},"spec":{"pvc":{"storageClassName":"legacy-class","volumeMode":"Filesystem","accessModes":["ReadWriteOnce"],"resources":{"requests":{"storage":"12Gi"}}}},"status":{"phase":"WaitForFirstConsumer"}}`,
		},
	}

	edgeCases["tuning"] = edge{
		clusterInstancetypes: []string{
			`{"metadata":{"name":"pinned.large"},"spec":{"cpu":{"guest":4,"dedicatedCPUPlacement":true,"isolateEmulatorThread":true,"numa":{"guestMappingPassthrough":{}}},"memory":{"guest":"8Gi","hugepages":{"pageSize":"2Mi"}}}}`,
		},
		vms: []string{
			// Everything set by the VM itself, and the instance started with it.
			`{"metadata":{"name":"pinned","namespace":"tune"},"spec":{"runStrategy":"Always","template":{"spec":{"domain":{
			   "cpu":{"sockets":1,"cores":4,"threads":1,"maxSockets":4,"model":"Cascadelake-Server","dedicatedCpuPlacement":true,"isolateEmulatorThread":true,"numa":{"guestMappingPassthrough":{}}},
			   "memory":{"guest":"8Gi","maxGuest":"16Gi","hugepages":{"pageSize":"1Gi"}},"resources":{"requests":{"cpu":"4","memory":"8Gi"},"limits":{"cpu":"4","memory":"8Gi"}}}}}},"status":{"printableStatus":"Running"}}`,
			// Sized and pinned by an instance type that can be read.
			`{"metadata":{"name":"typed-pinned","namespace":"tune"},"spec":{"runStrategy":"Halted","instancetype":{"name":"pinned.large"},"template":{"spec":{"domain":{}}}},"status":{"printableStatus":"Stopped"}}`,
			// Asks only for a little, and sets no topology.
			`{"metadata":{"name":"small-request","namespace":"tune"},"spec":{"runStrategy":"Halted","template":{"spec":{"domain":{"resources":{"requests":{"cpu":"500m","memory":"512Mi"}}}}}},"status":{"printableStatus":"Stopped"}}`,
			// Names an instance type that is not there.
			`{"metadata":{"name":"unreadable-type","namespace":"tune"},"spec":{"runStrategy":"Halted","instancetype":{"name":"deleted-type"},"template":{"spec":{"domain":{}}}},"status":{"printableStatus":"Stopped"}}`,
		},
		vmis: []string{
			`{"metadata":{"name":"pinned","namespace":"tune"},"spec":{"domain":{
			   "cpu":{"sockets":1,"cores":4,"threads":1,"maxSockets":4,"model":"Cascadelake-Server","dedicatedCpuPlacement":true,"isolateEmulatorThread":true,"numa":{"guestMappingPassthrough":{}}},
			   "memory":{"guest":"8Gi","maxGuest":"16Gi","hugepages":{"pageSize":"1Gi"}},"resources":{"requests":{"cpu":"4","memory":"8Gi"},"limits":{"cpu":"4","memory":"8Gi"}}}},
			  "status":{"nodeName":"node-1","phase":"Running","currentCPUTopology":{"sockets":1,"cores":4,"threads":1},"memory":{"guestCurrent":"8Gi","guestRequested":"8Gi"}}}`,
		},
		kubevirts: []string{
			`{"metadata":{"name":"kubevirt-kubevirt-hyperconverged","namespace":"openshift-cnv"},"spec":{"configuration":{"cpuModel":"Nehalem"}}}`,
		},
		hyperconverged: []string{
			`{"metadata":{"name":"kubevirt-hyperconverged","namespace":"openshift-cnv"},"spec":{"higherWorkloadDensity":{"memoryOvercommitPercentage":200}}}`,
		},
	}
}
