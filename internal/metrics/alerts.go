package metrics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"time"
)

// AlertsID names, in a sample and in a fixture bundle, the answer of Alertmanager
// to the question "which virtualization alerts are there". The answer holds only
// the labels and the state of each alert, so a fixture carries nothing else.
const AlertsID = "m19-alertmanager"

// FiringAlert is one alert name that is firing, with how many instances. Suppressed
// counts the instances of the same alert, severity and impact that a silence or an
// inhibition holds back: they are not in Count.
type FiringAlert struct {
	Name, Severity, HealthImpact string
	Count, Suppressed            int
}

// alertInstance is the part of an Alertmanager alert VirtLens keeps, in the shape a
// recorded answer holds: the labels under "metric", as a Prometheus series has them
// (a fixture's sanitiser treats them as the platform's vocabulary), and the state.
type alertInstance struct {
	Metric map[string]string `json:"metric"`
	State  string            `json:"state"`
}

// alertmanagerAlert is one alert as Alertmanager's API gives it; only these fields are read.
type alertmanagerAlert struct {
	Labels map[string]string `json:"labels"`
	Status struct {
		State string `json:"state"`
	} `json:"status"`
}

// keptLabels are the labels of an alert the checks use.
var keptLabels = []string{"alertname", "severity", "operator_health_impact", "kubernetes_operator_part_of"}

// parseAlertmanager reads Alertmanager's list of alerts and keeps the
// virtualization ones (those that name an operator health impact or belong to
// KubeVirt), each reduced to the labels the checks use and its state.
func parseAlertmanager(raw json.RawMessage) ([]alertInstance, error) {
	var all []alertmanagerAlert
	if err := json.Unmarshal(raw, &all); err != nil || all == nil {
		return nil, errors.New("the answer was not understood: it is not a list of alerts")
	}
	out := []alertInstance{}
	for _, a := range all {
		if a.Labels["operator_health_impact"] == "" && a.Labels["kubernetes_operator_part_of"] != "kubevirt" {
			continue
		}
		kept := alertInstance{Metric: map[string]string{}, State: a.Status.State}
		for _, l := range keptLabels {
			if v, ok := a.Labels[l]; ok {
				kept.Metric[l] = v
			}
		}
		out = append(out, kept)
	}
	return out, nil
}

// parseRecordedAlerts reads the answer a sample keeps, as parseAlertmanager made it.
func parseRecordedAlerts(raw json.RawMessage) ([]alertInstance, error) {
	var out []alertInstance
	if err := json.Unmarshal(raw, &out); err != nil || out == nil {
		return nil, errors.New("not a recorded list of alerts")
	}
	return out, nil
}

// AlertsRead says Alertmanager was asked and answered, even with no alerts. A
// sample that is loading, unreachable or recorded without the answer has not.
func (s *Sample) AlertsRead() bool { return s != nil && s.alertsRead }

// AlertsProblem says why the alerts were not read, in a sentence, or "" when the
// sample holds no reason (they were read, or the sample never asked).
func (s *Sample) AlertsProblem() string {
	if s == nil {
		return ""
	}
	return s.alertsWhy
}

// FiringAlerts lists the virtualization alerts that are firing now, by name, each
// with how many instances fire. An instance a silence or an inhibition holds back
// is not firing: it is counted apart, and an alert with none left is not listed.
// Nothing is listed when Alertmanager was not read; AlertsRead says which.
func (s *Sample) FiringAlerts() []FiringAlert {
	if !s.AlertsRead() {
		return nil
	}
	type key struct{ name, severity, impact string }
	groups := map[key]*FiringAlert{}
	for _, a := range s.alerts {
		k := key{a.Metric["alertname"], a.Metric["severity"], a.Metric["operator_health_impact"]}
		g := groups[k]
		if g == nil {
			g = &FiringAlert{Name: k.name, Severity: k.severity, HealthImpact: k.impact}
			groups[k] = g
		}
		if a.State == "active" {
			g.Count++
		} else {
			g.Suppressed++
		}
	}
	var out []FiringAlert
	for _, g := range groups {
		if g.Count > 0 {
			out = append(out, *g)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		if out[i].Severity != out[j].Severity {
			return out[i].Severity < out[j].Severity
		}
		return out[i].HealthImpact < out[j].HealthImpact
	})
	return out
}

// readAlerts asks Alertmanager, with the user's own token and by GET, for the
// alerts it holds, and returns the virtualization ones as the recorded answer.
// When it cannot, the body is nil and why says so in a sentence.
func (f *Fetcher) readAlerts(ctx context.Context, req Request, timeout time.Duration) (body json.RawMessage, why string) {
	if !req.AlertsAllowed {
		return nil, "You may not read Alertmanager (the right is get on alertmanagers/api, named main, in openshift-monitoring), and a silence can be seen only there, so no alert is shown as firing."
	}
	base := f.o.AlertmanagerURL
	if base == "" {
		if req.DiscoverAlerts == nil {
			return nil, "VirtLens has no address for Alertmanager. Give one with --alertmanager-url. Without it no alert is shown as firing."
		}
		var err error
		if base, err = req.DiscoverAlerts(ctx); err != nil {
			return nil, "VirtLens could not find the alertmanager-main route (" + err.Error() + "). Give the address of Alertmanager with --alertmanager-url. Without it no alert is shown as firing."
		}
	}
	if w := checkURLOf("Alertmanager", "--alertmanager-url", base); w != "" {
		return nil, w
	}
	v := url.Values{"active": {"true"}, "silenced": {"true"}, "inhibited": {"true"}, "unprocessed": {"false"}}
	raw, err := f.get(ctx, base, "/api/v2/alerts", v, req.Token, timeout)
	if err != nil {
		return nil, alertmanagerProblem(err)
	}
	kept, err := parseAlertmanager(raw)
	if err != nil {
		return nil, "Alertmanager answered, but " + err.Error() + ". No alert is shown as firing."
	}
	out, _ := json.Marshal(kept)
	return out, ""
}

func alertmanagerProblem(err error) string {
	var r refusedError
	switch {
	case errors.As(err, &r):
		return fmt.Sprintf("Alertmanager refused your token (HTTP %d). Your account may lack the right to read it, and a silence can be seen only there, so no alert is shown as firing.", r.status)
	case errors.Is(err, context.DeadlineExceeded):
		return "Alertmanager did not answer in time, so no alert is shown as firing."
	}
	return "Alertmanager did not answer: " + cleanTransportError(err) + ". No alert is shown as firing."
}
