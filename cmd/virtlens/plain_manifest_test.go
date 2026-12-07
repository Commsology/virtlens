package main

import (
	"bytes"
	"os"
	"regexp"
	"strings"
	"testing"

	"sigs.k8s.io/yaml"
)

const plainManifest = "../../deploy/kubernetes/virtlens.yaml"

// manifestContainer returns the VirtLens container of the plain Kubernetes manifest.
func manifestContainer(t *testing.T) (image string, args []string) {
	t.Helper()
	data, err := os.ReadFile(plainManifest)
	if err != nil {
		t.Fatal(err)
	}
	for _, doc := range strings.Split(string(data), "\n---\n") {
		var d struct {
			Kind string
			Spec struct {
				Template struct {
					Spec struct {
						Containers []struct {
							Name  string
							Image string
							Args  []string
						}
					}
				}
			}
		}
		if err := yaml.Unmarshal([]byte(doc), &d); err != nil {
			t.Fatal(err)
		}
		if d.Kind != "Deployment" {
			continue
		}
		for _, c := range d.Spec.Template.Spec.Containers {
			if c.Name == "virtlens" {
				return c.Image, c.Args
			}
		}
	}
	t.Fatal("no virtlens container in " + plainManifest)
	return "", nil
}

func TestThePlainManifestFlagsAreAcceptedByTheProgram(t *testing.T) {
	_, args := manifestContainer(t)
	if len(args) == 0 || args[0] != "serve" {
		t.Fatalf("the container's args are %v: want them to start with serve", args)
	}
	if _, err := parseServe(args[1:], &bytes.Buffer{}); err != nil {
		t.Errorf("virtlens %s is refused: %v", strings.Join(args, " "), err)
	}
}

func TestThePlainManifestImageIsATagTheReleasePublishes(t *testing.T) {
	// The release workflow pushes ghcr.io/neil1taylor/virtlens:<the pushed tag>, and a tag is v and three numbers.
	image, _ := manifestContainer(t)
	if !regexp.MustCompile(`^ghcr\.io/neil1taylor/virtlens:v[0-9]+\.[0-9]+\.[0-9]+$`).MatchString(image) {
		t.Errorf("image %q: want ghcr.io/neil1taylor/virtlens:v<major>.<minor>.<patch>, the form docs/release.md and the release workflow publish", image)
	}
}
