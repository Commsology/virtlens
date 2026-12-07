package demo

import (
	"encoding/json"
	"fmt"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// BundleWithNodes is the demo bundle on a cluster of n nodes, with a reading of
// each node's real CPU and memory use. The demo's own VMs are spread over the
// nodes in turn, so every node holds a few. It exists to test views at a size
// the six-node demo does not reach.
//
// Node i (counting from 0) uses (i mod 10) tenths of its CPU and 5 % more than
// that of its memory, both plus 3 %, so every band of the load chart is used and
// nodes 8, 9, 18, 19 and so on are at 83 % and 93 % CPU.
func BundleWithNodes(seed int64, n int) *fixtures.Bundle {
	b := Bundle(seed)
	for li := range b.Lists {
		switch b.Lists[li].ID() {
		case snapshot.ResNodes:
			template := b.Lists[li].Items[0]
			items := make([]snapshot.Object, n)
			for i := range items {
				items[i] = cloneObject(template)
				name := fmt.Sprintf("node-%d", i+1)
				items[i]["metadata"].(map[string]any)["name"] = name
				items[i]["metadata"].(map[string]any)["labels"].(map[string]any)["kubernetes.io/hostname"] = name
				items[i]["status"].(map[string]any)["addresses"] = []any{map[string]any{"type": "Hostname", "address": name}}
			}
			b.Lists[li].Items = items
		case snapshot.ResVMIs:
			for i, vmi := range b.Lists[li].Items {
				if _, ok := vmi["status"].(map[string]any)["nodeName"]; ok {
					vmi["status"].(map[string]any)["nodeName"] = fmt.Sprintf("node-%d", i%n+1)
				}
			}
		}
	}
	cpu, mem := `{"status":"success","data":{"resultType":"vector","result":[`, `{"status":"success","data":{"resultType":"vector","result":[`
	for i := 0; i < n; i++ {
		sep := map[bool]string{true: "", false: ","}[i == 0]
		load := float64(i%10)/10 + 0.03
		cpu += fmt.Sprintf(`%s{"metric":{"instance":"node-%d"},"value":[1795142338.781,"%.2f"]}`, sep, i+1, load)
		mem += fmt.Sprintf(`%s{"metric":{"instance":"node-%d"},"value":[1795142338.781,"%.2f"]}`, sep, i+1, min(load+0.05, 0.99))
	}
	b.Prometheus = map[string]json.RawMessage{
		"m11-node-cpu": json.RawMessage(cpu + "]}}"),
		"m12-node-mem": json.RawMessage(mem + "]}}"),
	}
	return b
}

func cloneObject(o snapshot.Object) snapshot.Object {
	raw, err := json.Marshal(o)
	if err != nil {
		panic(err)
	}
	var out snapshot.Object
	if err := json.Unmarshal(raw, &out); err != nil {
		panic(err)
	}
	return out
}
