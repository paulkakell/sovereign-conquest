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
paths = ["/", "/docs/", "/roadmap/"]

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
            if path != "/roadmap/":
                assert {package + "?tag=01.09.00", package + "?tag=site-01.00.00", package + "-site"} <= hrefs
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
    browser.close()
