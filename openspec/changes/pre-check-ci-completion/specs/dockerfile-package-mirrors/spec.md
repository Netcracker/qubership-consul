# Specification: dockerfile-package-mirrors

## Overview

Defines how the repository's Dockerfiles redirect package downloads to internal mirrors and how they reference base
images.

## ADDED Requirements

### Requirement: Package Mirror Arguments

Every Dockerfile that builds or packages code from this repository SHALL accept `APK_REPO` in each stage that runs
`apk`, `PIP_INDEX_URL` where it runs `pip`, and `GOPROXY` and `GOSUMDB` where it downloads Go modules. `APK_REPO`
SHALL hold only the mirror base URL. When `APK_REPO` is set, the stage SHALL write
`<APK_REPO>/v<major.minor>/main` and `<APK_REPO>/v<major.minor>/community` to `/etc/apk/repositories`, with the
release read from `/etc/alpine-release`, before its first `apk` call. A Dockerfile SHALL NOT force the Alpine
release in `/etc/apk/repositories` for the stable branch. When `APK_REPO` is used in several stages, its default
SHALL be declared once before the first `FROM` and re-declared without a value in each stage. Mirror arguments
SHALL NOT be exported as `ENV`. Each such Dockerfile SHALL start with a comment describing the arguments and an
internal build example.

Dockerfiles that only repackage third-party sources and have no local code (`acl-configurator/sdk-tool`,
`docker-transfer`) SHALL be left without mirror arguments.

#### Scenario: Internal build with an APK mirror

- **WHEN** an image is built with `--build-arg APK_REPO=https://mirror.example.com/alpine`
- **THEN** `apk` in every stage resolves packages from `https://mirror.example.com/alpine/v<major.minor>/main` and `community`, and the edge layer from `https://mirror.example.com/alpine/edge`

#### Scenario: Internal build with Go and pip mirrors

- **WHEN** an image is built with `GOPROXY` or `PIP_INDEX_URL` set to a mirror
- **THEN** `go mod download` or `pip install` uses that mirror and the URL is not present in the image environment

### Requirement: Unchanged Default Build

A build without arguments SHALL use the base image's own Alpine repositories for the stable branch, the public
Alpine edge repository for the edge upgrade layer, `https://pypi.org/simple` for pip, and
`https://proxy.golang.org,direct` with `GOSUMDB=off` for Go. The `apk upgrade` and edge upgrade layers SHALL stay.

#### Scenario: Plain build

- **WHEN** an image is built with `docker build` and no build arguments
- **THEN** it installs the same package sources and the same Alpine release as before this change

### Requirement: Base Images by Tag

`FROM` lines SHALL reference base images by tag without an `@sha256:` digest.

#### Scenario: Base image reference

- **WHEN** a Dockerfile in this repository is read
- **THEN** no `FROM` line contains `@sha256:`
