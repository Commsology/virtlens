package diagnostics

import "regexp"

// userinfo is the user name and password of a web address: scheme://user:pass@host.
var userinfo = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.\-]*://)[^/\s@"']*@`)

// withoutUserinfo takes the user name and password out of every web address in s.
func withoutUserinfo(s string) string { return userinfo.ReplaceAllString(s, "${1}") }

// tidy returns v without the annotations of any object in it (they hold free
// text that tools and people write: a password has been found in one) and
// without the user name and password of any web address in a string. Labels are
// kept. It builds a new value and leaves v as it was.
func tidy(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			if _, isMap := val.(map[string]any); k == "annotations" && isMap {
				continue
			}
			out[k] = tidy(val)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = tidy(val)
		}
		return out
	case string:
		return withoutUserinfo(x)
	}
	return v
}
