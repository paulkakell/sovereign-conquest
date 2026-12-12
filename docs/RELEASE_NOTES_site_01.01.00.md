# Sovereign Conquest website 01.01.00

The [pilot’s guide](https://sovereignconquest.org/docs/) opens with a practice
flight. Try a choice, read the feedback and watch the cargo, credit and turn
totals change. Restart at any time. The printed ledger and full walkthrough
remain available with JavaScript disabled.

The guide includes the controls to use in game 01.10.00, the difference
between port and pilot quotes, ways to compare routes, goals after the first
sale, ship costs, colonies, corporation ownership and troubleshooting. Existing
documentation anchors, server guides and package links remain available.

This addition runs locally with fixed examples and no account, cookies, stored
progress, external scripts or requests to the game API. The website and game
remain independently deployable. No configuration or dependency changes are needed.

## Deployment and rollback

After publication, use `ghcr.io/paulkakell/sovereign-conquest:site-01.01.00`
or the matching dedicated image `ghcr.io/paulkakell/sovereign-conquest-site:01.01.00`.
Follow the [website deployment guide](https://github.com/paulkakell/sovereign-conquest/blob/site-v01.01.00/docs/PUBLIC_SITE.md).
Check the version header, play link, eight practice decisions and final balance
of 1,018 credits with 93 turns and an empty hold. To roll back, restore the
recorded website digest for `site-01.00.00` and repeat the health check.
Leave the portal and database running.

## Commit notes

```text
Add a practice flight and turn ledger to the public pilot guide.
Explain trading, careers, ship choices and common mistakes.
Test each practice decision, mobile layouts and the script-free guide.
```
