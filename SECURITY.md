# Security Policy

## Project status

Sbox is pre-release software. It does not currently provide a production-ready
security boundary for untrusted code.

Until a release explicitly states otherwise:

- APIs and authentication mechanisms are unstable.
- isolation guarantees have not been independently reviewed.
- no deployment should be exposed to untrusted networks.
- no production credentials should be made available to sandbox workloads.

## Reporting a vulnerability

Please report suspected vulnerabilities privately through GitHub's private
vulnerability reporting feature for this repository.

If private vulnerability reporting is unavailable, contact the maintainer
through the private contact method listed on the maintainer's GitHub profile.
Do not include exploit details in a public issue.

Include, where possible:

- affected commit or version
- deployment and runtime-class details
- reproduction steps
- expected and observed security boundaries
- potential impact

The project will acknowledge a report as soon as practical and coordinate
disclosure after a fix or mitigation is available.

## Security model

The detailed threat model will evolve alongside the first implementation.
At minimum, Sbox treats the following as untrusted:

- sandbox workload processes
- repositories and files mounted into a sandbox
- commands, arguments, environment variables, and working directories
- process output and terminal data
- client-controlled paths and archive contents
- network peers reachable from a sandbox

Security-sensitive changes must define the intended trust boundary and include
tests for boundary violations.
