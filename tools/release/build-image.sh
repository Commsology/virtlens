#!/bin/sh
# Builds one image once for each platform, then joins them in a manifest list tagged IMAGE:VERSION.
#
#   build-image.sh IMAGE VERSION PLATFORMS CONTAINERFILE CONTEXT [build option ...]
#
# Each platform's image keeps its own tag, IMAGE:VERSION-linux-amd64 for example, because the release scans and
# lists the contents of one platform's image at a time: a tool given the manifest list picks a platform on its
# own and can silently read the wrong one. The Containerfiles cross-compile on the build machine, so no
# emulation runs.
#
# The final stage's base image is named by the Containerfile's `ARG BASE_IMAGE=<pinned reference>`. For each
# platform the script pulls that reference for the platform, takes the ID of the image it pulled and builds with
# `--build-arg BASE_IMAGE=<that ID>`. Podman 4.9 (the version on Ubuntu 24.04, which the release runs on) otherwise
# looks the reference up in its store, finds the copy a first platform left there and builds the second platform on
# it, whatever `--platform` says: the arm64 image came out on the amd64 base. After the pull and after each build
# the script checks the architecture of the base and of the image and stops when it is not the one asked for.
set -eu

image=$1 version=$2 platforms=$3 file=$4 context=$5
shift 5

tag() { echo "$image:$version-$(echo "$1" | tr / -)"; }

base="$(sed -n 's/^ARG[[:space:]]\{1,\}BASE_IMAGE=\(.\{1,\}\)$/\1/p' "$file" | head -n 1)"
if [ -z "$base" ]; then
	echo "build-image.sh: $file has no ARG BASE_IMAGE=<reference> line" >&2
	exit 1
fi

# A manifest list that is not there is not an error.
podman manifest rm "$image:$version" >/dev/null 2>&1 || true

for platform in $(echo "$platforms" | tr , ' '); do
	want="${platform#*/}"
	id="$(podman pull --quiet --platform "$platform" "$base")"
	got="$(podman image inspect "$id" --format '{{.Architecture}}')"
	if [ "$got" != "$want" ]; then
		echo "build-image.sh: the base image $base is a $got image after pulling for $platform" >&2
		exit 1
	fi
	podman build --platform "$platform" --build-arg "BASE_IMAGE=$id" --tag "$(tag "$platform")" "$@" -f "$file" "$context"
	got="$(podman image inspect "$(tag "$platform")" --format '{{.Architecture}}')"
	if [ "$got" != "$want" ]; then
		echo "build-image.sh: $(tag "$platform") is a $got image, not $want" >&2
		exit 1
	fi
done

podman manifest create "$image:$version"
for platform in $(echo "$platforms" | tr , ' '); do
	podman manifest add "$image:$version" "containers-storage:$(tag "$platform")"
done
