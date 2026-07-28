# ADR 0007: Self-contained container health check

## Status

Accepted — 2026-07-28

Supersedes the health-check decision embedded in ADR 0004's initial `go-api`
template.

## Context

The first generated `go-api` template gave its container this health check:

```yaml
test: ["CMD", "curl", "-fsS", "http://127.0.0.1:8080/health"]
```

and installed `curl` into the runtime image so the check could run. That is
backwards: a minimal, non-root image exists to carry as little as possible, and
the only reason the package was there was to satisfy the health check.

It also creates a silent failure mode. `docker compose config` parses the file
happily, and generation reported success, while the running container's health
depended on a package that a smaller base image — distroless, scratch, or a
future Alpine variant — would not carry. The check would start reporting an
unhealthy service that was in fact perfectly healthy.

The generated Dockerfile compounded it with a shell-form `HEALTHCHECK`, adding a
dependency on `/bin/sh` as well.

Options considered: install `curl` (status quo), rely on BusyBox `wget` (still a
base-image assumption), ship a second tiny health-check binary (a second thing
to build and copy), or teach the service binary to probe itself.

## Decision

The generated service binary gains a `healthcheck` subcommand, and both the
Dockerfile `HEALTHCHECK` and the Compose health check invoke it in exec form:

```yaml
test: ["CMD", "/usr/local/bin/<slug>", "healthcheck"]
```

The client lives in `internal/healthcheck`, separate from the `internal/health`
handler; dispatch lives in `internal/app.Execute` rather than in `main`. The
probe uses only the standard library, derives its address from the configured
`PORT` with a fixed `127.0.0.1` host, times out in 2s, closes the response body,
and exits non-zero for anything other than HTTP 200.

The runtime image installs `ca-certificates` and nothing else.

Generation continues to validate Compose **syntax** only, labelled as such.
Building the image and waiting for `healthy` is an opt-in integration test
(`FOUNDRY_DOCKER_TEST=1`) and part of manual validation.

## Consequences

- The health check works on any base image that can run the binary, including
  distroless and scratch, because it depends on nothing outside the binary.
- No package manager invocation is needed for the health check, and no shell.
- The runtime image is smaller and its attack surface narrower.
- The health check is testable in ordinary Go tests — success, non-200,
  connection refused, timeout and body closure — instead of only observable by
  running a container.
- The binary now has a command surface, small as it is, which must stay
  backward compatible: no arguments still starts the server.
- The image carries a CA bundle the loopback health check does not need. It is
  kept deliberately, because outbound HTTPS is a near-certain requirement; on a
  base image without one, plain-HTTP loopback checks still work but outbound TLS
  would not.
- Proving container health genuinely requires Docker, so that validation is
  opt-in and reported as skipped — never as passed — when it does not run.
