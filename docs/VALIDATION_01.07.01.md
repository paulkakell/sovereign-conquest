# Validation for 01.07.01

Local checks used Go 1.27.5, PostgreSQL 16.2 and disposable accounts. The
previous release was v01.07.00 at `d966589`. The [release pull request](https://github.com/paulkakell/sovereign-conquest/pull/49)
includes the dependency, publication, gameplay and version updates.

## Build and security

- A fresh source archive built a static Linux API from vendored modules with
  an empty build cache and network module downloads disabled. Trivy found zero
  vulnerabilities in the staged API binary. This root filesystem scan covers
  the executable only. Both complete images still require hosted scanning.
- Go formatting, vet, module verification, `go mod tidy -diff`, Gosec,
  govulncheck, actionlint, ShellCheck and JavaScript syntax checks passed.
  The advisory results reflect the databases available during validation.
- The Go suite passed 80 top-level tests, 248 including subtests, with no skips.
  The race suite passed. Tests covered authorization, session revocation, input
  validation and transactional rollback. All 270 Node tests, 45 Python unit
  tests and two password tests against a running API passed.
- `BenchmarkAuthenticatedSession` measured 81,729 iterations at 14,305 ns/op
  against local PostgreSQL. This measures session lookup only.

## Gameplay and migration evidence

- All 163 BUY slots began full. None remained full after one tick or after
  25 more ticks. The API accepted a sale.
- One corporation message generated two member logs and was visible to the
  second member. XP stayed at 10 through three INFO requests and rose to 25
  after a trade.
- Six concurrent clients exposed a deadlock between player update locks and
  message recipient foreign-key checks. The two-transaction regression timed
  out before the lock change and passed after it. Three subsequent runs of
  108 commands each delivered all 108 messages to six members each (648 log
  entries) with no errors or XP gains. Local p95 latency ranged from 12.7
  to 16.0 ms. These measurements describe this fixture only.
- Two API processes started three seconds apart with all four job intervals
  set to ten seconds. Both readiness checks passed. No scheduler errors or
  synthetic secrets appeared in the inspected logs.

| Elapsed seconds | 0 | 11 | 14 | 24 |
| --- | ---: | ---: | ---: | ---: |
| Port ore | 0 | 241 | 241 | 482 |
| Planet ore | 0 | 7 | 7 | 14 |

The second process did not apply an extra tick. Lock rollback and retry,
migration reversal and reapplication passed. A native v01.07.00 rebuild using
Go 1.27.5 and the subsequent upgrade both reached readiness with the additive
`scheduled_jobs` table retained and logs intact. Avoid mixed-version workers.
Use one replica during rollback because the old scheduler ignores deadlines.

## Reproduction and release checks

From a clean checkout, point `SC_TEST_DATABASE_URL` at a disposable PostgreSQL
16 database with schema creation privileges. Use Docker Compose for the Python
configuration tests. Run the offline build separately from module checks.

```sh
set -eu
: "${SC_TEST_DATABASE_URL:?Set a disposable PostgreSQL URL}"
work="$(mktemp -d)"
mkdir -p "$work/rootfs/app"
(
  cd server
  GOTOOLCHAIN=local GOPROXY=off GOCACHE="$work/cache" CGO_ENABLED=0 GOOS=linux \
    go build -mod=vendor -trimpath -buildvcs=false -o "$work/rootfs/app/sovereign-api" ./cmd/api
  go test -count=1 ./...
  go test -race -count=1 ./...
  go test ./internal/api -run '^$' -bench BenchmarkAuthenticatedSession -benchtime=1s -count=1
)
trivy rootfs --scanners vuln "$work/rootfs"
node --test scripts/*.test.cjs
python3 -m unittest discover -s scripts -p 'test_*.py'
```

A local Docker daemon was unavailable. Check [CI](../.github/workflows/ci.yml),
[Build Validation](../.github/workflows/build-validation.yml),
[Database Startup](../.github/workflows/db-startup.yml) and
[Publish GHCR Image](../.github/workflows/publish-ghcr.yml) on the same main
commit before [release finalization](../.github/workflows/finalize-release-01.07.01.yml).
After rollout, verify the running digest, readiness, request errors, scheduler
deadlines and alert delivery. Production telemetry was outside the local tests.
