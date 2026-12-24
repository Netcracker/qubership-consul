# Specification: renovate-automerge

## Overview

Defines how Renovate updates container images and how its pull requests are approved for automerge.

## ADDED Requirements

### Requirement: No Digest Pinning

`renovate.json` SHALL set `pinDigests: false` for the `docker` datasource and SHALL disable `digest` and
`pinDigest` updates for the `docker` datasource. It SHALL set `automergeType: pr`, `automergeStrategy: squash` and
`platformAutomerge: false`. The existing Go group rule and the `pipeline_branch` custom manager SHALL stay.

#### Scenario: New base image digest

- **WHEN** a base image tag is re-published with a new digest
- **THEN** Renovate does not open a pull request for it

#### Scenario: New base image tag

- **WHEN** a newer tag of a base image is published
- **THEN** Renovate opens a pull request that changes the tag without adding a digest

### Requirement: Renovate Approval

The repository SHALL contain `.github/workflows/renovate-approve.yaml`, a `workflow_call` workflow with top-level
`permissions: contents: read` and `pull-requests: write` only on its job. It SHALL run only for pull requests
opened by `renovate[bot]`. It SHALL approve the pull request only when every commit is authored by `renovate[bot]`
and has a verified signature, and SHALL otherwise exit successfully without approving.

#### Scenario: Verified Renovate pull request

- **WHEN** the workflow is called for a Renovate pull request whose commits are all verified and authored by `renovate[bot]`
- **THEN** it approves the pull request so that Renovate can merge it on its next run

#### Scenario: Foreign commit

- **WHEN** a Renovate pull request contains a commit that is unverified or authored by someone else
- **THEN** the workflow lists the rejected commits and does not approve

#### Scenario: Pull request from another author

- **WHEN** the workflow is called for a pull request not opened by `renovate[bot]`
- **THEN** the approval job is skipped
