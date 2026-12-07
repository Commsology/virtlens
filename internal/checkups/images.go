package checkups

import (
	"fmt"
	"regexp"
)

// Images is the image each kind of checkup runs. It is set by whoever starts VirtLens (flags, or the chart's values) and
// is never read from a request: a caller picks a kind, and the kind picks the image.
type Images map[Kind]string

// DefaultImages are the images OpenShift's documentation names, the ones the OpenShift console runs: the network
// latency checkup's from the 4.21 documentation, the storage checkup's from the console's own fallback (research note
// 2026-11-21-t32-checkup-sources.md). The tag is the OpenShift Virtualization version, so a cluster on another version
// sets the image its operator ships with --checkup-image-network-latency and --checkup-image-storage.
func DefaultImages() Images {
	return Images{
		NetworkLatency: "registry.redhat.io/container-native-virtualization/vm-network-latency-checkup-rhel9:v4.21.0",
		Storage:        "registry.redhat.io/container-native-virtualization/kubevirt-storage-checkup-rhel9:v4.19",
	}
}

// An image reference is a name of lower-case path parts, optionally a registry port, and a tag or a sha256 digest:
// nothing a shell, a YAML parser or a flag parser could read as more than one value.
var imageRE = regexp.MustCompile(`^[a-z0-9]+([._-][a-z0-9]+)*(:[0-9]+)?(/[a-z0-9]+([._-][a-z0-9]+)*)+(:[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}|@sha256:[a-f0-9]{64})$`)

// ValidImage says whether ref is a plain image reference with a tag or a digest.
func ValidImage(ref string) bool { return len(ref) <= 255 && imageRE.MatchString(ref) }

// Validate says whether every kind has an image that is a plain reference with a tag or a digest.
func (i Images) Validate() error {
	for _, k := range kinds {
		img := i[k.kind]
		if !ValidImage(img) {
			return fmt.Errorf("the image for the %s checkup is %q, which is not a registry/path:tag or registry/path@sha256:digest reference", k.kind, img)
		}
	}
	return nil
}
