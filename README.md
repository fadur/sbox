# Sbox

Sbox is an opinionated sandbox distribution for coding agents, built on
Kubernetes and
[agent-sandbox](https://github.com/kubernetes-sigs/agent-sandbox).

It aims to turn a compatible Kubernetes cluster into a tested sandbox
environment with a small developer-facing CLI. Kubernetes and agent-sandbox
remain responsible for sandbox lifecycle; Sbox owns their packaging, defaults,
and end-to-end user experience.

Sbox is an open source infrastructure project, not a hosted sandbox service.

## Status

Sbox is in early development and has no release yet. `sbx up` currently
installs the pinned upstream foundation; `sbx doctor` and `sbx run` are not yet
implemented.

Do not use Sbox to execute untrusted code in production. Its security boundary
has not been implemented or independently reviewed.

## Intended v0.1 experience

```console
sbx up --context docker-desktop
sbx doctor
sbx run --ttl 30m -- sh -lc "echo hello"
```

- `sbx up` installs a pinned Sbox distribution onto an explicitly selected
  cluster.
- `sbx doctor` checks that the installation is ready.
- `sbx run` creates a leased sandbox and executes through the agent-sandbox
  runtime path.

Every sandbox has an absolute expiration enforced independently of the client,
so an abandoned client does not leave an immortal sandbox.

Docker Desktop Kubernetes is the first local target. K3s is the first server
target. Sbox does not provision, upgrade, repair, or otherwise operate either
Kubernetes distribution.

v0.1 intentionally does not promise durable agent runs, resumable output,
interactive PTYs, shared-cluster authentication, a hosted control plane, or a
visual control panel.

## Project boundary

agent-sandbox owns its Kubernetes resources, controllers, and runtime APIs.
Sbox consumes those public interfaces rather than forking agent-sandbox or
maintaining a second lifecycle database.

The first Sbox release is expected to provide:

- a pinned, tested component bill of materials
- installation profiles for the initial cluster targets
- mandatory bounded sandbox leases
- synchronous command execution through the upstream runtime
- installation diagnostics and end-to-end release checks

## Development

Sbox uses Go and [Task](https://taskfile.dev/):

```console
task build
task verify
```

See [CONTRIBUTING.md](CONTRIBUTING.md) for development expectations and
[SECURITY.md](SECURITY.md) for reporting vulnerabilities.

## License

Sbox is licensed under the [Apache License 2.0](LICENSE).
