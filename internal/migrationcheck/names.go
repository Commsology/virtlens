package migrationcheck

import (
	"regexp"
	"strings"
)

const labelMax = 63 // k8s.io/apimachinery/pkg/util/validation.DNS1123LabelMaxLength

var notAllowedChars = regexp.MustCompile("[^a-z0-9-]")

// ChangeVmName is the name Forklift gives a VMware VM whose name is not a valid
// DNS-1123 name. It follows ChangeVmName in kubev2v/forklift,
// pkg/controller/plan/util/utils.go (Apache-2.0), at the commit named in rules.go.
// A name that is empty after the rules is given a random suffix there; here it
// is "vm-", which no real name equals, so such a VM is matched by another method.
func ChangeVmName(currName string) string {
	var validParts []string
	newName := strings.ToLower(currName)
	newName = strings.Trim(newName, ".-")
	for _, part := range strings.Split(newName, ".") {
		for _, c := range []string{"_", "+", "*", " ", "/", "\\"} {
			part = strings.ReplaceAll(part, c, "-")
		}
		part = notAllowedChars.ReplaceAllString(part, "")
		part = strings.Trim(part, "-.")
		var cleaned []string
		for _, p := range strings.Split(part, "-") {
			if p != "" {
				cleaned = append(cleaned, p)
			}
		}
		part = strings.Join(cleaned, "-")
		if len(part) > labelMax {
			part = strings.Trim(part[:labelMax], "-")
		}
		if part != "" {
			validParts = append(validParts, part)
		}
	}
	newName = strings.Join(validParts, ".")
	if len(newName) > labelMax {
		newName = strings.Trim(newName[:labelMax], ".-")
	}
	if newName == "" {
		newName = "vm-"
	}
	return newName
}
