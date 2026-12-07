package manualgen

import "fmt"

// The terms and the next steps of the generated pages. They are written here, with the rest of the generator, so
// every page of a group defines the same word in the same way and ends with the same links.

var (
	termDash     = term{"Dash", "how an empty cell looks (`–`). It means that the value is not known, or that there is nothing to show. It is never 0."}
	termNotKnown = term{"not known", "VirtLens could not find out the value, for example because your rights do not allow it to read the object. The cell or the table says why."}
	termNone     = term{"None", "there is nothing to show, for example a VM that has no backup."}
	termKey      = term{"Key", "the short name of a column, such as `status`. A filter and a search token use it."}
)

var tablesIndexTerms = []term{
	{"Table", "a list of one kind of object, such as virtual machines or nodes. Each table has a page in this reference."},
	{"Column", "one value shown for every row of a table. The page of the table says where each column gets its value."},
	termDash, termNotKnown, termNone,
}

var reportsIndexTerms = []term{
	{"Report", "a table with a short summary of its rows."},
	{"Card", "one number of a report's summary, such as how many VMs are covered by a backup."},
	{"List", "a short list of counts in a report's summary."},
	{"Threshold", "a line that a report draws, such as a percentage of memory in use. A flag of `virtlens serve` sets most of them."},
	termNotKnown,
}

var healthTerms = []term{
	{"Health check", "a rule that looks at the cluster snapshot and returns findings. VirtLens never answers healthy for what it could not read."},
	{"Finding", "the result of one check about one or more objects. It has a message, an impact and a fix."},
	{"Severity", "how serious a finding is: error, warning or info."},
	termNotKnown,
}

var commandLineTerms = []term{
	{"Command", "a word that follows `virtlens` and picks what the program does, such as `serve` or `export`."},
	{"Flag", "an option of a command, written `--name value`, or `--name` for a flag that is on or off."},
	{"Default", "the value a flag has when you do not give it."},
}

var apiTerms = []term{
	{"Route", "one operation of the API: an HTTP method and a path under `/api/v1`."},
	{"API contract", "the file `api/openapi.yaml`, which lists every route. The tests check every answer against it."},
	{"Signed-in user", "a person who signed in to VirtLens. A route that needs one answers 401 to a request with no sign-in."},
}

func tableTerms(needs string, rvtools bool) []term {
	out := []term{{"Row", "one line of the table. The first section of this page says what a row is."}}
	if needs != "" {
		out = append(out, term{"Resource", fmt.Sprintf("a kind of Kubernetes object, named by its plural name and API group, such as %s. VirtLens lists it with your own token.", code(needs))})
	}
	out = append(out, termKey, termDash, termNotKnown, termNone)
	if rvtools {
		out = append(out, term{"RVTools layout", "a workbook layout that tools built for RVTools can read. It is an export option, and the page names the RVTools sheet and heading of each value."})
	}
	return out
}

func reportTerms(thresholds bool) []term {
	out := []term{
		{"Report", "a table with a short summary of its rows."},
		{"Card", "one number of the report's summary."},
		{"List", "a short list of counts in the report's summary."},
	}
	if thresholds {
		out = append(out, term{"Threshold", "a line that the report draws. A flag of `virtlens serve` sets it, or the cluster does."})
	}
	return append(out, termNotKnown)
}

func commandTerms(hasFlags bool) []term {
	out := []term{{"Command", "a word that follows `virtlens` and picks what the program does."}}
	if hasFlags {
		out = append(out, term{"Flag", "an option of the command, written `--name value`, or `--name` for a flag that is on or off."},
			term{"Default", "the value a flag has when you do not give it."})
	}
	return out
}

var (
	nextSearch     = "[Filter a VirtLens table with key:value search tokens](search-tokens.md)"
	nextViews      = "[Save, import and share a view of a VirtLens table](saved-views.md)"
	nextDash       = "[Understand a dash or \"Not known\" in a VirtLens table](not-known.md)"
	nextDashCauses = "[Find why VirtLens shows Not known or a dash in a cell](troubleshoot-not-known.md)"
	nextExport     = "[Export the VirtLens inventory to an Excel workbook](tutorial-export-workbook.md)"
	nextReports    = "[Run the VirtLens reports and read their cards](tutorial-reports.md)"
	nextHealth     = "[Read the health findings of your cluster in VirtLens](tutorial-health-findings.md)"
	nextRules      = "[Add your own health checks to VirtLens with site rules](site-rules.md)"
	nextInstall    = "[Install, upgrade and remove VirtLens with Helm](install-with-helm.md)"
	nextPerms      = "[See what the VirtLens chart can read and change in a cluster](chart-permissions.md)"
)
