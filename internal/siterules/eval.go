package siterules

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/cel-go/common/types"

	"github.com/neil1taylor/virtlens/internal/health"
)

// run judges every row of the rule's table. A row the rule could not judge (the
// expression failed, ran over its cost, or the time ran out) gives no finding and
// is counted in a notice; it is never taken as fine.
func (r *rule) run(in health.Input, b *budget) health.Output {
	id := "SITE-" + strings.ToUpper(r.id)
	remaining := b.deadline.Sub(now())
	if remaining <= 0 {
		b.skipped++
		return health.Output{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), min(r.limits.TimePerRule, remaining))
	defer cancel()
	if health.TableSource == nil {
		return health.Output{}
	}
	t := health.TableSource(in.Snap, r.table)
	switch t.State {
	case health.TableOK, health.TablePartial:
	case health.TableRefused:
		msg := strings.TrimSpace(t.Message)
		if msg == "" {
			msg = "your rights do not allow reading it"
		}
		return health.Output{Notices: []string{fmt.Sprintf("%s was not checked. %s", id, msg)}}
	default:
		return health.Output{}
	}
	var out health.Output
	unknown, more := 0, 0
	firstReason := ""
	for _, row := range t.Rows {
		hit, err := r.judge(ctx, row)
		if err != nil {
			unknown++
			if firstReason == "" {
				firstReason = r.reason(ctx, err)
			}
			continue
		}
		if !hit {
			continue
		}
		if len(out.Findings) >= r.limits.FindingsPerRule {
			more++
			continue
		}
		out.Findings = append(out.Findings, r.finding(id, row))
	}
	if unknown > 0 {
		out.Notices = append(out.Notices, fmt.Sprintf("%s could not judge %d of %d rows of the %s table (first reason: %s), so they are not shown as healthy.", id, unknown, len(t.Rows), r.table, firstReason))
	}
	if more > 0 {
		out.Notices = append(out.Notices, fmt.Sprintf("%s lists the first %d rows it found and %d more are not listed.", id, r.limits.FindingsPerRule, more))
	}
	return out
}

// judge says whether the rule finds a problem in the row. The expression sees the
// row's known cells only: a cell that is not known is a key that is absent.
func (r *rule) judge(ctx context.Context, row map[string]any) (hit bool, err error) {
	defer func() {
		if p := recover(); p != nil {
			hit, err = false, fmt.Errorf("the expression stopped: %v", p)
		}
	}()
	if _, ok := row["name"].(string); !ok {
		return false, errors.New("the row has no name")
	}
	known := make(map[string]any, len(row))
	for k, v := range row {
		if v != nil {
			known[k] = v
		}
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	val, _, err := r.prog.ContextEval(ctx, map[string]any{"row": known})
	if err != nil {
		return false, err
	}
	b, ok := val.(types.Bool)
	if !ok {
		return false, fmt.Errorf("the expression gave %s, not true or false", val.Type().TypeName())
	}
	return bool(b), nil
}

func (r *rule) reason(ctx context.Context, err error) string {
	if ctx.Err() != nil {
		return fmt.Sprintf("the rule ran out of time (it may take %s, and all rules together %s)", r.limits.TimePerRule, r.limits.TotalTime)
	}
	return plain(err.Error())
}

func (r *rule) finding(id string, row map[string]any) health.Finding {
	ref := health.ObjectRef{Kind: r.objectKind, Name: row["name"].(string)}
	ref.Namespace, _ = row["namespace"].(string)
	return health.Finding{
		CheckID: id, Severity: r.severity, Kind: r.kind, Object: ref,
		Message: fill(r.message, row), Impact: fill(r.impact, row), Fix: fill(r.fix, row), DocURL: r.doc,
	}
}
