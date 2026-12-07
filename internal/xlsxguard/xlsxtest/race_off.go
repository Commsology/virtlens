//go:build !race

package xlsxtest

// Race is true when the tests run with the race detector, which makes them several times
// slower and makes heap measures meaningless.
const Race = false
