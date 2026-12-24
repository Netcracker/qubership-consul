# Package mirror overrides for internal builds. `docker build .` without arguments is unchanged.
# APK_REPO must also serve the Alpine edge branch. GOSUMDB defaults to off (no checksum verification),
# as before.
#   docker build --build-arg APK_REPO=https://mirror.example.com/alpine \
#                --build-arg GOPROXY=https://mirror.example.com/api/go/go-group .
ARG APK_REPO=""
# Build the manager binary
FROM --platform=$BUILDPLATFORM golang:1.27-alpine3.25 as builder
ARG BUILDPLATFORM
ARG TARGETOS
ARG TARGETARCH

ARG GH_ACCESS_TOKEN

ARG APK_REPO
ARG GOPROXY=https://proxy.golang.org,direct
ARG GOSUMDB=off

WORKDIR /workspace

RUN set -eu; \
    if [ -n "$APK_REPO" ]; then \
      alpine_release="$(cat /etc/alpine-release)"; \
      apk_mirror="${APK_REPO%/}/v${alpine_release%.*}"; \
      printf '%s\n' "$apk_mirror/main" "$apk_mirror/community" > /etc/apk/repositories; \
    fi

RUN apk add --no-cache git

# Copy the Go Modules manifests
COPY go.mod go.mod
COPY go.sum go.sum
# cache deps before building and copying source so that we don't need to re-download as much
# and so that source changes don't invalidate our downloaded layer

RUN go mod download

# Copy the go source
COPY main.go main.go
COPY clients/ clients/

RUN go mod tidy

# Tests
RUN CGO_ENABLED=0 go test -v ./...
# Build
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} GO111MODULE=on go build -a -o manager main.go

# Use distroless as minimal base image to package the manager binary
# Refer to https://github.com/GoogleContainerTools/distroless for more details
FROM alpine:3.24

ARG APK_REPO

WORKDIR /
COPY --from=builder --chown=${USER_UID} /workspace/manager .

RUN set -eu; \
    if [ -n "$APK_REPO" ]; then \
      alpine_release="$(cat /etc/alpine-release)"; \
      apk_mirror="${APK_REPO%/}/v${alpine_release%.*}"; \
      printf '%s\n' "$apk_mirror/main" "$apk_mirror/community" > /etc/apk/repositories; \
    fi

# Install misc tools
RUN set -x \
    && apk add --update curl

# Avoiding vulnerabilities
RUN set -x \
    && apk add --upgrade --no-cache apk-tools

# Upgrade all tools to avoid vulnerabilities
RUN set -x && apk upgrade --no-cache --available

# Upgrade tools from edge to avoid vulnerabilities
RUN apk_root="${APK_REPO:-https://dl-cdn.alpinelinux.org/alpine}" \
    && echo "${apk_root%/}/edge/main" > /etc/apk/repositories \
    && echo "${apk_root%/}/edge/community" >> /etc/apk/repositories \
    && apk add --update --upgrade --no-cache \
      musl musl-utils libssl3 libcrypto3 nghttp2-libs libcurl zlib curl

USER 1000:0

ENTRYPOINT ["/manager"]
