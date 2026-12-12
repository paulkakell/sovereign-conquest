# Corporations and planet ownership in 01.10.00

New to group play? Start with [joining a crew and sharing a report](PLAYER_GUIDE.md#corporations-and-shared-property). A personal colony remains yours after joining. Only transfer it if the group should keep it permanently.

## Give a planet to your corporation

1. Join the intended corporation and travel to the planet's sector. Check `CORP INFO` and `PLANET INFO`.
2. Enter `PLANET TRANSFER North Star CONFIRM`, replacing North Star with your corporation's full name.
3. Review the sector, planet, recipient and consequences. Confirm the action only if you intend to give the corporation the planet, its citadel and **all stored goods**.
4. Run `CORP INFO` to check the controlled planet count. `PLANET INFO` now identifies your corporation as owner.

Only a personal owner can transfer a planet. The transfer costs no credits or turns and grants no XP. This is a permanent gift. Founder history remains on record and gives no special access. Members who leave lose access to corporate storage. No command transfers a corporate planet back to a player.

`PLANET COLONIZE Haven` creates a **personal** title even if the pilot belongs to a corporation. It costs 1,500 credits and five ordinary turns. To retain personal ownership, stop there. Older planets recorded with both an individual owner and a corporation follow the migration policy below.

## Membership and recruitment

Corporation names are case-insensitive. Enter exact player usernames, including capitalization. The creator becomes leader. Use `CORP ROSTER` to see the members and their roles. Directories show up to 100 entries per page. For example, `CORP ROSTER 2` reads the next page.

| Goal | Example | Result |
| --- | --- | --- |
| Create | `CORP CREATE North Star` | Starts with open recruitment. |
| Open recruitment | `CORP POLICY OPEN` | Anyone without a corporation can use `CORP JOIN North Star`. |
| Require approval | `CORP POLICY APPLICATION` | Candidates use `CORP APPLY North Star`. A leader's invitation also permits joining. |
| Review applications | `CORP PENDING`, `CORP ACCEPT Avery`, `CORP REJECT Avery` | The leader can list recruitment requests, admit an applicant as a member or reject the application. |
| Require an invitation | `CORP POLICY INVITE` | Joining requires a current invitation. |
| Send or revoke | `CORP INVITE Avery`, `CORP REVOKE Avery` | The leader can invite an unaffiliated player or withdraw the invitation. |
| Respond | `CORP INVITES`, `CORP JOIN North Star`, `CORP CANCEL North Star` | List personal invitations and applications, join an inviting corporation or cancel both kinds of request for that corporation. |
| Change a role | `CORP ROLE Avery OFFICER`, `CORP ROLE Avery MEMBER` | The leader may promote or demote another current member. |
| Hand over leadership | `CORP ROLE Avery LEADER` | Transfers leadership immediately. The former leader becomes an officer. |
| Remove someone | `CORP KICK Avery` | The leader can remove another member. In an open corporation the removed player can rejoin. |
| Leave | `CORP LEAVE` | If the leader leaves, the longest-serving officer succeeds them, then the longest-serving member if no officer remains. |

Changing recruitment policy cancels pending requests. Joining or creating any corporation clears that player's other invitations and applications. Invitations are single-use. A leader cannot grant themselves a role. If a player is busy during admission, verify membership and retry with a new command. A corporation dissolves when the last member leaves. A last member with treasury credits or controlled planets must settle the treasury or recruit a successor before leaving.

## Shared resources

| Action | Member | Officer | Leader |
| --- | --- | --- | --- |
| Read roster, chat with `CORP SAY Meet in sector 8`, view corporate storage | Yes | Yes | Yes |
| Donate with `CORP DEPOSIT 200` or `PLANET UNLOAD ORE 5` | Yes | Yes | Yes |
| Withdraw using `CORP WITHDRAW 200` or `PLANET LOAD ORE 5` | No | Yes | Yes |
| Improve corporate defenses using `PLANET UPGRADE CITADEL` | No | Yes | Yes |
| Manage recruitment, roles, removals and leadership | No | No | Yes |

Planet actions require presence in that sector. Citadel upgrades use the acting pilot's credits. Each new level costs 5,000 credits multiplied by the new level, up to level ten. Personal planets remain under their individual owner's authority regardless of role. Corporate commands grant no XP and cost no turns. Commands use the server's current membership. Leaving or removal blocks new restricted reads and writes. Existing messages delivered to the player's personal log remain visible.

## API examples

Use an authenticated `POST /api/preview` for changes, then submit the reviewed payload to `POST /api/command` with its quote, a unique request ID and current season ID. Supply the bearer token only through the authorization header. In this example the current sector is 42.

```json
{"type":"PLANET","action":"TRANSFER","name":"North Star","to":42,"text":"CONFIRM"}
```

Replace the example sector with the sector being confirmed. A mismatched sector or corporation name, missing confirmation or changed ownership prevents transfer. Refresh game state before confirming again.

| Example JSON body | Use |
| --- | --- |
| `{"type":"CORP","action":"POLICY","name":"APPLICATION"}` | Choose OPEN, APPLICATION or INVITE. |
| `{"type":"CORP","action":"APPLY","name":"North Star"}` | CREATE, JOIN, APPLY and CANCEL take a corporation name. |
| `{"type":"CORP","action":"INVITE","name":"Avery"}` | INVITE, ACCEPT, REJECT, REVOKE and KICK take a username. |
| `{"type":"CORP","action":"ROLE","name":"Avery","text":"OFFICER"}` | Assign MEMBER, OFFICER or LEADER. |
| `{"type":"CORP","action":"PENDING","quantity":1}` | Page through PENDING, INVITES or ROSTER. Omit quantity for page one. |
| `{"type":"CORP","action":"DEPOSIT","quantity":200}` | DEPOSIT and WITHDRAW use positive integer credits. |
| `{"type":"CORP","action":"SAY","text":"Meet at port"}` | Send a message to all current members. |
| `{"type":"CORP","action":"INFO"}` | INFO and LEAVE need no other parameters. |

## Upgrade and audit

Back up PostgreSQL and stop old workers. Before upgrading, review legacy planets with both owner fields set using this read-only report.

```sql
SELECT p.id, p.sector_id, p.name, p.owner_player_id AS founder, c.name AS corporation
FROM planets p JOIN corporations c ON c.id=p.owner_corp_id
WHERE p.owner_player_id IS NOT NULL ORDER BY p.id;
```

Migration 003 records each such planet in `planet_title_mappings` before changing titles. The corporation retains control, and the prior pilot is preserved as founder. Personal, corporate-only and unclaimed titles stay intact. New titles are constrained to at most one owner. Existing corporations default to open recruitment.

```sql
SELECT * FROM planet_title_mappings ORDER BY planet_id;
SELECT occurred_at, season_id, actor_player_id, corp_id, action, subject, detail
FROM corp_audit ORDER BY id DESC LIMIT 50;
```

Keep audit reports private. The audit records membership, succession, recruitment, banking and corporate title transfers. Economic movements are also journaled. For a downgrade, use the pre-upgrade database backup with its matching image. An older writer may attempt a dual title and fail the new ownership constraint. Preserve a copy of the current database before restoring so later transactions can be reconciled.
