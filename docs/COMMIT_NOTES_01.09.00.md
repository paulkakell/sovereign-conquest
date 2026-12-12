# Commit notes for 01.09.00

```text
Release Sovereign Conquest 01.09.00 (#51)

Protect spawns, order migrations and preserve economic history.
Make retries safe, reject changed quotes and report scheduler failures.
Add personal maps, mobile controls, shared scans and trade routes.
Support ship specialization, recruitment, roles and confirmed planet gifts.
Verify database TLS, harden image publication and update the guides.
Retire superseded branches after verifying the release.
```

## Changes in [pull request #51](https://github.com/paulkakell/sovereign-conquest/pull/51)

| Commit | Change |
| --- | --- |
| [1f41418](https://github.com/paulkakell/sovereign-conquest/commit/1f4141827c944e623746c2f377d584dcb24f5d0a) | Refresh x/crypto and the vendor tree, Nginx and GitHub Script (#35, #36, #50) |
| [9c688e5](https://github.com/paulkakell/sovereign-conquest/commit/9c688e5e37fbd98b59eeacef2e807efabc5498f6) | Order migrations, protect new spawns and audit resets (SC-I01, SC-I03) |
| [064e180](https://github.com/paulkakell/sovereign-conquest/commit/064e180a8a4b918691f74bdd3d9fa320dceda3ff) | Record receipts, economic transactions, typed events and job outcomes (SC-I02, SC-I05, SC-I06) |
| [0175746](https://github.com/paulkakell/sovereign-conquest/commit/01757467b4592ff496576814d39e386bb0786daf) | Scope intelligence and introduce ship choices, recruitment, roles and title transfer (SC-I08) |
| [d27b089](https://github.com/paulkakell/sovereign-conquest/commit/d27b08931677e60629ecd570b13d7b515e126da1) | Connect the API to personal maps, quotes and scheduler status (SC-I07) |
| [738ad77](https://github.com/paulkakell/sovereign-conquest/commit/738ad77444cdb7b646426844cb442382d1cea618) | Verify database identity, build integrity and image promotion (SC-I04) |
| [0548c6a](https://github.com/paulkakell/sovereign-conquest/commit/0548c6a99cc41e0c9097c96e6323ecf6ed5bdb10) | Unify terminal, mouse and touch actions with confirmation and retry (SC-I07) |
| [94220d7](https://github.com/paulkakell/sovereign-conquest/commit/94220d734585828c95caff315f6b3d444733bb07) | Run the standalone web image unprivileged, check headers and validate management previews |
| [c79d85d](https://github.com/paulkakell/sovereign-conquest/commit/c79d85de92fc2d17a6d0e22c751b0ccbc9edd905) | Check Nginx uses a writable PID path across base image changes |
| [a4cce9d](https://github.com/paulkakell/sovereign-conquest/commit/a4cce9dd59a7022feec83edaf8601e0b07e5dc43) | Limit branch removal to reviewed tips after publication |
| [4d96f07](https://github.com/paulkakell/sovereign-conquest/commit/4d96f07cbf4356925c75a50442124121edd13251) | Skip later versions and tolerate concurrent branch removal |

The [branch review](BRANCH_AUDIT_01.09.00.md) lists the dispositions of the dependency pull requests. The [release](https://github.com/paulkakell/sovereign-conquest/releases/tag/v01.09.00) identifies the merge commit.
