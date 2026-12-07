#!/bin/sh
# Installs the release tools into one folder (default .tools/bin), each at a pinned version and checked against a
# pinned SHA-256 before it is used. Nothing is installed outside that folder. Only linux/amd64 is supported,
# because that is what the release workflow's runner and the build server are; any other system stops here.
#
# Each version was at least two weeks old when chosen. To change one: take the new release's checksums file
# from its GitHub release, put the version and the SHA-256 of the linux/amd64 file here, and run this again.
set -eu

TRIVY_VERSION=0.76.2
TRIVY_SHA256=bc0fc726e017b8927a62b2d3531d7a84ee01769daf5c99ed866dced54089fdbf
SYFT_VERSION=1.57.0
SYFT_SHA256=9c077a7d43029b3b13e98a8db720661e700c4d58db6352153a06395ae4a2a704
COSIGN_VERSION=3.1.4
COSIGN_SHA256=424e2c97d0b45fd7a6b608a87f090f35633f4c23ece5f092d48bba11aaf4bbfa
ACTIONLINT_VERSION=1.7.12
ACTIONLINT_SHA256=8aca8db96f1b94770f1b0d72b6dddcb1ebb8123cb3712530b08cc387b349a3d8

bin="${1:-.tools/bin}"

if [ "$(uname -s)-$(uname -m)" != "Linux-x86_64" ]; then
	echo "install-tools.sh: only linux/amd64 is supported, this is $(uname -s)-$(uname -m)" >&2
	exit 1
fi

mkdir -p "$bin"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

# fetch URL SHA256 FILE: download, and refuse the file when its SHA-256 is not the pinned one.
fetch() {
	curl --fail --silent --show-error --location --retry 3 --output "$work/$3" "$1"
	if [ "$(sha256sum "$work/$3" | cut -d' ' -f1)" != "$2" ]; then
		echo "install-tools.sh: $3 does not match its pinned SHA-256" >&2
		exit 1
	fi
}

fetch "https://github.com/aquasecurity/trivy/releases/download/v${TRIVY_VERSION}/trivy_${TRIVY_VERSION}_Linux-64bit.tar.gz" "$TRIVY_SHA256" trivy.tgz
tar -xzf "$work/trivy.tgz" -C "$work" trivy
install -m 0755 "$work/trivy" "$bin/trivy"

fetch "https://github.com/anchore/syft/releases/download/v${SYFT_VERSION}/syft_${SYFT_VERSION}_linux_amd64.tar.gz" "$SYFT_SHA256" syft.tgz
tar -xzf "$work/syft.tgz" -C "$work" syft
install -m 0755 "$work/syft" "$bin/syft"

fetch "https://github.com/sigstore/cosign/releases/download/v${COSIGN_VERSION}/cosign-linux-amd64" "$COSIGN_SHA256" cosign
install -m 0755 "$work/cosign" "$bin/cosign"

fetch "https://github.com/rhysd/actionlint/releases/download/v${ACTIONLINT_VERSION}/actionlint_${ACTIONLINT_VERSION}_linux_amd64.tar.gz" "$ACTIONLINT_SHA256" actionlint.tgz
tar -xzf "$work/actionlint.tgz" -C "$work" actionlint
install -m 0755 "$work/actionlint" "$bin/actionlint"

echo "installed trivy $TRIVY_VERSION, syft $SYFT_VERSION, cosign $COSIGN_VERSION and actionlint $ACTIONLINT_VERSION in $bin"
