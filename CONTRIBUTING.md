# Contributing to Sbox

Sbox is in early development. Design discussion and narrowly scoped
contributions are welcome, but interfaces may change before v0.1.0.

## Before contributing

Read the current project boundary in `README.md`.

For substantial changes, open an issue or design discussion before
implementation.

## Development expectations

- Keep Kubernetes as the lifecycle source of truth.
- Preserve the separation between lifecycle and runtime data paths.
- Include tests with behavioral changes.
- Include failure, cleanup, and authorization behavior in feature design.
- Use synthetic infrastructure values in examples and tests.
- Keep commits focused and explain why a change is necessary.
- Place project-maintenance and development scripts under `hack/`. Use the
  Taskfile as the entry point for common commands.

## Toolchain

Sbox uses the Go version declared in `go.mod`. A recent Go launcher can
download the exact toolchain automatically. Common development commands use
[Task](https://taskfile.dev/).

## Verification

Run the complete local verification suite with:

```console
task verify
```

Kubernetes and protocol changes will additionally require conformance and
integration tests.

## Reporting security issues

Do not open a public issue for a suspected vulnerability. Follow
[`SECURITY.md`](SECURITY.md).

## License

By contributing, you agree that your contributions will be licensed under the
Apache License 2.0.
