package siterules

import (
	"fmt"

	"github.com/google/cel-go/cel"
	celast "github.com/google/cel-go/common/ast"
	"github.com/google/cel-go/common/types"
)

// newEnv is the CEL environment every rule is compiled in. It holds CEL's
// standard library and one variable, row, a map of the row's known cells by
// column key. Nothing else is declared: there is no function that reads a file,
// the network, the clock or the cluster.
func newEnv(l Limits) (*cel.Env, error) {
	return cel.NewEnv(
		cel.Variable("row", cel.MapType(cel.StringType, cel.DynType)),
		cel.ParserExpressionSizeLimit(l.ExprBytes),
		cel.ParserRecursionLimit(recursionLimit),
	)
}

func compile(env *cel.Env, expr string, columns map[string]bool, table string, l Limits) (cel.Program, error) {
	if expr == "" {
		return nil, fmt.Errorf("the when expression is empty")
	}
	if n := len([]rune(expr)); n > l.ExprBytes {
		return nil, fmt.Errorf("the when expression is %d characters; the limit is %d", n, l.ExprBytes)
	}
	checked, iss := env.Compile(expr)
	if iss != nil && iss.Err() != nil {
		return nil, fmt.Errorf("the when expression does not compile: %s", iss.Err())
	}
	native := checked.NativeRep()
	root := celast.NavigateAST(native)
	switch root.Kind() {
	case celast.SelectKind:
		if !root.AsSelect().IsTestOnly() {
			return nil, fmt.Errorf("the when expression must give true or false; it gives a column's value")
		}
	case celast.IdentKind:
		return nil, fmt.Errorf("the when expression must give true or false")
	case celast.LiteralKind:
		if root.AsLiteral().Type() != types.BoolType {
			return nil, fmt.Errorf("the when expression must give true or false")
		}
	}
	if t := checked.OutputType(); t != cel.BoolType && t != cel.DynType {
		return nil, fmt.Errorf("the when expression must give true or false, not %s", t)
	}
	if bad := unknownColumns(native, columns); len(bad) > 0 {
		return nil, fmt.Errorf("the when expression reads %q, which is not a column of the table %q", bad[0], table)
	}
	prog, err := env.Program(checked, cel.CostLimit(l.CostPerRow), cel.InterruptCheckFrequency(100))
	if err != nil {
		return nil, fmt.Errorf("the when expression cannot be run: %w", err)
	}
	return prog, nil
}

// unknownColumns lists the columns the expression names, as row.x, has(row.x) or
// row['x'], that the table does not have. A misspelt column would otherwise make
// every row not known. A comprehension variable named row hides the table's row
// inside the comprehension (not in the range it loops over).
func unknownColumns(a *celast.AST, columns map[string]bool) []string {
	var bad []string
	var walk func(e celast.NavigableExpr, shadowed bool)
	walk = func(e celast.NavigableExpr, shadowed bool) {
		isRow := func(x celast.Expr) bool { return !shadowed && x.Kind() == celast.IdentKind && x.AsIdent() == "row" }
		switch e.Kind() {
		case celast.SelectKind:
			s := e.AsSelect()
			if isRow(s.Operand()) && !columns[s.FieldName()] {
				bad = append(bad, s.FieldName())
			}
		case celast.CallKind:
			c := e.AsCall()
			if c.FunctionName() == "_[_]" && len(c.Args()) == 2 && isRow(c.Args()[0]) && c.Args()[1].Kind() == celast.LiteralKind {
				if key, ok := c.Args()[1].AsLiteral().Value().(string); ok && !columns[key] {
					bad = append(bad, key)
				}
			}
		case celast.ComprehensionKind:
			c := e.AsComprehension()
			inner := shadowed || c.IterVar() == "row" || c.IterVar2() == "row"
			walk(celast.NavigateExpr(a, c.IterRange()), shadowed)
			for _, part := range []celast.Expr{c.AccuInit(), c.LoopCondition(), c.LoopStep(), c.Result()} {
				walk(celast.NavigateExpr(a, part), inner)
			}
			return
		}
		for _, c := range e.Children() {
			walk(c, shadowed)
		}
	}
	walk(celast.NavigateAST(a), false)
	return bad
}
