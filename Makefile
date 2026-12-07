VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
DATE    ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
GOVULNCHECK_VERSION := v1.9.0
PKGS    := ./cmd/... ./internal/... ./web
LDFLAGS := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.date=$(DATE)

.PHONY: build web test lint e2e vuln budget golden manual notices screenshots screenshots-check image console-plugin-build console-plugin-test console-plugin-lint console-plugin-image release-tools release-binaries release-chart release-archive release-scan release-sbom release-checksums lint-workflows

web:
	cd web && npm ci --ignore-scripts && npm run build

build: web
	go build -trimpath -ldflags "$(LDFLAGS)" -o virtlens ./cmd/virtlens

test:
	go test $(PKGS) -race
	cd web && npm test
	cd console-plugin && npm test

lint:
	golangci-lint run $(PKGS)
	cd web && npm run lint
	cd console-plugin && npm run lint
	cd console-plugin && npm run build

e2e: build
	cd web && npx playwright test

# All three scans run every time, so one finding does not hide the others; the target fails if any scan failed.
vuln:
	@status=0; \
	go run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) $(PKGS) || status=1; \
	(cd web && npm audit --audit-level=high) || status=1; \
	(cd console-plugin && npm audit --audit-level=high) || status=1; \
	exit $$status

budget:
	go test -run Budget $(PKGS)

golden:
	UPDATE_GOLDEN=1 go test ./internal/demo ./internal/tables ./internal/reports

# The manual's reference pages, made from the registries. Review the diff. A test fails when they are not current.
manual:
	UPDATE_GOLDEN=1 go test ./cmd/virtlens -run TheReferencePagesAreWhatTheGeneratorMakes

# The third-party notices: the Go modules linked into the binary (docs/manual/notices.md, served at /docs/notices
# and printed by virtlens notices), then the browser packages of the web interface and of the console plugin.
# A test fails when any of the three files is not current.
notices:
	go run ./tools/notices
	cd web && npm run notices
	cd console-plugin && npm run notices

# The manual's screenshots (docs/manual/images and its sources.json), taken from the demo and the cleaned lab bundle
# by web/screenshots. Not part of `make test` or `make e2e`. Review the pictures, then commit them by name.
screenshots: build
	cd web && npx playwright test -c playwright.screenshots.config.ts

# Takes the pictures again and fails when one differs from the committed file by more than 0.1% of its pixels.
screenshots-check: build
	cd web && SCREENSHOT_MODE=check npx playwright test -c playwright.screenshots.config.ts

# The console plugin on its own. The lint target also builds the plugin, because the
# console SDK's webpack plugin checks console-extensions.json and the exposed modules.
console-plugin-build:
	cd console-plugin && npm run build

console-plugin-test:
	cd console-plugin && npm test

console-plugin-lint:
	cd console-plugin && npm run lint
	cd console-plugin && npm run build

IMAGE     ?= ghcr.io/neil1taylor/virtlens
PLATFORMS ?= linux/amd64,linux/arm64

# One multi-architecture manifest tagged with the version, made of one image for each platform
# (tools/release/build-image.sh). Push it with
# podman manifest push --all $(IMAGE):$(VERSION) docker://$(IMAGE):$(VERSION)
image:
	sh tools/release/build-image.sh $(IMAGE) $(VERSION) $(PLATFORMS) Containerfile . \
		--build-arg VERSION=$(VERSION) --build-arg IMAGE_VERSION=$(VERSION) --build-arg COMMIT=$(COMMIT) --build-arg DATE=$(DATE)

PLUGIN_IMAGE ?= ghcr.io/neil1taylor/virtlens-console-plugin

# The console plugin's own image: static files and an nginx that forwards reads of
# the API to the back end. Push it like the main image.
console-plugin-image:
	sh tools/release/build-image.sh $(PLUGIN_IMAGE) $(VERSION) $(PLATFORMS) console-plugin/Containerfile console-plugin \
		--build-arg VERSION=$(VERSION) --build-arg IMAGE_VERSION=$(VERSION) --build-arg COMMIT=$(COMMIT) --build-arg DATE=$(DATE)

# ---- Release. docs/release.md says what each step does and who runs it. ----

RELEASE_DIR   ?= dist/release
TOOLS_BIN     ?= $(CURDIR)/.tools/bin
RELEASE_ARCH  ?= linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64
CHART_VERSION  = $(patsubst v%,%,$(VERSION))
PLATFORM_LIST  = $(subst $(comma), ,$(PLATFORMS))
comma          = ,

# Trivy, Syft, Cosign and actionlint, each at a pinned version and SHA-256, in $(TOOLS_BIN) only.
release-tools:
	sh tools/release/install-tools.sh $(TOOLS_BIN)

# The VirtLens program for Linux, macOS and Windows on amd64 and arm64, with the web interface built into it.
release-binaries: web
	mkdir -p $(RELEASE_DIR)
	for p in $(RELEASE_ARCH); do \
		os=$${p%/*}; arch=$${p#*/}; ext=; [ "$$os" = windows ] && ext=.exe; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags "$(LDFLAGS)" \
			-o $(RELEASE_DIR)/virtlens_$(VERSION)_$${os}_$${arch}$$ext ./cmd/virtlens || exit 1; \
	done

# The Helm chart, versioned like the release; its default image tag is its appVersion.
release-chart:
	mkdir -p $(RELEASE_DIR)
	helm package deploy/helm/virtlens --version $(CHART_VERSION) --app-version $(VERSION) -d $(RELEASE_DIR)

# Each platform's image as a docker archive, which Trivy and Syft read without a registry. One platform at a time,
# so neither tool has to pick a platform out of a manifest list.
release-archive:
	mkdir -p $(RELEASE_DIR)/oci
	for p in $(PLATFORM_LIST); do \
		podman save --format docker-archive -o $(RELEASE_DIR)/oci/virtlens_$$(echo $$p | tr / _).tar $(IMAGE):$(VERSION)-$$(echo $$p | tr / -) || exit 1; \
		podman save --format docker-archive -o $(RELEASE_DIR)/oci/console-plugin_$$(echo $$p | tr / _).tar $(PLUGIN_IMAGE):$(VERSION)-$$(echo $$p | tr / -) || exit 1; \
	done

# The gate: the release fails on any HIGH or CRITICAL finding in either image on either platform, except the
# ones .trivyignore lists with a reason and an expiry date. A finding with no fix available counts too.
release-scan:
	@status=0; n=0; \
	for a in $(RELEASE_DIR)/oci/*.tar; do \
		n=$$((n+1)); echo "== $$a"; \
		$(TOOLS_BIN)/trivy image --input $$a --severity HIGH,CRITICAL --exit-code 1 --ignorefile .trivyignore --no-progress || status=1; \
	done; \
	[ $$n -eq $$((2 * $(words $(PLATFORM_LIST)))) ] || { echo "release-scan: expected an archive for each platform of each image (run release-archive)"; exit 1; }; \
	exit $$status

# One SPDX software bill of materials for each image on each platform.
release-sbom:
	for p in $(PLATFORM_LIST); do q=$$(echo $$p | tr / _); for img in virtlens console-plugin; do \
		$(TOOLS_BIN)/syft scan docker-archive:$(RELEASE_DIR)/oci/$${img}_$$q.tar \
			-o spdx-json=$(RELEASE_DIR)/$${img}_$(VERSION)_$$q.spdx.json || exit 1; \
	done; done

# The SHA-256 of every file in the release, last, so it covers the binaries, the chart and the SBOMs.
release-checksums:
	cd $(RELEASE_DIR) && rm -f SHA256SUMS && sha256sum virtlens_* console-plugin_* *.tgz > SHA256SUMS

lint-workflows:
	$(TOOLS_BIN)/actionlint .github/workflows/*.yml
