# Flying in Sovereign Conquest 01.10.01

**Make your first profit by finding a buyer before you load your ship.** Your starting port sells all three goods. It will gladly take your credits, but it won't buy your cargo back. Leave with an empty hold, find a port that pays more, then bring it a small order.

[Practice without an account](https://sovereignconquest.org/docs/#practice) · [First flight](#your-first-trading-run) · [Worked example](#a-four-turn-trade) · [What to do next](#7-choose-your-next-goal) · [Stuck?](#when-something-goes-wrong) · [Command reference](#command-reference)

**Which guide fits my game?** Compare the number beside **Report A Bug** with the one at the bottom of the [pilot guide](https://sovereignconquest.org/docs/) and [roadmap](https://sovereignconquest.org/roadmap/). Look under **Available now** for features you can use. If your server runs an older version, open **Help** in the game for its commands.

## Your first trading run

Open the [game portal](https://portal.sovereignconquest.org/) or your group's server. Choose **Register**, fill in **Username** and **Password**, then select **Create Account**. Returning pilots use **Login**. If asked to change your password, enter your old and new passwords and choose **Update Password**.

For guidance while you play, expand **Your first trade** above **Travel**. Use **Back** and **Next** at your own pace. **Open Travel**, for example, takes you to the controls without moving your ship. The guide buttons are free. Flying, scanning and trading use real turns. Choose **Finish** to close the guide. Reloading or logging out also resets the guide. Your pilot keeps the results of completed actions within the season.

### Before you fly

Read the bar at the top. A new pilot starts at **Rank** L1 Recruit with a Scout and 1,000 credits.

| Look for | What it means | What to do now |
| --- | --- | --- |
| Sector | Your location. A numbered warp connects it to another sector. | Write down your starting number. It varies by universe. |
| Turns | Actions left / maximum you can save. The default start is 100/100. | Budget one turn for each scan, move and port trade. |
| Credits | Your personal spending money. | Note your balance so you can check profit later. |
| Cargo and Cap | Units aboard and total room. Ore, organics and equipment share the same space. | An empty Scout shows 0 cargo and 30 capacity. **Trade** lists each good separately. |

On a small screen, scroll below the controls to see **Sector**, **Port**, **Event** and **Activity**. Use the buttons for the whole trip or type one command at a time in **Command** and press Enter or **Send**. If you already used a button, skip the matching command. Either method sends the same order.

### 1. Scan your starting sector

Select **Travel** and click **Scan · 1 turn** (`SCAN`). This takes effect immediately. Look for “Scan complete” and open **Intel → View scans** to find your sector. Seeing a price on arrival tells you what's local. A scan saves it for later comparisons.

Read **Port** from the port's point of view. Each commodity has its own line.

| Port or scan says | What you can do in Trade | What to check |
| --- | --- | --- |
| SELL | **Buy from port** | Units in stock, price and free cargo space |
| BUY | **Sell to port** | Units wanted, price and units you carry |

**Qty** is how much the port already holds. Look for **wanted** to see what it can still buy. For example, a port with 15 on hand and 85 wanted can take up to 85 more.

### 2. Scout a second port

1. In **Travel**, choose a number under **Local warps**. Read **Review command**. **Cancel** or Escape closes the preview for free. An unexplored destination may cost credits on entry, even when the move itself shows zero credits.
2. Choose **Confirm** to fly. Check that **Sector** changed. Read **Activity** for any loss on arrival.
3. Scan the new sector. If **Port** shows a BUY line, compare its price with the price you recorded for the same good. If there's no port, the scan still records hazards.

### 3. Find a price worth the trip

Choose **Intel → Market** (`MARKET`). Here **BUY @** means *you buy there* and **SELL @** means *you sell there*. A positive **spread** is the number of credits you could earn per unit before travel losses.

No positive spread yet? Look at all three goods. Take another warp and scan again, or return to the starting sector and try another exit. Two ports selling ore cannot make an ore trade between them.

### 4. Write down the route before loading

Choose **Intel → Trade routes** (`ROUTE`) for up to three suggestions. **Trade → Find routes** searches only the commodity selected in that form. For a first trip, favor a short path with recent scans, no recorded threats and few unknowns.

**Write down the commodity, buying sector, selling sector, prices and path before changing panels.** Switching panels clears the result below the controls. The planner looks for a fresh purchase, so a full ship can make the suggestion disappear too.

The first number in **Path** is where you are. Each following number is one move. Follow **Travel** to the sector marked **Buy in**, even if that means flying back the way you came. The planner budgets a turn per move plus one for buying and one for selling. Add a turn for each extra scan and allow for the trip back if you need one. [See a four-turn example](#a-four-turn-trade).

### 5. Buy a small load at the supplier

At the supplier, open **Trade**. Choose **Buy from port**, the matching **Commodity**, and **3** under **Units**. Use fewer if stock, credits, room or the buyer's demand is tight. Keep credits for unexpected entry losses.

Choose **Preview trade**. Check the item, price per unit, negative credit change and turn cost. If the buyer's last price still beats your purchase price and the trip looks worthwhile, **Confirm**. Check that **Cargo** rose and **Credits** fell. The Activity entry records what you actually paid.

### 6. Deliver the cargo and count your profit

Follow the remaining numbers in **Travel**, one confirmed move at a time. At the buyer, open **Trade**, switch to **Sell to port**, choose the same item and enter the units you carry. Select **Preview trade** and look for a positive credit change. If the offer fell, compare other buyers and the cost of getting there before accepting a loss. Choose **Confirm** when you're ready to sell.

Check **Cargo** for the drop in units and **Activity** for the sale. Compare your balance with the amount before the trip. A sale can bring in credits and still leave you behind if the journey cost more than the price difference.

### A four-turn trade

Suppose you have already scanned two connected ports and are sitting at the buyer in sector 23. Your route says to buy ore in 7 at 12 and sell in 23 at 18. **Path [23 7 23]** means fly back for supplies, then return here. Substitute your own sectors and prices.

| Turn | What you do | Command equivalent | Ore aboard | Credits |
| --- | --- | --- | ---: | ---: |
| Start | Finish scouting at the buyer | | 0 | 1,000 |
| 1 | Fly to the supplier | `MOVE 7` | 0 | 1,000 |
| 2 | Buy three ore at 12 each | `TRADE BUY ORE 3` | 3 | 964 |
| 3 | Fly back to the buyer | `MOVE 23` | 3 | 964 |
| 4 | Sell three ore at 18 each | `TRADE SELL ORE 3` | 0 | 1,018 |

You spent 36 credits and received 54. **Profit was 18 credits**, or 4.5 per turn, assuming unchanged prices and no hazards. The earlier scouting turns are separate. If you had already been at the supplier, the delivery would have taken three turns. Returning there for another load would cost one more.

Suppose the planner suggested 30 ore. Its profit estimate covers all 30. Use your own quantity when comparing a smaller order with the cost of a risky trip. One 50-credit repair would wipe out this three-unit profit.

### 7. Choose your next goal

Your first useful milestone is a trip you can repeat. Scan both ends again, try a larger load only if the buyer has room and look for something to sell on the return trip. Then choose where to put the money.

| If you enjoy… | Try this next | Measure success by… |
| --- | --- | --- |
| Trading | Compare two runs, including empty return moves. Divide the credits you kept by all the turns spent. | More credits per turn and a second buyer if the first fills up. |
| Exploring | Keep the Scout. Chart a second way to a buyer and check each sector for hazards. | A usable detour on **My map** and recent reports in **Intel**. |
| Building | Save 1,500 credits plus money for another load. Find a [planet](#planets-and-production) within easy reach of a buyer. | Selling your first shipment of locally produced goods. |
| Team play | Join a [corporation](#corporations-and-shared-property), agree on a meeting sector and share a scan. | Another member can use your report to plan a delivery. |
| Climbing the standings | Sell inventory before comparing your balance with `RANKINGS`. | Your personal credits relative to the top ten this season. |

## Rank, rankings and seasons

- **Rank** tracks experience. A successful scan or move earns 10 XP. Each trade earns 15 XP regardless of quantity. The example's two moves and two trades earn 50 XP. Level 2 starts at 50 total XP, level 3 at 150, level 4 at 300. The maximum is level 200.
- **Rankings** lists the ten largest personal credit balances this season, with ties sorted by username. Cargo, hulls, planets, XP and treasury funds do not add to that balance. An upgrade can lower your position while helping you earn more later.
- **Season** shows the current season. Type `SEASON` for its ID and start time. An administrator can begin a new season. Pilots restart with a Scout, starter credits, base turns and a fresh chart. XP, cargo, upgrades, scans, mines, planet ownership, storage and citadels reset. Corporations may be retained with empty treasuries or removed.

**Before you log out**, note your current sector, what you paid for any cargo aboard and the next buyer. Use **Logout** on a shared device. When you return, choose **Refresh**, check **Trade** for cargo, then look at `EVENTS` and recent scans before retracing yesterday's path.

## Map and navigation

Use **Travel** to enter a new sector. **My map** only draws sectors you've discovered. A single dot at the start is normal. Choose a node or **Center on sector** to inspect its known outbound connections and port or planet markers. This costs no turns. The filled node marks your ship, green indicates the Galactic Protectorate and **My sector** returns the view to your ship.

**Preview move** appears for known sectors reachable directly from your ship. Selecting a distant node changes the view. To get there, follow the connections from your current sector one warp at a time. Use **Refresh map** to reload discoveries.

### When to scan again

- **View scans** (`INTEL LIST`) shows the latest available report for each of up to 30 recently scanned sectors. Check the pilot, time in UTC, age, hazards and prices. Reports older than one hour are marked stale. Prices and hazards can change sooner.
- The Scout also refreshes up to eight previously discovered outbound neighbors in sector number order. A scan won't uncover a new neighbor. Other hulls scan the local sector.
- **Market** compares the cheapest stocked supplier and highest buyer with room for each good. **Trade routes** looks for profitable trips you can afford and reach via discovered sectors. A good price on the other side of the map can lose out to a shorter trip.
- Sellers replenish stock and buyers consume it to make room, by default every minute. As a port's stock falls, its price tends to rise. Trading and temporary events can change prices between a scan and a delivery. **Refresh** updates local state. `SCAN` records fresh observations for the planner.

### Events and hazards

The **Event** card describes the current sector. `EVENTS` lists up to 20 active events in known sectors with time remaining. A price effect of 120% raises the affected base price by 20%. That can help when selling and hurt when buying. A raider invasion can take 200, 400 or 600 credits on entry. Protectorate sectors have patrols, shipyards and protection from mine strikes and invasion losses.

A route's **unknown** count tells you how many times you'll enter sectors without a usable hazard scan. “None recorded” only describes the last observations. **Repair and raid reserve** is an estimate used to compare routes. You keep those credits until a loss occurs. Check the move preview and Activity, especially when a route revisits the same sector.

Outside protected space, hostile mines can cost up to 250 credits on entry, or 125 in an Interceptor. A sector's total can include friendly mines. `MINE SWEEP` removes up to ten hostile mines in your current sector and costs a turn even if it finds none. It cannot undo an entry loss. `MINE DEPLOY 2` spends two equipment from your ship and one turn outside the Protectorate. You can pass safely through your own fields and those marked for your current corporation.

## Ships and turns

By default you regain a turn every two minutes until you reach your limit, even while signed out. Servers can change the rate and base limit. Use **Refresh** to check your balance. Extra capacity helps if you often return to a full turn bar. It does not speed up regeneration.

In a Protectorate sector, open **Shipyard → View prices**. Compare how much cargo you actually fill before spending money on a larger hull.

| Hull | Credits | Cargo | Turns above base | Good fit |
| --- | ---: | ---: | ---: | --- |
| Scout | 0 | 30 | 0 | Finding markets and refreshing several scans |
| Trader | 25,000 | 60 | 10 | Short runs where 30 units sell easily |
| Freighter | 60,000 | 90 | 10 | High demand and enough money to fill 90 spaces |
| Interceptor | 50,000 | 40 | 40 | Longer sessions and lower mine repair costs |

Select **Upgrade** and **Cargo** for five more spaces. The first upgrade costs 2,000 credits, the second 4,000 and so on, up to 20 upgrades. **Turns** adds ten to your limit for 1,500 credits times the new upgrade number, up to ten upgrades. Choose **Preview change** to check the price.

For example, if you usually buy only 12 units because the goods are expensive, five more spaces won't help until you can afford over 30. If you regularly fill all 30 and earn 10 credits per unit, five extra units could earn another 50 per trip. At that rate the first cargo upgrade would pay for itself in 40 trips.

**Changing hulls clears upgrades.** A direct purchase charges full price. To get resale credit for a paid hull, **Sell ship** first. You'll receive 70% of its base price and return to a Scout. Reduce cargo to 30 or less before selling. A smaller turn limit can also trim saved turns. You cannot sell the starter Scout.

## Planets and production

1. Choose a sector near a regular buyer. Open **Planet → Inspect planet → Inspect**. An unclaimed planet already has production rates you can compare. **No planet here** also works. Colonization can create a new one. An owned planet is unavailable.
2. Choose **Colonize**, enter an optional name such as Haven and **Preview change**. Confirmation costs 1,500 credits and five turns. Verify **Owner** with `PLANET INFO`. The planet belongs to you personally, even if you lead a corporation.
3. Check **Production/tick** and **Storage**. A tick is one production cycle, normally a minute. A newly created planet makes 10 ore, 6 organics and 3 equipment each cycle, with room for 2,000 of each. Existing worlds vary. Full storage stops growth for that good.
4. Use **Load onto ship** (`PLANET LOAD ORE 5`) to collect stock. Fly to a buyer and sell it. **Unload to planet** (`PLANET UNLOAD ORE 5`) moves cargo the other way. Each transfer takes a turn. Production adds goods to storage. You earn credits by selling them.
5. **Upgrade citadel** takes two turns and costs the acting pilot 5,000 credits times the new level, up to level ten. Check the new level with `PLANET INFO`. If your goal is income, put enough money aside for your next trade first.

## Corporations and shared property

A corporation is a group with chat, shared scans, a treasury and optional shared planets. You can keep trading alone. To try teamwork, open **Corporation → Invitations** or ask another pilot for their group's name.

| Goal | Steps and examples |
| --- | --- |
| Join | Use `CORP JOIN North Star` for an open group or an invitation. If approval is required, use `CORP APPLY North Star` and check `CORP INVITES`. Only a leader can issue an invitation for a closed group. |
| Start a group | `CORP CREATE North Star` makes you leader with open recruitment. `CORP POLICY INVITE` limits entry to invitations. Changing recruitment clears pending requests. |
| Coordinate | Check **Overview** and **Roster**. `CORP SAY Meet in sector 23` appears in members' Activity. Use exact usernames for invitations and role changes. |
| Share a scan | In **Intel**, select **Share with corporation**, enter a sector you scanned and choose **Update access**. Members must have discovered it. Share again after rescanning to replace the copy. `INTEL REVOKE 23` withdraws your share of 23. |
| Pool credits | `CORP DEPOSIT 200` gives the treasury 200 personal credits. Only officers and leaders can use `CORP WITHDRAW 100` or load goods from a corporate planet. All members can contribute goods. |
| Leave | `CORP LEAVE` ends access to shared property and withdraws your scans. The last member needs a successor if the corporation owns a planet, and must settle any remaining funds before dissolving the group. |

### Why does my corporation show zero planets?

A planet you colonize stays personal until you give it away. To keep it, leave the ownership as it is.

**A transfer is permanent.** The corporation receives the planet, citadel and every stored good. You lose personal control. Even the founder loses access after leaving the group.

If that is your intent, visit your planet. Check `CORP INFO` and `PLANET INFO`. Choose **Planet → Transfer to corporation**, type the exact corporation name and select **Preview change**. Check the planet, sector, contents and recipient before choosing **Transfer ownership**. Verify the new owner and the **Planets controlled** count in **Corporation → Overview**.

## When something goes wrong

| What happened | What to try |
| --- | --- |
| “No market intel” or a missing price pair | Scan at a port. For the same good, find both a stocked SELL port and a BUY port with room. Try `MARKET` without a commodity filter. |
| “No profitable route” | Check free cargo space, credits, turns, connected discoveries and hazard costs. Scan another port. A positive spread alone may be too small to cover risk. |
| My hold is full and the route vanished | Follow your saved path or use `MARKET ORE` for ore already aboard. If no pair appears, check **View scans** for BUY lines and use **My map** to reach one. |
| The port won't buy or sell | Verify the sector, commodity and direction. Check **Trade** for units wanted or available. Reduce the order, wait for stock to change or try another port. |
| A price changed | Read the new preview before committing. If an old quote was rejected, refresh and request a fresh preview. |
| “No available warp” | Look under **Travel** for direct destinations. The map may be centered somewhere other than your ship. |
| I ran out of turns | Check scans, market, map, messages or prices while you wait. Refresh after the next regeneration interval. |
| I ran out of credits | Look for cargo you can sell, stock on a planet you own or funds you have permission to withdraw. Waiting restores turns only. |
| A planet says “Storage: restricted” | Inspect the owner. Another pilot's personal planet stays private even inside the same corporation. Check your role before withdrawing corporate goods. |
| “Response interrupted” | Choose **Retry** to reuse the same command receipt. If you cancel, **Refresh** and inspect **Activity**, credits and cargo before placing a new order. |
| The season changed | Refresh, discard old orders, verify your location and scan again. |

## Command reference

Open **Help** for syntax. Enter one line at a time. Replace the example numbers, names and quantities. Use positive whole units. `ORE`, `ORGANICS` and `EQUIPMENT` work wherever a commodity is needed.

| Goal | Examples | Turns per action |
| --- | --- | ---: |
| Check progress and events | `HELP`, `RANKINGS`, `SEASON`, `EVENTS` | 0 |
| Explore | `SCAN`, `MOVE 7` | 1 |
| Compare ports and paths | `MARKET`, `MARKET ORE`, `ROUTE`, `ROUTE EQUIPMENT` | 0 |
| Trade | `TRADE BUY ORE 3`, `TRADE SELL ORE 3` | 1 |
| Read or share scans | `INTEL LIST`, `INTEL SHARE 23`, `INTEL REVOKE 23` | 0 |
| Visit a shipyard | `SHIPYARD`, `SHIPYARD BUY TRADER`, `SHIPYARD SELL`, `SHIPYARD UPGRADE CARGO`, `SHIPYARD UPGRADE TURNS` | 0 |
| Check or give away a planet | `PLANET INFO`, `PLANET TRANSFER North Star CONFIRM` | 0 |
| Establish a colony | `PLANET COLONIZE Haven` | 5 |
| Move goods | `PLANET LOAD ORE 5`, `PLANET UNLOAD ORE 5` | 1 |
| Improve a citadel | `PLANET UPGRADE CITADEL` | 2 |
| Manage a group | `CORP INFO`, `CORP ROSTER`, `CORP INVITE Ada`, `CORP ROLE Ada OFFICER` | 0 |
| Check mine commands | `MINE INFO` | 0 |
| Manage a minefield | `MINE DEPLOY 2`, `MINE SWEEP` | 1 |

### Confirming changes

Moves, trades, ship changes, planet changes, mine actions and corporation administration open a review first. Check the turn cost, credit change and risk. Scans, information requests, corporation chat and scan sharing submit immediately. An action can still spend credits or change ownership even if it costs zero turns.

See [corporation permissions and recruitment](CORPORATIONS.md), [intelligence and ships](INTELLIGENCE.md) and [command receipts and retries](COMMANDS.md) for more detail.

## Messages and support

Choose **Messages → Compose**. Fill in **To** with the exact username, enter a **Body**, then choose **Send Message**. Check **Sent** for your copy. Open **Inbox** to reply, delete, download attachments or **Report** received spam or abuse. **Back to flight** returns you to the ship.

For a game problem, use **Report A Bug** in the footer. Include your sector, the action you took, what you expected and the exact message you saw. For example, “In sector 23 I chose Sell to port for 3 ore. The panel showed 5 wanted, but the preview said demand was saturated.” Remove passwords, session tokens and private information from the report and any screenshots.
