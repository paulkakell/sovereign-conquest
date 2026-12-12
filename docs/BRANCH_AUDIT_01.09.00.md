# Branch review for 01.09.00

The comparison started at [v01.07.01](https://github.com/paulkakell/sovereign-conquest/commit/7634827035ac34c9aa3a97f1c76c7acbe08b3135). These six dependency proposals are covered by [#49](https://github.com/paulkakell/sovereign-conquest/pull/49) and [#51](https://github.com/paulkakell/sovereign-conquest/pull/51). Merging them separately could reverse newer versions or duplicate work.

| PR | Branch after `dependabot/` | Reviewed tip | Disposition |
| --- | --- | --- | --- |
| [#46](https://github.com/paulkakell/sovereign-conquest/pull/46) | `docker/golang-1.27.4-alpine3.24` | `33fcc8620b495341766b847b963c3bc376abab36` | Combined builder already uses Go 1.27.5 from #49 |
| [#47](https://github.com/paulkakell/sovereign-conquest/pull/47) | `docker/server/golang-1.27.4-alpine3.24` | `a0c552cb7e1709ad84c5c999cc862564722ad1b2` | API builder already uses Go 1.27.5 from #49 |
| [#35](https://github.com/paulkakell/sovereign-conquest/pull/35) | `docker/web/nginx-1.29-alpine` | `dfcfcb4c7aaad965de22b85748e9136ff447bec6` | Use Nginx 1.30.9 Alpine with patched packages in #51 |
| [#36](https://github.com/paulkakell/sovereign-conquest/pull/36) | `github_actions/actions/github-script-9` | `85136884b91fe617741e547c5fdc6947dd842eee` | Adopt actions/github-script v9 in #51 |
| [#40](https://github.com/paulkakell/sovereign-conquest/pull/40) | `go_modules/server/github.com/go-chi/chi/v5-5.5.0` | `ad478ded9774ac13b3f43259170a23849ca2c523` | chi v5.5.0 was included in #49 |
| [#50](https://github.com/paulkakell/sovereign-conquest/pull/50) | `go_modules/server/golang.org/x/crypto-0.60.0` | `da78b70f86b50509d1f0136eb515756da44f7316` | Upgrade x/crypto to v0.60.0 with matching vendor files in #51 |

## Retirement conditions

After the 01.09.00 release is public, the [retirement workflow](../.github/workflows/retire-branches-01.09.00.yml) verifies the tag and the merge parents. It checks the six refs above and the merged `roadmap/01.09.00` branch at the exact second parent. An absent branch needs no action. The script skips protected branches, changed tips and refs used by other open pull requests. A lease also guards against a concurrent update.

The [workflow log](https://github.com/paulkakell/sovereign-conquest/actions/workflows/retire-branches-01.09.00.yml) records deletions and warnings. Confirm the result with `git ls-remote --heads origin` and check the open pull requests. Review any changed tips separately. The workflow never removes `main` or release tags. A subsequent version skips this procedure.
