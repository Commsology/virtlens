package tables

import (
	"math/big"
	"strings"

	"k8s.io/apimachinery/pkg/api/resource"
)

// parseQuantity reads any valid Kubernetes quantity: decimal and binary
// suffixes, exponents and milli ("522579472056320m"). Negative values and
// anything else are not quantities here.
func parseQuantity(q string) (resource.Quantity, bool) {
	v, err := resource.ParseQuantity(strings.TrimSpace(q))
	if err != nil || v.Sign() < 0 {
		return resource.Quantity{}, false
	}
	return v, true
}

// parseBytes reads a Kubernetes quantity such as "4Gi", "1500M" or
// "522579472056320m" as whole bytes, rounding down.
func parseBytes(q string) (int64, bool) {
	v, ok := parseQuantity(q)
	if !ok {
		return 0, false
	}
	dec := v.AsDec()
	num := new(big.Int).Set(dec.UnscaledBig())
	scale := int64(dec.Scale())
	if scale > 0 {
		num.Quo(num, new(big.Int).Exp(big.NewInt(10), big.NewInt(scale), nil))
	} else if scale < 0 {
		if -scale > 40 {
			return 0, false
		}
		num.Mul(num, new(big.Int).Exp(big.NewInt(10), big.NewInt(-scale), nil))
	}
	if !num.IsInt64() {
		return 0, false
	}
	return num.Int64(), true
}

// parseCPUCores reads a CPU quantity such as "500m" or "2" as whole cores,
// rounded up and never 0.
func parseCPUCores(q string) (int64, bool) {
	v, ok := parseQuantity(q)
	if !ok || v.IsZero() {
		return 0, false
	}
	return v.Value(), true
}

// parseMilliCores reads a CPU quantity ("96", "95500m", "1.5") as whole
// millicores, rounded up. Zero and anything that is not a quantity is not one
// here.
func parseMilliCores(q string) (int64, bool) {
	v, ok := parseQuantity(q)
	if !ok || v.IsZero() {
		return 0, false
	}
	return v.MilliValue(), true
}
