"""Exercise the shipped player client with an isolated, deterministic API fixture."""
from pathlib import Path
import os
import shutil
from urllib.parse import urlsplit

from playwright.sync_api import expect, sync_playwright

ROOT = Path(__file__).resolve().parents[1] / "web" / "static"
BASE = "http://127.0.0.1:39991"
PILOT = {
    "username": "Pilot", "corp_name": "Night Watch", "corp_role": "LEADER",
    "ship_type": "SCOUT", "season_id": 3, "sector_id": 7, "credits": 1000,
    "turns": 100, "turns_max": 100, "cargo_max": 30, "cargo_ore": 4,
    "cargo_organics": 0, "cargo_equipment": 0,
}
SECTOR = {
    "id": 7, "name": "Sol", "warps": [2, 99], "is_protectorate": True,
    "planet": {"name": "Terra", "owner": "Pilot", "owner_type": "PLAYER"},
    "event": {"title": "Surplus", "commodity": "ORE", "price_percent": 80},
}
MESSAGE = {
    "id": 100, "subject": "<svg onload=alert(1)>", "from": "Ace", "to": "Pilot",
    "body": "Hello", "attachments": [{"id": 2, "filename": "receipt.txt"}],
}
STATE = {
    "ok": True, "state": PILOT, "sector": SECTOR,
    "logs": [{"kind": "CORP", "message": "Latest"}, {"kind": "TRADE", "msg": "Previous"}],
}


def run(page):
    calls, errors = [], []
    state = STATE.copy()
    page.on("pageerror", lambda error: errors.append(str(error)))
    change_required = True
    fail_once = False
    reject_once = False
    revoked = False

    def route_request(route):
        nonlocal change_required, fail_once, reject_once
        request = route.request
        url = urlsplit(request.url)
        assert request.url.startswith(BASE + "/")
        path = url.path
        if not path.startswith("/api/"):
            file = ROOT / (path.lstrip("/") or "index.html")
            if file.resolve().parent != ROOT or not file.is_file():
                route.fulfill(status=404)
                return
            route.fulfill(path=file, headers={"Content-Security-Policy":
                          "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'"})
            return
        payload = request.post_data_json if "json" in request.headers.get("content-type", "") else {}
        calls.append((path, payload, request.headers.get("authorization")))
        if path == "/api/state" and revoked:
            route.fulfill(status=401, json={"code": "session_revoked", "error": "Session revoked."})
            return
        if path == "/api/messages/attachments/2":
            route.fulfill(body="Receipt", content_type="text/plain")
            return
        if path == "/api/command" and fail_once:
            fail_once = False
            route.abort()
            return
        if path == "/api/command" and reject_once:
            reject_once = False
            route.fulfill(status=409, json={"error": "STALE_QUOTE", "message": "Quote changed. Refresh."})
            return
        if path == "/api/change_password":
            change_required = False
        data = {
            "/api/version": {"version": (ROOT.parents[1] / "VERSION").read_text().strip()},
            "/api/help": {"help": ["SCAN", "MOVE"]},
            "/api/state": {**state, "state": {**state["state"], "must_change_password": change_required}},
            "/api/change_password": {"ok": True, "token": "renewed"},
            "/api/preview": {"ok": True, "message": "Review order", "turns": 1,
                             "credits": -30, "risk": "Known hazard", "quote": "quote-1"},
            "/api/command": {**STATE, "message": "Completed"},
            "/api/messages/unread_count": {"unread": 1},
            "/api/messages/inbox": {"messages": [MESSAGE]},
            "/api/messages/sent": {"messages": [MESSAGE]},
            "/api/messages/mark_read": {"ok": True},
            "/api/bug_report": {"ok": True},
            "/api/map": {"sectors": [{"id": 2, "name": "North", "warps": [7]}]}
            if url.query == "after=7" else {"next_after": 7, "sectors": [SECTOR]},
        }
        if path not in data:
            errors.append("Unexpected path " + path)
            route.fulfill(status=404)
            return
        route.fulfill(json=data[path])

    page.route("**/*", route_request)
    page.add_init_script("if (!localStorage.length) localStorage.setItem('token', 'legacy');")
    page.goto(BASE)
    loc = page.locator
    expect(loc("#pwChangePanel")).to_be_visible()
    expect(loc("#game")).to_be_hidden()
    expect(loc("#auth .pilot-intro a")).to_have_attribute("href", "https://sovereignconquest.org/docs/#start")
    assert page.evaluate("localStorage.getItem('token')") is None
    page.fill("#oldPass", "old-password")
    page.fill("#newPass", "new-password")
    page.click("#pwChangeForm button[type='submit']")
    expect(loc("#game")).to_be_visible()
    assert page.evaluate("localStorage.getItem('sovereign_token')") == "renewed"
    assert any(c[0] == "/api/change_password" and c[2] == "Bearer legacy" for c in calls)
    expect(loc("#eventDetails")).to_contain_text("Price effect: 80%")
    expect(loc("#log .logline")).to_have_count(2)
    expect(loc("#log .logline").first).to_have_text("[CORP] Latest")
    expect(loc("#adminMapBtn")).to_be_hidden()

    def commands():
        return [c[1] for c in calls if c[0] == "/api/command"]

    def panel(name):
        page.click(f'button[data-panel="{name}Panel"]')
        assert page.evaluate("document.documentElement.scrollWidth <= innerWidth"), name

    def review():
        expect(loc("#commandReview")).to_be_visible()
        expect(loc("#reviewCost")).to_contain_text("Credits: -30")

    page.fill("#commandInput", "CORP WITHDRAW 500")
    summary = loc("#tradeGuide summary")
    lesson = loc("[data-guide-panel]:visible")
    expect(lesson).to_have_count(0)
    summary.press("Enter")
    expect(lesson).to_contain_text("Scan your starting sector")
    expect(loc("#guideHint")).to_contain_text("No port here")
    expect(loc("#guideBack")).to_be_disabled()
    expect(loc("#tradeGuide a")).to_have_attribute("rel", "noopener noreferrer")
    loc("#guideNext").press("Enter")
    expect(lesson).to_contain_text("Scout a second port")
    page.click("#guideBack")
    expect(loc("#guideProgress")).to_have_text("Step 1 of 7")
    for step, target in enumerate(["travel", "travel", "intel", "intel", "trade", "trade", "ship"], 1):
        expect(loc("#guideProgress")).to_have_text(f"Step {step} of 7")
        expect(lesson).to_have_count(1)
        expect(lesson).to_have_attribute("data-guide-panel", target + "Panel")
        page.click("#guideOpen")
        expect(loc(f'button[data-panel="{target}Panel"]')).to_be_focused()
        expect(loc(f"#{target}Panel")).to_be_visible()
        assert page.evaluate("document.documentElement.scrollWidth <= innerWidth"), step
        page.click("#guideNext")
    expect(summary).to_be_focused()
    expect(lesson).to_have_count(0)
    expect(loc("#commandInput")).to_have_value("CORP WITHDRAW 500")
    assert not any(path in ("/api/command", "/api/preview") for path, _, _ in calls)

    summary.click()
    state["state"] = {**PILOT, "turns": 0}
    page.click("#refreshBtn")
    expect(loc("#guideHint")).to_contain_text("Out of turns")
    state["state"] = {**PILOT, "cargo_ore": PILOT["cargo_max"]}
    page.click("#refreshBtn")
    expect(loc("#guideHint")).to_contain_text("Cargo full")
    state["state"] = PILOT
    state["sector"] = {**SECTOR, "port": {
        "ore_mode": "SELL", "ore_qty": 12, "ore_price": 10,
        "organics_mode": "BUY", "organics_qty": 7, "organics_base_qty": 10, "organics_price": 19,
    }}
    page.click("#refreshBtn")
    expect(loc("#guideHint")).to_contain_text("buying organics")
    expect(loc("#portDetails")).to_contain_text("Ore: SELL · Buy from port")
    expect(loc("#portDetails")).to_contain_text("Organics: BUY · Sell to port")
    expect(loc("#portDetails")).to_contain_text("Qty=7 on hand · 3 wanted")
    expect(loc("#portDetails")).to_contain_text("Equipment: Quote unavailable")
    summary.click()
    panel("trade")
    page.select_option("#tradeItem", "ORGANICS")
    expect(loc("#marketHint")).to_contain_text("3 units wanted")
    page.select_option("#tradeItem", "ORE")
    expect(loc("#marketHint")).to_contain_text("12 units in stock")
    state["sector"] = SECTOR
    page.fill("#tradeQty", "2")
    page.click("#tradeForm button[type=submit], #tradeForm button:not([type])")
    review()
    expect(loc("#reviewRisk")).to_have_text("Known hazard")
    page.keyboard.press("Escape")
    expect(loc("#commandReview")).to_be_hidden()
    assert not commands()
    page.click("#tradeForm button:not([type])")
    review()
    page.click("#confirmCommand")
    expect(loc("#actionStatus")).to_have_text("Completed")
    first = commands()[0]
    assert first["type"] == "TRADE" and first["action"] == "BUY" and first["quantity"] == 2
    assert first["quote"] == "quote-1" and first["request_id"] and first["season_id"] == 3
    expect(loc("#log .logline")).to_have_count(2)
    panel("map")
    expect(loc("#starChart button")).to_have_count(2)
    expect(loc("#starChart")).not_to_contain_text("#99")
    loc("#starChart button", has_text="#2").click()
    expect(loc("#mapDetail")).to_contain_text("North")
    page.click("#mapTravel button")
    review()
    reject_once = True
    page.click("#confirmCommand")
    expect(loc("#actionStatus")).to_contain_text("Quote changed")
    assert commands()[-1]["to"] == 2
    expect(loc("#sendCmdBtn")).to_be_enabled()
    panel("planet")
    page.select_option("#planetAction", "TRANSFER")
    page.fill("#transferName", "Night Watch")
    page.click("#planetSubmit")
    review()
    expect(loc("#reviewRisk")).to_contain_text("lose personal control")
    page.click("#cancelCommand")
    panel("ship")
    page.select_option("#shipName", "FREIGHTER")
    page.click("#shipForm button:not([type])")
    review()
    page.click("#cancelCommand")
    panel("corp")
    page.select_option("#corpAction", "ROLE")
    page.fill("#corpArg", "Ada")
    page.select_option("#corpRole", "OFFICER")
    page.click("#corpSubmit")
    review()
    page.click("#cancelCommand")
    panel("intel")
    page.click("#intelForm button")
    expect(loc("#actionStatus")).to_have_text("Completed")
    assert commands()[-1]["action"] == "SHARE"
    panel("travel")
    page.fill("#commandInput", "planet load ore 4")
    page.press("#commandInput", "Enter")
    review()
    fail_once = True
    page.click("#confirmCommand")
    expect(loc("#confirmCommand")).to_have_text("Retry")
    page.click("#confirmCommand")
    expect(loc("#cmdMsg")).to_have_text("Completed")
    assert commands()[-2] == commands()[-1] and commands()[-1]["quantity"] == 4
    assert commands()[-1]["request_id"] != first["request_id"]
    page.click("#messagesNavBtn")
    expect(loc("#dmInbox .msgmeta strong")).to_have_text(MESSAGE["subject"])
    expect(loc("#dmInbox svg")).to_have_count(0)
    with page.expect_download() as download:
        loc("#dmInbox button", has_text="receipt.txt").click()
    assert download.value.suggested_filename == "receipt.txt"
    assert ("/api/messages/attachments/2", {}, "Bearer renewed") in calls
    page.click("#sentTabBtn")
    expect(loc("#dmSent .msgitem")).to_have_count(1)
    expect(loc("#dmSent button", has_text="Report")).to_have_count(0)
    expect(loc("#dmSent button", has_text="Reply")).to_have_count(0)
    page.click("#flightBtn")
    page.goto(BASE + "/bug.html")
    page.fill("#bugSubject", "Feedback")
    page.fill("#bugBody", "Details")
    page.click("#bugForm button")
    expect(loc("#bugMsg")).to_contain_text("sent")
    assert ("/api/bug_report", {}, "Bearer renewed") in calls
    page.goto(BASE)
    expect(loc("#game")).to_be_visible()
    summary.click()
    page.click("#guideNext")
    revoked = True
    page.click("#refreshBtn")
    expect(loc("#game")).to_be_hidden()
    expect(loc("#authMsg")).to_have_text("Session revoked.")
    expect(loc("#tradeGuide")).to_have_js_property("open", False)
    expect(loc("#guideProgress")).to_have_text("Step 1 of 7")
    expect(loc("#guideHint")).to_be_empty()
    assert page.evaluate("localStorage.length") == 0
    assert not errors, errors


if __name__ == "__main__":
    with sync_playwright() as playwright:
        chrome = os.getenv("SC_CHROME") or shutil.which("google-chrome") or shutil.which("chromium")
        if not chrome:
            raise RuntimeError("Install Google Chrome or Chromium to run player browser tests")
        browser = playwright.chromium.launch(executable_path=chrome, headless=True)
        try:
            for width in [360, 1280]:
                page = browser.new_page(viewport={"width": width, "height": 820})
                page.set_default_timeout(6000)
                run(page)
                page.close()
                print(f"Player browser regression passed at {width}px")
        finally:
            browser.close()
