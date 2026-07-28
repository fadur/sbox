# AGENTS.md

Instructions for coding agents and automated contributors working in this
repository.

## Orientation

Before changing code or specifications, read:

1. `README.md`
2. `SECURITY.md`
3. `CONTRIBUTING.md`

## Project invariants

- Sbox is an opinionated sandbox platform distribution built on Kubernetes.
- agent-sandbox is the upstream lifecycle dependency and Kubernetes is the
  lifecycle source of truth.
- Sbox composes upstream components before introducing overlapping lifecycle
  or runtime machinery.
- Docker Desktop Kubernetes is the initial local profile and K3s is the initial
  server profile. Neither is the permanent project boundary or a promise to
  operate users' Kubernetes clusters.
- v0.1 composes the upstream synchronous execution and file APIs. Durable runs,
  output resumption, PTYs, and terminal rendering are explicitly deferred.
- Sbox must not introduce a parallel lifecycle database.
- Every sandbox has an independently enforced, bounded lease. Sandbox workloads
  may observe leases but must not renew or forge them.
- Lifecycle operations and high-frequency runtime operations are separate
  paths.
- Runtime capabilities and security guarantees must be explicit and testable.
- Sandbox workloads, repositories, file paths, process output, and network
  input are hostile by default.
- A feature is not complete if its authentication, authorization, cleanup, or
  failure behavior is only stubbed.

## Change discipline

- Prefer the smallest complete change that advances the current milestone.
- Write or update tests with behavioral changes.
- Treat protocol specifications and tests as sources of truth.
- Record significant architectural decisions before implementation.
- Do not silently weaken isolation, authentication, authorization, path
  confinement, resource limits, or auditability.
- Avoid committing generated artifacts unless their review and release purpose
  is documented.
- Put project-maintenance and development scripts under `hack/`. Keep
  `Taskfile.yml` tasks small; delegate multi-step shell logic to reviewed
  scripts in that directory.

## Sensitive material

Never commit:

- credentials, tokens, private keys, or kubeconfigs
- private cluster names, endpoints, or registry credentials
- personal or corporate infrastructure configuration
- production data or logs containing identifying information

Use synthetic examples such as `example.com`, RFC 5737 addresses, and
placeholder credentials. Treat all kubeconfig files as sensitive, including
ones that use executable authentication plugins.

Do not copy code or configuration from unrelated repositories without
reviewing licensing, security implications, and relevance.

## Verification

Each change should run the narrowest relevant checks and, before merge, the
complete repository checks defined in `CONTRIBUTING.md`. Security-sensitive
changes require negative tests demonstrating that unauthorized or malformed
requests fail safely.

Do not report a check as passing if it was skipped, unavailable, or only passed
in a different environment.
