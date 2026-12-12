# Commit notes for 01.07.01

```text
fix: secure image publication and repair four gameplay regressions (01.07.01)

Align both Go builders, CI and CodeQL on 1.27.5 and refresh vendored modules.
Verify the scanned image configuration and promote the GHCR manifest by digest.
Restore buyer demand, stop free XP loops and deliver corporation chat atomically.
Persist job deadlines with game updates to prevent duplicate production.
Add PostgreSQL regressions, release safeguards and upgrade and rollback guidance.
```

## Change references

| Commit | Change |
| --- | --- |
| [a7bebcb](https://github.com/paulkakell/sovereign-conquest/commit/a7bebcb60279aeea283916b955c537c0536a45a4) | Dependencies and token regression, covering #40, #44, #45 and #48 |
| [2dabc66](https://github.com/paulkakell/sovereign-conquest/commit/2dabc6647602558d9d5a648f7a186f177136a7a3) | Builders and publication, superseding #46 and #47 |
| [1fc063f](https://github.com/paulkakell/sovereign-conquest/commit/1fc063f5529c5838375b1c31e4148fab131578ca) | F07 chat and command transactions |
| [8190f16](https://github.com/paulkakell/sovereign-conquest/commit/8190f16bdb9e247ca34309e720cdbad07ac85937) | F01 port demand and F05 durable scheduling |
| [3764513](https://github.com/paulkakell/sovereign-conquest/commit/376451342da24496db37eebc1394102c5ebb971e) | F02 XP policy and F01 trade regressions |
| [c80dfbe](https://github.com/paulkakell/sovereign-conquest/commit/c80dfbe67796cfdac78c540f1f6e84da0b83205a) | Release metadata, safeguards and tag finalization |
