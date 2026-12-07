package metrics

import (
	"math"
	"sort"
)

// FileSystem is one guest file system as the virt-handler's metrics give it.
// A size with no series is nil, never 0.
type FileSystem struct {
	Disk       string
	MountPoint string
	Type       string
	Capacity   *int64
	Used       *int64
}

// FileSystems are the guest file systems of one VM that the sample holds series
// for, in mount point order. Empty when the sample is nil or unreachable or holds
// none for the VM; that is not a VM with no file systems.
func (s *Sample) FileSystems(namespace, vm string) []FileSystem {
	if s == nil || s.State == Unreachable {
		return nil
	}
	type key struct{ disk, mount, typ string }
	byKey := map[key]*FileSystem{}
	var order []key
	add := func(id string, set func(f *FileSystem, v int64)) {
		for _, x := range s.series[id] {
			l := x.labels
			if l["namespace"] != namespace || l["name"] != vm {
				continue
			}
			k := key{l["disk_name"], l["mount_point"], l["file_system_type"]}
			f := byKey[k]
			if f == nil {
				f = &FileSystem{Disk: k.disk, MountPoint: k.mount, Type: k.typ}
				byKey[k] = f
				order = append(order, k)
			}
			set(f, int64(math.Round(x.value)))
		}
	}
	add("m10-fs-capacity", func(f *FileSystem, v int64) { f.Capacity = &v })
	add("m10-fs-used", func(f *FileSystem, v int64) { f.Used = &v })
	out := make([]FileSystem, 0, len(order))
	for _, k := range order {
		out = append(out, *byKey[k])
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].MountPoint != out[j].MountPoint {
			return out[i].MountPoint < out[j].MountPoint
		}
		return out[i].Disk < out[j].Disk
	})
	return out
}
