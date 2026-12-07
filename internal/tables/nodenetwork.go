package tables

import (
	"crypto/sha256"
	"fmt"
	"net/netip"
	"regexp"
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// nodeNetworkTable is "nodeNetwork" in data-model.md: a NodeNetworkConfiguration-
// Policy and what it did on each node. One row per enactment (policy and node);
// a policy with no enactment is one row of its own.
func nodeNetworkTable() Table {
	return Table{
		ID:    "nodeNetwork",
		Title: "Node network policies",
		About: "One row per enactment of a NodeNetworkConfigurationPolicy on a node. A policy that has no enactment is one row of its own. The table shows what each node network policy did on each node.",
		Columns: []Column{
			{Key: "policy", Search: SearchText, Label: "Policy", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The NodeNetworkConfigurationPolicy, which sets the network of every node its selector matches.",
				Source:  "NodeNetworkConfigurationPolicy metadata.name. For an enactment whose policy is not among the policies read, the enactment's label nmstate.io/policy.",
				Unknown: "When an enactment has no nmstate.io/policy label, and when you may not list the policies (the name is then hidden)."},
			{Key: "node", Label: "Node", Type: TypeLink, Default: true, Filter: FilterEnum, Sort: true, LinkTable: "nodes", LinkColumn: "name",
				Help:    "The node the enactment applies the policy to. Empty for a policy that has no enactment yet, or when enactments could not be read.",
				Source:  "The enactment's label nmstate.io/node; if that is missing, the enactment's name with the ending of a dot and the policy name taken off.",
				Unknown: "For a policy row that has no enactment (not applied yet, or enactments could not be read), and when the enactment gives no node by either rule."},
			{Key: "status", Label: "Status", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The condition of the enactment that is true: Available, Progressing, Pending, Failing or Aborted. For a row with no enactment, the policy's own: Available, Progressing, Degraded or Ignored. Empty when none is true.",
				Source:  "The NodeNetworkConfigurationPolicyEnactment status.conditions entry whose status is True. If several are true, the first in this order wins: Failing, Aborted, Progressing, Pending, Available. For a policy row with no enactment, the policy's own status.conditions in this order: Degraded, Progressing, Ignored, Available.",
				Unknown: "When none of those conditions is true."},
			{Key: "policyStatus", Label: "Policy status", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The policy's own condition that is true, summing up all its nodes. Empty when the policy is gone or none is true.",
				Source:  "The policy's status.conditions entry whose status is True. If several are true, the first in this order wins: Degraded, Progressing, Ignored, Available.",
				Unknown: "When the policy is not among the policies read (only its enactment is), or when none of its conditions is true."},
			{Key: "message", Label: "Message", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "What NMState said about the condition that is true: why a node failed, for example.",
				Source:  "The message of the condition that decided Status, with every IP address and MAC address replaced by the word [address]. When you may not read the policy, a row with a message shows the words not shown: you cannot read the policy.",
				Unknown: "When no condition is true, or the condition has no message."},
			{Key: "lastChange", Label: "Last change", Type: TypeTime, Default: true, Filter: FilterNone, Sort: true,
				Help:    "When the condition that is true last changed.",
				Source:  "The lastTransitionTime of the condition that decided Status.",
				Unknown: "When no condition is true, or the condition has no lastTransitionTime."},
			{Key: "reason", Label: "Reason", Type: TypeString, Filter: FilterEnum, Sort: true,
				Help:    "The reason the condition that decided Status gives.",
				Source:  "The reason field of the condition that decided Status.",
				Unknown: "When no condition is true, or the condition gives no reason."},
			{Key: "interfaces", Label: "Interfaces", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The interfaces the policy sets, as name (type). Their addresses and routes are not read.",
				Source:  "NodeNetworkConfigurationPolicy spec.desiredState.interfaces[], each as name (type), or the name alone when it has no type.",
				Unknown: "When the policy sets no interfaces, and when the policy is not among the policies read."},
			{Key: "bridgeMappings", Label: "Bridge mappings", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "The OVN bridge mappings the policy sets, as physical network: bridge. A localnet network names a physical network, and its bridge is the one mapped to it here.",
				Source:  "NodeNetworkConfigurationPolicy spec.desiredState.ovn.bridge-mappings[], each entry that has a localnet as localnet: bridge.",
				Unknown: "When the policy sets no bridge mapping, and when the policy is not among the policies read."},
			{Key: "nodeSelector", Label: "Node selector", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "The labels a node needs for the policy to apply to it.",
				Source:  "NodeNetworkConfigurationPolicy spec.nodeSelector, each label as key=value (the key alone when the value is empty), in key order.",
				Unknown: "When the policy sets no node selector, and when the policy is not among the policies read."},
		},
		Needs: snapshot.ResNNCPs,
		Also:  []string{snapshot.ResNNCEs},
		Rows:  nodeNetworkRows,
	}
}

// Conditions in the order they win when more than one is true: a failure over
// everything, then progress, then waiting, then done.
var (
	enactmentPrecedence = []string{"Failing", "Aborted", "Progressing", "Pending", "Available"}
	policyPrecedence    = []string{"Degraded", "Progressing", "Ignored", "Available"}
)

// trueCondition is the condition of the object that is true and ranks first.
func trueCondition(o snapshot.Object, precedence []string) snapshot.Object {
	var best snapshot.Object
	rank := len(precedence)
	for _, c := range o.List("status", "conditions") {
		if c.Str("status") != "True" {
			continue
		}
		for i, t := range precedence {
			if c.Str("type") == t && i < rank {
				best, rank = c, i
			}
		}
	}
	return best
}

func conditionCells(c snapshot.Object) (status, message, reason, at Cell) {
	if c == nil {
		return nil, nil, nil, nil
	}
	return nilIfEmpty(c.Str("type")), nilIfEmpty(redactAddresses(c.Str("message"))), nilIfEmpty(c.Str("reason")), nilIfEmpty(c.Str("lastTransitionTime"))
}

var (
	macText       = regexp.MustCompile(`(?i)\b[0-9a-f]{2}(?:[:-][0-9a-f]{2}){5}\b`)
	addressCandid = regexp.MustCompile(`[0-9A-Fa-f:.]{2,}(?:/[0-9]{1,3})?`)
)

// redactAddresses replaces the IP and MAC addresses in a condition message with
// [address]. NMState puts a node's addresses, MACs and routes in the errors it
// reports, and a message is shown to every user who may read the table.
func redactAddresses(msg string) string {
	msg = macText.ReplaceAllString(msg, "[address]")
	return addressCandid.ReplaceAllStringFunc(msg, func(t string) string {
		host, _, _ := strings.Cut(t, "/")
		if _, err := netip.ParseAddr(host); err == nil {
			return "[address]"
		}
		return t
	})
}

func nodeNetworkRows(s *snapshot.Snapshot) []Row {
	if s == nil {
		return nil
	}
	byPolicy := map[string][]snapshot.Object{}
	policyOf := func(e snapshot.Object) string {
		return e.Str("metadata", "labels", "nmstate.io/policy")
	}
	for _, e := range s.Of(snapshot.ResNNCEs) {
		byPolicy[policyOf(e)] = append(byPolicy[policyOf(e)], e)
	}
	var rows []Row
	seen := map[string]bool{}
	// A policy's enactments are read only when they were: with none read the
	// policy is one row, and its node is not known.
	policiesRefused := s.Refused(snapshot.ResNNCPs)
	enactmentsRead := !s.IsMissing(snapshot.ResNNCEs) && !s.Refused(snapshot.ResNNCEs)
	for _, p := range s.Of(snapshot.ResNNCPs) {
		name := p.Str("metadata", "name")
		seen[name] = true
		pc := trueCondition(p, policyPrecedence)
		policyStatus, _, _, _ := conditionCells(pc)
		shared := map[string]Cell{
			"policy": name, "policyStatus": policyStatus,
			"interfaces": nilIfEmpty(policyInterfaces(p)), "bridgeMappings": nilIfEmpty(policyMappings(p)), "nodeSelector": nilIfEmpty(policySelector(p)),
		}
		enactments := byPolicy[name]
		if !enactmentsRead || len(enactments) == 0 {
			status, msg, reason, at := conditionCells(pc)
			c := copyCells(shared)
			c["node"], c["status"], c["message"], c["reason"], c["lastChange"] = nil, status, msg, reason, at
			rows = append(rows, Row{ID: "policy/" + name, Cells: c})
			continue
		}
		for _, e := range enactments {
			rows = append(rows, enactmentRow(e, name, false, shared))
		}
	}
	// Enactments of a policy that is gone, or that name no policy.
	for _, e := range s.Of(snapshot.ResNNCEs) {
		if p := policyOf(e); p == "" || !seen[p] {
			rows = append(rows, enactmentRow(e, p, policiesRefused, map[string]Cell{"policy": nilIfEmpty(p)}))
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	return rows
}

func copyCells(m map[string]Cell) map[string]Cell {
	out := make(map[string]Cell, len(m)+5)
	for k, v := range m {
		out[k] = v
	}
	return out
}

// enactmentRow is one policy applied to one node. The node is read from the
// enactment's nmstate.io/node label, else from its name, <node>.<policy>.
//
// When the user was refused the policies, the policy's name is not shown, and the
// row's id (which holds it) is a hash of the enactment's name: the name was not
// theirs to read.
func enactmentRow(e snapshot.Object, policy string, hidePolicy bool, shared map[string]Cell) Row {
	name := e.Str("metadata", "name")
	node := e.Str("metadata", "labels", "nmstate.io/node")
	if node == "" && policy != "" {
		if n, ok := strings.CutSuffix(name, "."+policy); ok {
			node = n
		}
	}
	status, msg, reason, at := conditionCells(trueCondition(e, enactmentPrecedence))
	c := copyCells(shared)
	c["node"], c["status"], c["message"], c["reason"], c["lastChange"] = nilIfEmpty(node), status, msg, reason, at
	if hidePolicy {
		c["policy"] = nil
		if msg != nil {
			c["message"] = "not shown: you cannot read the policy" // it can name the policy
		}
		name = fmt.Sprintf("enactment/%x", sha256.Sum256([]byte(name)))[:21]
	}
	return Row{ID: name, Cells: c}
}

func policyInterfaces(p snapshot.Object) string {
	var out []string
	for _, i := range p.List("spec", "desiredState", "interfaces") {
		switch n, t := i.Str("name"), i.Str("type"); {
		case n != "" && t != "":
			out = append(out, n+" ("+t+")")
		case n != "":
			out = append(out, n)
		}
	}
	return strings.Join(out, ", ")
}

func policyMappings(p snapshot.Object) string {
	var out []string
	for _, m := range p.List("spec", "desiredState", "ovn", "bridge-mappings") {
		if m.Str("localnet") != "" {
			out = append(out, m.Str("localnet")+": "+m.Str("bridge"))
		}
	}
	return strings.Join(out, ", ")
}

// policySelector is key=value for each label, or just the key for an empty
// value, in key order.
func policySelector(p snapshot.Object) string {
	sel := p.Map("spec", "nodeSelector")
	keys := make([]string, 0, len(sel))
	for k := range sel {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []string
	for _, k := range keys {
		if v, _ := sel[k].(string); v != "" {
			out = append(out, k+"="+v)
		} else {
			out = append(out, k)
		}
	}
	return strings.Join(out, ", ")
}
