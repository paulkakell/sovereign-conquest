# Flying in Sovereign Conquest 01.09.00

Sign in, or choose **Register** and create an account. If prompted, enter your current password and a new one before playing. Keep **Logout** handy on shared devices. A browser tab signed into the same game also signs out when the session changes.

## Your first trading run

1. Select **Travel** and scan the starting sector. A regular pilot spends one turn. Notice your current cargo, credits and available warps.
2. Open **Trade**. Pick a commodity the port sells, select **Buy from port** and enter a small quantity. Review the credit change and turn cost before confirming. A port marked BUY is a buyer for your cargo.
3. Select a numbered warp under **Travel**. Check the destination and any known hazards. Cancel with **Escape** if the trip looks too expensive. Confirm to move.
4. Scan the next port. Look for a buyer offering more than you paid. At that port, use **Trade** and **Sell to port**. If a buyer is full, wait for replenishment or choose a different destination.
5. Open **Intel** and choose **Trade routes**. Recommendations improve as you discover ports and update scans. Verify the actual quote before trading.

## Map and navigation

**My map** draws your discovered sectors. The center is the selected sector, and the surrounding buttons are discovered outbound connections. A filled button marks your location. A green border identifies a Protectorate sector. Select another node or use the sector list to look around without spending turns. **My sector** returns the view to your location. **Preview move** appears for known destinations reachable directly from your ship.

Use **Travel** to explore warps that are still absent from the map. A shared market observation does not grant a map discovery. Administrators can open a separate **Admin map**. The regular map always uses the signed-in pilot's own discoveries.

## Command reference

Type commands in the **Command** field and press Enter, or use the controls below it. Clicking a control never sends unfinished terminal text. **Help** shows the available commands. You can use Tab, Enter and Escape on the controls. On smaller screens the forms stack vertically.

| Goal | Examples | What to expect |
| --- | --- | --- |
| Explore | `SCAN`, `MOVE 2`, `EVENTS` | Scan locally, preview an available warp or check events. |
| Trade | `TRADE BUY ORE 4`, `TRADE SELL ORE 4` | Use whole units of ore, organics or equipment. Check the total before confirming. |
| Compare routes | `MARKET ORE`, `ROUTE EQUIPMENT` | Omit the commodity to include all goods. Results use permitted scans and may be stale. |
| Share discoveries | `INTEL LIST`, `INTEL SHARE 2`, `INTEL REVOKE 2` | Share a scan with your corporation or withdraw access. The scan time stays unchanged. |
| Manage ships | `SHIPYARD`, `SHIPYARD BUY TRADER`, `SHIPYARD SELL`, `SHIPYARD UPGRADE CARGO`, `SHIPYARD UPGRADE TURNS` | Check prices in a Protectorate sector. Switching hulls clears upgrades. |
| Colonize | `PLANET INFO`, `PLANET COLONIZE Haven` | Inspect or establish a personal planet. Colonization costs 1,500 credits and five regular turns. |
| Use a planet | `PLANET UNLOAD ORE 4`, `PLANET LOAD ORE 2`, `PLANET UPGRADE CITADEL` | Unload goods from the ship to storage, load them back aboard or upgrade defenses. |
| Hand over a planet | `PLANET TRANSFER Night Watch CONFIRM` | Review the recipient and sector. Confirmation permanently gives the corporation the planet, citadel and stored goods. |
| Work together | `CORP CREATE Night Watch`, `CORP JOIN Night Watch`, `CORP SAY Meet in sector 2`, `CORP INFO` | Start or join a corporation and coordinate with members. |
| Manage access | `CORP POLICY INVITE`, `CORP INVITE Ada`, `CORP ROLE Ada OFFICER` | Leaders manage recruitment, membership and roles. See the [corporation guide](CORPORATIONS.md) for all options. |
| Manage funds | `CORP DEPOSIT 200`, `CORP WITHDRAW 100` | Members can donate. Only officers and leaders withdraw. |
| Check defenses | `MINE DEPLOY 2`, `MINE SWEEP` | Check the review screen for turn or cargo costs. Protectorate rules apply. |
| Check standings | `RANKINGS`, `SEASON`, `HELP` | View standing, season information or syntax without earning XP. |

The Scout refreshes nearby discovered ports, the Trader and Freighter carry larger loads, and the Interceptor reduces mine repair costs. See [intelligence and ship capabilities](INTELLIGENCE.md) for details.

## Confirming changes

Travel, trades, ship changes, planet changes, mine actions and corporation administration show a review before submission. Check the signed credit change, turn cost and any risk warning. A negative credit change spends money. The server checks again at confirmation. If the quote changes, review a new order. Scans, information requests, corporation chat and intel sharing submit immediately.

If your connection drops during a command, **Retry** sends the same receipt ID and payload. This lets the server return a completed result without charging again. If you cancel a retry, refresh your state before entering a new order. See the [command API](COMMANDS.md) for receipt semantics.

## Messages and support

Open **Messages** to read, reply, report spam, delete or download attachments. The unread badge refreshes automatically. Reporting is available only for received messages. Select **Back to flight** to resume play. Use **Report A Bug** in the footer to send a description and optional files to administrators. Exclude passwords, session tokens and private data.
