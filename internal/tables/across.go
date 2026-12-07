package tables

import "github.com/neil1taylor/virtlens/internal/snapshot"

// ClusterColumnKey is the key of the Cluster column, and of the cell that names
// a row's cluster in rows read from several clusters.
const ClusterColumnKey = "cluster"

// ClusterColumn is the one definition of the Cluster column. No registry table
// holds it: a table gains it through WithCluster, and only when it is read
// across clusters, so a single-cluster server shows and exports what it always did.
func ClusterColumn() Column {
	return Column{
		Key: ClusterColumnKey, Label: ClusterColumnLabel, Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
		Help:    "The cluster the row was read from: the name in the clusters file.",
		Source:  "The name configured for the cluster in the clusters file. The server adds it to each row when it reads several clusters; no cluster object holds it.",
		Unknown: "Never. Every row carries the name of the cluster it was read from.",
	}
}

// WithCluster is the table with the Cluster column first. The receiver is not changed.
func (t Table) WithCluster() Table {
	cols := make([]Column, 0, len(t.Columns)+1)
	cols = append(cols, ClusterColumn())
	t.Columns = append(cols, t.Columns...)
	return t
}

// ClusterPart is one cluster's snapshot, as one user may read it, with the cluster's identity.
type ClusterPart struct {
	Info ClusterInfo // Name is the configured name
	Snap *snapshot.Snapshot
}

// rowsAcross builds each part's rows with the cluster named in each row's cell
// and in its ID, so a VM of the same name in two clusters stays two rows. A
// cluster that has no part contributes no rows.
func (t Table) rowsAcross(parts []ClusterPart) []Row {
	var all []Row
	for _, p := range parts {
		for _, r := range t.Rows(p.Snap) {
			cells := make(map[string]Cell, len(r.Cells)+1)
			for k, v := range r.Cells {
				cells[k] = v
			}
			cells[ClusterColumnKey] = p.Info.Name
			all = append(all, Row{ID: p.Info.Name + "/" + r.ID, Cells: cells})
		}
	}
	return all
}

// RunAcross is Run over the rows of several clusters. The receiver should be a
// table WithCluster, so the query may filter, sort and search by cluster.
func (t Table) RunAcross(parts []ClusterPart, q Query) Result {
	return t.runOver(t.rowsAcross(parts), q)
}

// SelectAcross is Select over the rows of several clusters.
func (t Table) SelectAcross(parts []ClusterPart, q Query) []Row {
	return t.selectFrom(t.rowsAcross(parts), q)
}
