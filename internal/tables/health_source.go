package tables

import (
	"github.com/neil1taylor/virtlens/internal/health"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// The health checks that judge by a table read its rows from here, not from the
// snapshot, so the Health view and the table can never give two answers (an
// orphan is the PVC table's verdict, a full pool the storage class table's).
// Rows are built on each call: the health result is computed under the
// snapshot's memo lock, so this cannot memoise on the same snapshot.
func init() { health.TableSource = healthTable }

func healthTable(s *snapshot.Snapshot, id string) health.Table {
	t, ok := Get(id)
	if !ok {
		return health.Table{}
	}
	st := t.State(s)
	switch st.Kind {
	case StateNotInstalled:
		return health.Table{State: health.TableNotInstalled, Message: st.Message}
	case StateRefused:
		return health.Table{State: health.TableRefused, Message: st.Message}
	}
	build := t.Rows
	if t.HealthRows != nil {
		build = t.HealthRows
	}
	rows := build(s)
	out := health.Table{State: health.TableOK, Message: st.Message, Rows: make([]map[string]any, len(rows))}
	if st.Kind == StatePartial {
		out.State = health.TablePartial
	}
	for i, r := range rows {
		out.Rows[i] = r.Cells
	}
	return out
}
