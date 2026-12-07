package fixtures

import "github.com/neil1taylor/virtlens/internal/snapshot"

// WithoutContent returns a deep copy of o without the content a fixture never
// holds: cloud-init and sysprep content (the key stays, so the volume is still
// seen to exist), the references to their Secrets, access credentials, managed
// fields, a data volume source's request headers, the data of a ConfigMap or
// Secret and the environment of every container. The diagnostics bundle uses it
// so that its exclusions are the fixtures' exclusions. Nothing is renamed.
func WithoutContent(o snapshot.Object) snapshot.Object {
	m := map[string]any(o)
	out := strip(m, "").(map[string]any)
	if k, _ := m["kind"].(string); k == "ConfigMap" || k == "Secret" {
		delete(out, "data")
		delete(out, "binaryData")
		delete(out, "stringData")
	}
	return snapshot.Object(out)
}

// containerLists name the lists whose elements are containers.
var containerLists = map[string]bool{"containers": true, "initContainers": true, "ephemeralContainers": true}

func strip(v any, key string) any {
	switch x := v.(type) {
	case map[string]any:
		if emptiedKeys[key] {
			return map[string]any{}
		}
		out := make(map[string]any, len(x))
		for k, val := range x {
			if dropKeys[k] {
				continue
			}
			out[k] = strip(val, k)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = strip(val, key)
			if c, ok := out[i].(map[string]any); ok && containerLists[key] {
				delete(c, "env")
				delete(c, "envFrom")
			}
		}
		return out
	}
	return v
}
