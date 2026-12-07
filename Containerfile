# The final stage's base image: UBI 9 micro (no package manager, no shell, no curl; the program is one static binary),
# the manifest list of build 9.9-1794478307 (12 November 2026), from Red Hat's registry. tools/release/build-image.sh replaces it with the image ID it pulled for each
# platform; built by hand it is this pinned reference.
ARG BASE_IMAGE=registry.access.redhat.com/ubi9/ubi-micro:9.9-1794478307@sha256:dbd325b96bcd432dd42816d31412bdf1dc0fb973b79ed310344bc23c76c068db

# The web app and the Go binary are built on the machine running the build,
# whatever the target, so a multi-architecture build needs no emulation: Go
# cross-compiles and the final stage only copies a file.
FROM --platform=$BUILDPLATFORM docker.io/library/node:22.23.5@sha256:e13726ca604184d7a91fcacab1fc09eefd642dc28e79ac34e85540dd93b78cfb AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --ignore-scripts
COPY web/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM docker.io/library/golang:1.27.4@sha256:205c7636d74e0ffbe3d007162df7d74f859f5a8c8322dfb9f907977686c126cf AS build
ARG TARGETOS=linux
ARG TARGETARCH
ARG VERSION=dev
ARG COMMIT=unknown
ARG DATE=unknown
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
COPY web/embed.go web/embed.go
COPY docs/manual docs/manual
COPY --from=web /src/web/dist web/dist
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath \
    -ldflags "-s -w -X main.version=$VERSION -X main.commit=$COMMIT -X main.date=$DATE" \
    -o /out/virtlens ./cmd/virtlens

FROM --platform=$TARGETPLATFORM $BASE_IMAGE
ARG IMAGE_VERSION=dev
ARG COMMIT=unknown
ARG DATE=unknown
# The version has its own argument: the UBI nginx image sets ENV VERSION=0, which a build argument called VERSION
# cannot override. Every label of the base image is inherited, and Red Hat's carry its own revision, vendor and name, so each is set
# here. The licence is Apache-2.0 (the spec, D13; the LICENSE file).
LABEL org.opencontainers.image.title="VirtLens" \
      org.opencontainers.image.version="$IMAGE_VERSION" \
      org.opencontainers.image.source="https://github.com/neil1taylor/virtlens" \
      org.opencontainers.image.revision="$COMMIT" \
      org.opencontainers.image.created="$DATE" \
      org.opencontainers.image.licenses="Apache-2.0" \
      org.opencontainers.image.vendor="VirtLens" \
      name="virtlens" \
      vendor="VirtLens" \
      version="$IMAGE_VERSION" \
      vcs-ref="$COMMIT" \
      vcs-type="git" \
      build-date="$DATE" \
      maintainer="https://github.com/neil1taylor/virtlens" \
      summary="Read-only inventory, health and reporting for OpenShift Virtualization" \
      description="Read-only inventory, health and reporting for OpenShift Virtualization"
# UBI micro holds no certificate authorities. The build stage's bundle is copied to where Go reads it first, so the
# scheduled export can verify a public S3 service. A private CA is still given with --s3-ca-file and the like.
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/virtlens /usr/local/bin/virtlens
# A numeric user, so the kubelet can check runAsNonRoot; OpenShift replaces it
# with the project's own user ID.
USER 1001
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/virtlens"]
