package tables

import "strconv"

// ScaledNumber is a number cell as a plain decimal, as the CSV writes it: cores
// and ratios as decimals (95.5, 3.2), every other number as whole digits.
func ScaledNumber(c Column, n int64) string {
	if scale := scaleOf(c.Type); scale != 0 {
		return formatScaled(n, scale)
	}
	return strconv.FormatInt(n, 10)
}

// Text is a cell as an export that is not a spreadsheet writes it, and whether
// the cell is known. A cell that is not known is "" and false, never "0".
func Text(c Column, v Cell) (string, bool) {
	switch x := v.(type) {
	case string:
		return x, true
	case int64:
		return ScaledNumber(c, x), true
	}
	return "", false
}
