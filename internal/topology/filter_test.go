package topology

import (
	"net/url"
	"testing"

	"github.com/neil1taylor/virtlens/internal/tables"
)

func TestAFilterValueWithACommaOrBackslashIsEscapedAsTheTableAPIReadsIt(t *testing.T) {
	if got, want := filter("name", `a,b\c`), `name:eq:a\,b\\c`; got != want {
		t.Fatalf("%s, want %s", got, want)
	}
	vms, _ := tables.Get("vms")
	q, err := tables.ParseQuery(vms, url.Values{"filter": {filter("name", `a,b\c`)}})
	if err != nil || len(q.Filters) != 1 || len(q.Filters[0].Values) != 1 || q.Filters[0].Values[0] != `a,b\c` {
		t.Fatalf("%+v %v", q, err)
	}
}
