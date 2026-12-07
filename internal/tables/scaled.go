package tables

import (
	"math"
	"strconv"
	"strings"
)

// scaleOf is how many units make one in a column whose cell is a fixed-point
// number, or 0 for any other column.
func scaleOf(t ColType) int64 {
	switch t {
	case TypeCores:
		return 1000
	case TypeRatio:
		return 100
	}
	return 0
}

// formatScaled writes v/scale as a plain decimal without trailing zeros:
// 95500 and 1000 give "95.5", 320 and 100 give "3.2".
func formatScaled(v, scale int64) string {
	neg := v < 0
	if neg {
		v = -v
	}
	whole, frac := v/scale, v%scale
	out := strconv.FormatInt(whole, 10)
	if frac != 0 {
		// frac+scale is 1 followed by the fraction's digits, zero-padded.
		out += "." + strings.TrimRight(strconv.FormatInt(frac+scale, 10)[1:], "0")
	}
	if neg {
		out = "-" + out
	}
	return out
}

// parseScaled reads a decimal such as "3.2" as whole units of 1/scale, rounding
// anything finer. Only plain numbers are accepted.
func parseScaled(s string, scale int64) (int64, bool) {
	s = strings.TrimSpace(s)
	if s == "" || strings.ContainsAny(s, "eE+- ") {
		return 0, false
	}
	n, err := strconv.ParseFloat(s, 64)
	if err != nil || n < 0 || math.IsNaN(n) || math.IsInf(n, 0) || n > float64(math.MaxInt64/scale) {
		return 0, false
	}
	return int64(math.Round(n * float64(scale))), true
}
