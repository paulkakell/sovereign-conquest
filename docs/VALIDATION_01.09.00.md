# Validation for Sovereign Conquest 01.09.00

These checks used disposable data. They did not change a deployed game or verify the configuration of an operator's server. [PR #51](https://github.com/paulkakell/sovereign-conquest/pull/51/checks) records hosted checks for each revision. Consult the [Actions history](https://github.com/paulkakell/sovereign-conquest/actions) for the exact merge revision and its image artifacts.

## Application and security checks

| Test | Observed result |
| --- | --- |
| Go 1.27.5 with PostgreSQL and the race detector | 285 tests including subtests passed, zero skips |
| Node regressions | 333 passed, including session revocation, retry handling, publication and guarded branch cleanup |
| Python tests | 51 passed, including Compose, container policy and build validation |
| Browser | Chromium 143 passed desktop and narrow viewport tests. Two live runs exercised the API and PostgreSQL with separate desktop and touch users. |
| Source checks | Clean Go formatting, vet, Gosec, govulncheck, ShellCheck and actionlint |
| Dependencies and build | Module checksums verified. Tidy and regenerated vendor comparisons were clean. A fresh archive built with an empty build cache, vendored modules, network module downloads disabled and CGO off. Trivy reported no known vulnerabilities in the tested binary. |
| Configuration and secrets | Independent startup checks with invalid inputs, literal database passwords and redacted diagnostics. Trivy secret and configuration checks passed using the bundled rules and excluding the vendor directory. |
| Database transport | A trusted certificate and matching hostname succeeded. Untrusted CA and incorrect hostname tests failed as expected. |

The standalone web image check exposed a root runtime and absent health check. These were corrected. A container startup test then caught the base image's `/run/nginx.pid` path. The build now verifies a writable PID location. The hosted test checks the runtime user, both HTML entry points, security headers and high or critical package findings.

## Multiplayer, privacy and failure cases

- Two pilots registered at a protected spawn. A mobile buy, flight and ship change succeeded. A changed price between preview and confirmation produced HTTP 409 and no charge. Unsubmitted terminal text did not override the forms.
- Each pilot's map stayed scoped to discoveries. Shared reports retained their observation times across sharing, revocation and re-sharing. Unauthorized reads, role escalation and restricted treasury and storage access were rejected.
- Cancelling a planet gift retained the personal title. Confirming recorded one transfer, changed the corporation's planet count and preserved the founder. No JavaScript errors, unexpected HTTP 500s or horizontal page overflow appeared in the live runs.
- Concurrent submissions of the same command, including eight callers, applied one change. Reused IDs with different payloads, expired access and stale seasons were checked. Simulated receipt and audit failures rolled back game effects. Job tests exercised duplicate workers, recorded failures and repeatable retry decisions.
- Session revocation, forced password changes, attachment permissions, strict input decoding, protected reads and admin checks were included. See [security reporting](../SECURITY.md) for handling new findings.

## Recovery rehearsal

Restored populated PostgreSQL 16.2 backups from 01.06.03 and 01.07.01, started the new API, restarted it and restored an upgraded backup separately. The trials preserved the administrator, two pilots, password hashes, balances, XP, inventories, equipment and scans. The title report distinguished personal and dual ownership. The journal reconciled with zero discrepancies. A freighter with one turn upgrade moved from 120 to 740 capacity when configured for 720 base turns. Restoring the earlier dump and API restored sign-in and the 120 cap. Migration tests also covered checksum changes, schema drift, failed batches and concurrent startup.

Follow the [migration rehearsal](MIGRATIONS.md) with a backup of the actual deployment. Check post-backup activity separately during [rollback](CONFIGURATION.md#rollback).

## Performance observations

| Local fixture | Result |
| --- | --- |
| Route lookup across 200 sectors | Mean 3.98 ms |
| Port update with 10,000 ports | 766 ms |
| Reconciliation with 61,200 journal entries | 173 ms, zero discrepancies |
| Authenticated session benchmark | 75,354 iterations at 20,767 ns per operation |

These are local measurements. Monitor production job lag, reconciliation time and table growth before increasing the universe size.

## Reproduction

Use an isolated PostgreSQL test database, the matching Go toolchain, Node, Python, Chrome and the CI tool versions. Supply `SC_TEST_DATABASE_URL` through a private environment. Never target a live game. See [CI](../.github/workflows/ci.yml) for setup and [build validation](../.github/workflows/build-validation.yml) for fresh database, image, SBOM and scan checks.

```bash
(cd server && go test -race -count=1 ./... && go vet ./... && go mod verify)
node --test scripts/*.test.cjs
python3 -m unittest discover -s scripts -p 'test_*.py'
python3 scripts/test-player-browser.py
```

Before promotion, verify the latest revision passed the required checks. After publication compare the release, version file, image revision and digests. Scans cover the advisories and rules available at test time. Keep scanning published images as new advisories appear.
