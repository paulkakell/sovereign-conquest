"""Test the standalone website at desktop, tablet and phone widths."""
import os
from pathlib import Path
import shutil
from urllib.parse import urljoin, urlsplit

from playwright.sync_api import sync_playwright

base = "http://127.0.0.1:8080"
portal = "https://portal.sovereignconquest.org/"
repository = "https://github.com/paulkakell/sovereign-conquest"
package = "https://github.com/users/paulkakell/packages/container/package/sovereign-conquest"
screenshots = os.getenv("SITE_SCREENSHOTS")
chrome = os.getenv("SC_CHROME") or shutil.which("google-chrome") or shutil.which("chromium")
root = Path(__file__).resolve().parents[1]
version = (root / "VERSION").read_text().strip()
paths = ["/", "/docs/", "/roadmap/"]


def practice(tab):
    """Try both choices at each stop and reconcile the run with the printed ledger."""
    lesson = tab.locator("#lesson")
    assert lesson.is_visible()
    rows = tab.locator("#practice tbody tr")
    actions = ["Scan sector", "Move to #23", "Scan sector", "Trade routes",
               "Move to #7", "Buy from port", "Move to #23", "Sell to port"]
    assert rows.count() == len(actions)
    for index, action in enumerate(actions):
        buttons = lesson.locator("#choices button")
        assert buttons.count() == 2
        before = lesson.locator(".instruments").inner_text()
        correct = next(i for i, label in enumerate(buttons.all_text_contents()) if action in label)
        buttons.nth(1 - correct).click()
        assert lesson.locator("#hint").inner_text()
        assert lesson.locator(".instruments").inner_text() == before
        assert tab.evaluate("document.documentElement.scrollWidth <= innerWidth")
        buttons.nth(correct).press("Enter")
        assert lesson.locator("#prompt").evaluate("h => h === document.activeElement")
        assert not lesson.locator("#hint").inner_text()
        turns, credits, ore = rows.nth(index).locator("td").all_text_contents()
        assert lesson.locator("#simTurns").inner_text() == turns
        assert lesson.locator("#simCredits").inner_text() == credits
        assert lesson.locator("#simOre").inner_text() == ore + " / 30"
        sector = "23" if index in (1, 2, 3, 6, 7) else "7"
        assert lesson.locator(".here").get_attribute("id") == "port" + sector
    assert lesson.locator("#simCredits").inner_text() == "1,018"
    assert lesson.locator("#simTurns").inner_text() == "93"
    assert lesson.locator("#graduated").is_visible()
    lesson.locator("#restart").click()
    assert lesson.locator("#simCredits").inner_text() == "1,000"
    assert lesson.locator("#quote23").inner_text() == "Unexplored"
    assert not lesson.locator("#graduated").is_visible()
    for summary in tab.locator(".chapters summary").all():
        summary.click()
        assert tab.evaluate("document.documentElement.scrollWidth <= innerWidth")
        summary.click()


with sync_playwright() as playwright:
    browser = playwright.chromium.launch(executable_path=chrome)
    for width in (1440, 1024, 768, 390, 320):
        ctx = browser.new_context(viewport={"width": width, "height": 940},
                                  permissions=["clipboard-read", "clipboard-write"])
        tab = ctx.new_page()
        issues = []
        tab.on("pageerror", lambda error: issues.append(str(error)))
        tab.on("console", lambda message: issues.append(message.text) if message.type == "error" else None)
        tab.on("response", lambda response: issues.append(response.url) if response.status >= 400 else None)
        tab.on("request", lambda request: issues.append(request.url) if not request.url.startswith(base + "/") else None)
        targets = set()
        for path in paths:
            response = tab.goto(base + path)
            assert response.ok and "default-src 'none'" in response.headers["content-security-policy"]
            tab.evaluate("document.fonts.ready")
            assert tab.locator("h1").count() == 1
            assert tab.locator("header [aria-current=page]").get_attribute("href") == path
            assert tab.evaluate("document.documentElement.scrollWidth <= innerWidth"), (width, path)
            hrefs = set(tab.locator("a").evaluate_all("links => links.map(a=>a.getAttribute('href'))"))
            assert {portal, repository} <= hrefs
            assert response.headers["x-site-version"] == version
            assert repository + "/releases/tag/v" + version in hrefs
            assert not any("/releases/tag/site-v" in href for href in hrefs)
            assert tab.locator(".fine a").first.inner_text() == "Release " + version
            if path == "/docs/":
                assert version in tab.locator("#release h2").inner_text()
            elif path == "/roadmap/":
                assert version in tab.locator(".milestone").first.inner_text()
                assert "/docs/#release" in hrefs
            else:
                assert tab.locator(".version").is_visible()
                assert version in tab.locator(".version").inner_text()
                assert "/docs/#release" in hrefs
            for href in hrefs:
                url = urlsplit(urljoin(base + path, href))
                if url.netloc == "127.0.0.1:8080":
                    assert url.path in paths, href
                    if url.fragment:
                        targets.add((url.path, url.fragment))
                else:
                    assert url.scheme == "https" and url.netloc in {"github.com", "portal.sovereignconquest.org"}
            if screenshots and width in (1440, 390, 768):
                tab.screenshot(path=str(Path(screenshots) / f"site-{path.strip('/') or 'home'}-{width}.png"), full_page=True)
            if path == "/docs/":
                practice(tab)
            if path != "/roadmap/":
                assert {package + "?tag=" + version, package + "?tag=site-" + version, package + "-site"} <= hrefs
                prefix = "docker pull ghcr.io/paulkakell/sovereign-conquest:"
                assert tab.locator(".command code").all_text_contents() == [prefix + version, prefix + "site-" + version]
                for button in tab.locator(".copy").all():
                    button.click()
                    text = tab.evaluate("navigator.clipboard.readText()")
                    assert text == button.locator("..").locator("code").inner_text()
                    assert text.startswith("docker pull ghcr.io/paulkakell/sovereign-conquest")
            if width <= 860:
                tab.locator(".menu").click()
                assert tab.locator("#pages").is_visible()
                tab.keyboard.press("Escape")
                assert not tab.locator("#pages").is_visible()
        for path in paths:
            tab.goto(base + path)
            for target, anchor in sorted(targets):
                if target == path:
                    assert tab.locator("#" + anchor).count() == 1, (target, anchor)
        if width <= 860:
            tab.locator(".menu").click()
        tab.locator('header a[href="/docs/"]').click()
        tab.wait_for_url(base + "/docs/")
        assert not issues, issues
        print("Passed", width, "px", len(targets), "internal targets")
        ctx.close()
    # The full ledger, regular walkthrough and troubleshooting also work without JS.
    plain = browser.new_page(java_script_enabled=False, viewport={"width": 320, "height": 860})
    plain.goto(base + "/docs/")
    assert plain.locator("#lesson").is_hidden()
    plain.locator("#practice summary").click()
    assert plain.locator("#practice tbody tr").last.is_visible()
    assert plain.locator(".steps li").count() == 8
    assert plain.locator("#stuck summary").first.is_visible()
    plain.close()
    browser.close()
