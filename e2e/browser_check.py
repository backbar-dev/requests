"""Open every page in a real browser and fail on anything the CSP blocks.

Unit tests cannot show that htmx and Alpine work under the app's Content
Security Policy; a browser can. This script signs in through the dev
stand-in, opens each page at desktop and phone width, and fails on any CSP
violation, console error or failed request. While the starter's notes are
still in the app, it then adds a note through the htmx form and checks the
Alpine counter; once the notes have been removed, it skips those steps.
It checks a member can stay on an unfinished reply and leave after sending.
It also prints warnings, which never fail the check, for the habits that
docs/DESIGN.md asks pages to avoid. Add each new page to PAGES.

    make run            # in one terminal
    python3 e2e/browser_check.py http://localhost:8080

Needs: pip install playwright && playwright install chromium
"""

import sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from threading import Thread

from playwright.sync_api import Error as PlaywrightError
from playwright.sync_api import TimeoutError as PlaywrightTimeout
from playwright.sync_api import expect, sync_playwright

BASE = (sys.argv[1] if len(sys.argv) > 1 else "http://localhost:8080").rstrip("/")
PAGES = [
    ("/", None),
    ("/privacy", None),
    ("/access", None),
    ("/requests", "staff@example.org|user"),
    ("/requests/new", "staff@example.org|user"),
    ("/admin/report", "staff@example.org|user,admin"),
    ("/admin/history", "staff@example.org|user,admin"),
    ("/admin", "staff@example.org|user,admin"),
    ("/elements", None),
]
# Pages that must refuse, and show the app's error page while doing so.
REFUSED = {("/admin", "staff@example.org|user"): 403}
PAGES += list(REFUSED)
WIDTHS = [1280, 390, 320]

# Compare rendered geometry with the first page at each viewport. Measure
# relative to the bar so scrolling and subpixel gutters do not move the logo.
HEADER_JS = """async () => {
  await document.fonts.ready;
  const bar = document.querySelector('.masthead');
  const logo = bar.querySelector('.masthead-name img').getBoundingClientRect();
  const box = bar.getBoundingClientRect(), css = getComputedStyle(bar);
  return {height: box.height, padding: css.padding, gap: css.gap,
          logoWidth: logo.width, logoHeight: logo.height,
          inset: logo.left - box.left, top: logo.top - box.top};
}"""


def sign_in(page, identity):
    email, roles = identity.split("|")
    page.goto(BASE + "/dev/identity")
    page.fill("input[name=email]", email)
    page.fill("input[name=roles]", roles)
    if page.locator("input[name=team]").count():
        page.fill("input[name=team]", "browser-team")
    page.click("form button")


def has_notes(browser):
    """Whether the starter's notes page is still in the app."""
    ctx = browser.new_context()
    page = ctx.new_page()
    sign_in(page, "staff@example.org|user")
    page.wait_for_load_state("networkidle")
    resp = page.goto(BASE + "/notes")
    ctx.close()
    return resp is not None and resp.status != 404


# Habits docs/DESIGN.md asks pages to avoid. Each is reported as a warning
# and never fails the check: the author may have a reason for the page.
DESIGN_JS = """(width) => {
  const out = [];
  const shown = el => { const r = el.getBoundingClientRect(); return r.width > 0 && r.height > 0; };
  for (const a of document.querySelectorAll('.menu a, .menu button')) {
    if (!shown(a)) continue;
    const s = getComputedStyle(a), lh = parseFloat(s.lineHeight) || parseFloat(s.fontSize) * 1.3;
    if (a.getBoundingClientRect().height - parseFloat(s.paddingTop) - parseFloat(s.paddingBottom) - parseFloat(s.borderBottomWidth) > lh * 1.5)
      out.push('the menu item "' + a.textContent.trim() + '" breaks across two lines');
  }
  const badges = [...document.querySelectorAll('main .badge')].filter(shown).length;
  if (badges > 12) out.push(badges + ' badges on one page; a column of states reads better as .status');
  const h1 = document.querySelectorAll('main h1').length;
  if (h1 !== 1) out.push(h1 + ' h1 headings; a page has exactly one');
  for (const t of document.querySelectorAll('main table'))
    if (!t.closest('.table-wrap')) out.push('a table outside .table-wrap, which cannot scroll on a phone');
  if (width >= 1024) {
    let widest = 0;
    for (const p of document.querySelectorAll('main p, main li, main dd')) {
      const text = p.textContent.trim();
      if (text.length < 160 || !shown(p)) continue;
      const lh = parseFloat(getComputedStyle(p).lineHeight) || 26;
      const lines = Math.max(1, Math.round(p.getBoundingClientRect().height / lh));
      if (lines > 1) widest = Math.max(widest, Math.round(text.length / lines));
    }
    if (widest > 85) out.push('a paragraph about ' + widest + ' characters wide; keep lines within the measure');
  }
  return out;
}"""


def main():
    problems = []
    warnings = []
    with sync_playwright() as p:
        browser = p.chromium.launch()
        notes = has_notes(browser)
        pages = PAGES if notes else [pg for pg in PAGES if pg[0] != "/notes"]
        for width in WIDTHS:
            reference = None
            for path, identity in pages:
                ctx = browser.new_context(viewport={"width": width, "height": 900})
                page = ctx.new_page()
                if identity:
                    sign_in(page, identity)
                    page.wait_for_load_state("networkidle")
                seen = []
                page.on("console", lambda m: seen.append(f"console {m.type}: {m.text}") if m.type in ("error", "warning") else None)
                page.on("pageerror", lambda e: seen.append(f"page error: {e}"))
                page.on("requestfailed", lambda r: seen.append(f"request failed: {r.url} ({r.failure})"))
                resp = page.goto(BASE + path)
                page.wait_for_load_state("networkidle")
                want = REFUSED.get((path, identity), 200)
                if resp is None or resp.status != want:
                    seen.append(f"status {resp.status if resp else 'none'}")
                overflow = page.evaluate("document.documentElement.scrollWidth > window.innerWidth")
                if overflow:
                    seen.append("the page scrolls sideways")
                if want != 200:
                    # The browser logs the page's own refusal; that is the point.
                    seen = [s for s in seen if f"status of {want}" not in s]
                    if not page.locator("main h1").count():
                        seen.append("the refusal is not the app's error page")
                if want == 200:
                    geometry = page.evaluate(HEADER_JS)
                    if reference is None:
                        reference = geometry
                    for name, value in geometry.items():
                        if reference[name] != value:
                            seen.append(f"masthead {name} changed from {reference[name]} to {value}")
                problems += [f"{path} at {width}px: {s}" for s in seen]
                if want == 200:
                    warnings += [f"{path} at {width}px: {w}" for w in page.evaluate(DESIGN_JS, width)]
                ctx.close()

        check_reply_draft(browser)
        check_demo_switch(browser)
        problems += check_wide_table(browser)
        if notes:
            problems += check_notes_form(browser)
        browser.close()

    for line in warnings:
        print("WARN", line)
    for line in problems:
        print("FAIL", line)
    if problems:
        sys.exit(1)
    extra = ", the htmx form, a refused note, the counter and the menu" if notes else ""
    print(f"ok: {len(pages) * len(WIDTHS)} page views and a member reply{extra}")


def check_demo_switch(browser):
    """Exercise the real switch script across a fixed inbox return without signing in."""
    # Like the club and its switch service, use sibling hosts on one site.
    inbox = "https://requests.demo.test/requests"
    request_id = "01KBP000000000000000000001"
    thread = f"{inbox}/{request_id}"
    switch = "https://auth.demo.test/switch"
    script = Path(__file__).resolve().parents[1] / "internal/web/static/js/ux.js"

    def check(*, elapsed=0, visit="first", action="Switch", reopens=False, account="Administrator", visible=True,
              stopped=False):
        with browser.new_context(service_workers="block") as ctx:
            page = ctx.new_page()
            start = 1_700_000_000  # Playwright Python takes Unix seconds.
            page.clock.set_fixed_time(start)
            header = f"""<main><header class="actor-label" data-visit="{{}}" data-account="{{}}">
                <a class="demo-switch" href="{switch}">Switch</a></header>"""
            ux = '</main><script src="/ux.js"></script>'
            automatic = '<script>document.querySelector(".demo-switch").click()</script>'
            pages = {
                thread: (header.format("first", "Member")
                         + f'<div id="thread-summary"><a href="{switch}">Other</a></div>'
                         + f'<a href="{inbox}">Inbox</a>'
                         + ux + (automatic if action == "script" else "")),
                switch: "<p>Switched</p>",
                inbox: (header.format(visit, account)
                        + (f'<a class="queue-row-link" id="request-{request_id}" '
                           f'href="{thread}?from=inbox">Enquiry</a>' if visible else "<p>No enquiries</p>")
                        + ux),
                thread + "?from=inbox": "<p>Reopened</p>",
            }

            def serve(route):
                if stopped and route.request.url == switch:
                    route.fulfill(status=204)
                elif route.request.url == "https://requests.demo.test/ux.js":
                    route.fulfill(path=script, content_type="text/javascript")
                else:
                    route.fulfill(body=pages[route.request.url], content_type="text/html")

            page.route("**/*", serve)
            page.goto(thread)
            if stopped:
                target = page.get_by_role("link", name="Inbox").bounding_box()
                assert target
                with page.expect_response(switch, timeout=5000) as response:
                    page.get_by_role("link", name="Switch").click(no_wait_after=True)
                assert response.value.status == 204
                # Click without waiting for the switch to commit a page.
                # A later visit must not reopen the previous enquiry.
                page.mouse.click(target["x"] + target["width"] / 2, target["y"] + target["height"] / 2)
            else:
                if action == "keyboard":
                    page.get_by_role("link", name="Switch").press("Enter")
                elif action != "script":
                    page.get_by_role("link", name=action).click()
                expect(page.get_by_text("Switched")).to_be_visible()
                page.clock.set_fixed_time(start + elapsed)
                page.goto(inbox)
            if not visible:
                expect(page.get_by_text("No enquiries")).to_be_visible()
                return
            if not reopens:
                # A premature redirect would take away the row before this click.
                page.get_by_role("link", name="Enquiry").click(timeout=3000)
            expect(page.get_by_text("Reopened")).to_be_visible()

    check(elapsed=90, reopens=True)
    check(elapsed=299.999, action="keyboard", reopens=True)
    check(elapsed=300)
    check(elapsed=-1)
    check(account="Member")
    check(visible=False)
    check(visit="reset")
    check(action="script")
    check(action="Other")
    check(stopped=True)
    check_immediate_switch(browser, script, request_id)


def check_immediate_switch(browser, script, request_id):
    """Switch back to a member by redirect, with no sign-in page in between."""
    # WebKit needs a real redirect. Two ports model the demo’s separate
    # origins on one site. Keep Circuit’s opener policy: without it an
    # outgoing pagehide can run early enough to hide a lost return.
    class Handler(BaseHTTPRequestHandler):
        def log_message(self, *args):
            pass

        def do_GET(self):
            if self.server is auth and self.path == "/switch":
                self.send_response(303)
                self.send_header("Location", inbox)
                self.end_headers()
            elif self.server is app and self.path in files:
                self.send_response(200)
                self.send_header("Cross-Origin-Opener-Policy", "same-origin")
                self.send_header("Content-Type", "text/javascript" if self.path == "/ux.js" else "text/html")
                self.end_headers()
                self.wfile.write(files[self.path])
            else:
                self.send_error(404)

    address = ("127.0.0.1", 0)
    with ThreadingHTTPServer(address, Handler) as app, ThreadingHTTPServer(address, Handler) as auth:
        inbox = f"http://127.0.0.1:{app.server_port}/requests"
        switch = f"http://127.0.0.1:{auth.server_port}/switch"
        thread = f"/requests/{request_id}"
        header = (f'<main><div class="actor-label" data-visit="one" data-account="{{}}">'
                  f'<a class="demo-switch" href="{switch}">Switch</a></div>')
        ux = '</main><script src="/ux.js"></script>'
        row = f'<a id="request-{request_id}" class="queue-row-link" href="{thread}?from=inbox">Open</a>'
        files = {
            thread: (header.format("Administrator") + '<div id="thread-summary"></div>' + ux).encode(),
            "/requests": (header.format("Member") + row + ux).encode(),
            thread + "?from=inbox": b"<p>Reopened</p>",
            "/ux.js": script.read_bytes(),
        }
        for server in (app, auth):
            Thread(target=server.serve_forever, args=(0.05,), daemon=True).start()
        try:
            with browser.new_context(service_workers="block") as ctx:
                page = ctx.new_page()
                page.goto(f"{inbox}/{request_id}")
                page.get_by_role("link", name="Switch").click()
                expect(page.get_by_text("Reopened")).to_be_visible()
        finally:
            auth.shutdown()
            app.shutdown()


def check_reply_draft(browser):
    """Cancel leaving a draft, then recover a saved reply after losing its response."""
    ctx = browser.new_context(viewport={"width": 390, "height": 844})
    try:
        page = ctx.new_page()
        sign_in(page, "staff@example.org|user")
        page.goto(BASE + "/requests/new")
        page.select_option("#category", "maintenance")
        page.fill("#subject", "Ramp trolley")
        page.fill("#description", "The front wheel rattles.")
        page.get_by_role("button", name="Send the request").click()
        reply = page.locator("#comment")
        attempt = page.locator("form.reply-form input[name=attempt]")
        reply.fill("The wheel is loose.")
        original = attempt.input_value()
        back = page.locator(".breadcrumbs a").first
        prompts = []

        def stay(dialog):
            prompts.append(dialog.type)
            dialog.dismiss()

        page.on("dialog", stay)
        with page.expect_event("dialog", timeout=5000):
            back.click(no_wait_after=True)
        expect(reply).to_have_value("The wheel is loose.")
        expect(attempt).to_have_value(original)
        assert original and prompts == ["beforeunload"], "leaving a draft should ask once"

        # A long reply can start above the visible area. Leave the draft
        # alone until the member explicitly chooses to read the new comment.
        read = page.locator("#reply-check a")
        expect(read).to_be_hidden()
        with browser.new_context() as committee:
            other = committee.new_page()
            sign_in(other, "committee@example.org|user,admin")
            other.goto(page.url.split("?")[0])
            other.locator("#comment").fill("Use the other trolley until Friday. " * 38)
            other.locator("form.reply-form button[type=submit]").click()
            expect(other.locator("#thread-entries .message-body").last).to_contain_text("until Friday")
        page.locator('a[aria-controls="thread-entries"]').click()
        expect(read).to_be_visible()
        expect(reply).to_have_value("The wheel is loose.")
        read.press("Enter")
        entry = page.locator("#thread-entries li[id^=comment-]").last
        expect(entry).to_be_focused()
        expect(entry.locator("h3")).to_be_in_viewport()
        expect(read).to_be_hidden()
        expect(attempt).to_have_value(original)

        # The server has saved the comment, but the tab misses the result.
        def lose_result(route):
            result = route.fetch(max_redirects=0)
            assert result.status == 200
            route.abort("aborted")

        send = page.locator("form.reply-form button[type=submit]")
        page.route("**/requests/*/comments*", lose_result, times=1)
        send.click()
        expect(page.locator("#reply-feedback")).to_contain_text("confirm")
        page.remove_listener("dialog", stay)
        page.once("dialog", lambda dialog: dialog.accept())
        page.reload()
        expect(attempt).to_have_value(original)
        expect(page.locator("#thread-entries .message-body", has_text="The wheel is loose.")).to_have_count(1)
        page.on("dialog", stay)
        reply.fill("The wheel is loose.")
        send.click()
        expect(reply).to_have_value("")
        expect(attempt).not_to_have_value(original)
        expect(page.locator("#thread-entries .message-body", has_text="The wheel is loose.")).to_have_count(1)
        thread = page.url
        back.click()
        expect(page.locator(".request-queue")).to_be_visible()
        assert prompts == ["beforeunload"], "a saved reply should not prompt"

        # The development site keeps its data. Simulate only the response
        # to an obsolete form and exercise htmx's real redirect behaviour.
        page.goto(thread)
        reply.fill("A reply from an earlier visit.")
        page.route("**/requests/*/comments*", lambda route: route.fulfill(
            status=409, headers={"HX-Redirect": "/requests?visit=ended"}, body="",
        ), times=1)
        send.click()
        expect(page).to_have_url(BASE + "/requests?visit=ended")
        assert prompts == ["beforeunload"], "a refused old reply must leave the obsolete form"

        # The local mail drawer keeps an unsent reply even when collapsed.
        page.locator("[data-open-mail]").click()
        page.locator("#mail-view .queue-row-link").filter(has_text="Ramp trolley").first.click()
        draft = page.locator("#mail-view #reply")
        draft.fill("I have a question about the spare.")
        page.locator("#hide-mail").click()
        with page.expect_event("dialog", timeout=5000):
            page.evaluate("history.back()")
        page.locator("[data-open-mail]").click()
        expect(draft).to_have_value("I have a question about the spare.")
        draft.fill("")
        page.go_back(wait_until="commit", timeout=5000)
        assert prompts == ["beforeunload", "beforeunload"], "clearing the drawer should remove its warning"
    finally:
        ctx.close()


def check_wide_table(browser):
    """A table wider than a phone scrolls inside its .table-wrap, and never
    makes the page scroll sideways, even with a visually hidden label in a
    header cell. Such a label is positioned absolutely, and without a
    positioned wrapper it escapes the wrapper's scrolling and widens the
    page (clean-room round 4)."""
    ctx = browser.new_context(viewport={"width": 390, "height": 900})
    page = ctx.new_page()
    page.goto(BASE + "/elements")
    page.wait_for_load_state("networkidle")
    widened = page.evaluate(
        """() => {
            const table = document.querySelector('.table-wrap table');
            if (!table) return false;
            table.style.minWidth = '60rem';
            const label = document.createElement('span');
            label.className = 'visually-hidden';
            label.textContent = 'Actions';
            const th = document.createElement('th');
            th.scope = 'col';
            th.appendChild(label);
            table.querySelector('thead tr').appendChild(th);
            return true;
        }"""
    )
    problems = []
    if not widened:
        problems.append("/elements has no table inside .table-wrap to check")
    elif page.evaluate("document.documentElement.scrollWidth > window.innerWidth"):
        problems.append("/elements at 390px: a wide table with a visually hidden header label makes the page scroll sideways")
    ctx.close()
    return problems


def check_notes_form(browser):
    """The starter's htmx form and Alpine counter, at phone width."""
    problems = []
    ctx = browser.new_context(viewport={"width": 390, "height": 900})
    page = ctx.new_page()
    errors = []
    page.on("console", lambda m: errors.append(m.text) if m.type == "error" else None)
    sign_in(page, "staff@example.org|user")
    page.wait_for_load_state("networkidle")
    page.goto(BASE + "/notes")
    page.fill("#note-body", "Hello")
    counter = page.inner_text(".hint")
    if counter != "1995 characters left":
        problems.append(f"Alpine counter reads {counter!r}")
    page.click("form button[type=submit]")
    page.wait_for_selector("#note-list li:has-text('Hello')")
    # The form clears on htmx's after-request event, which follows the
    # swap; wait for it, or the next fill races the clearing.
    try:
        page.wait_for_function("document.querySelector('#note-body').value === ''", timeout=5000)
    except Exception:
        problems.append("the form was not cleared after saving")
    if page.url != BASE + "/notes":
        problems.append(f"htmx did not handle the form; the page moved to {page.url}")
    # A refused note keeps its text and shows why. Spaces pass the
    # browser's required check, and the server refuses them.
    before = len(errors)
    page.fill("#note-body", "   ")
    page.click("form button[type=submit]")
    page.wait_for_selector("#note-list .error")
    # The refusal is a 422 by design; the browser and htmx both log it.
    # Any other console error during this step still fails the check.
    errors[before:] = [e for e in errors[before:] if "422" not in e]
    if page.input_value("#note-body") != "   ":
        problems.append("a refused note cleared the text box")
    if "between 1 and 2,000 characters" not in page.inner_text("#note-list .error"):
        problems.append("a refused note did not say why")
    # An emoji counts as one character, as the server counts it.
    page.fill("#note-body", "\U0001F600")
    if page.inner_text(".hint") != "1999 characters left":
        problems.append(f"an emoji counted as {page.inner_text('.hint')!r}")
    page.click(".menu-button")
    if not page.is_visible(".menu a"):
        problems.append("the phone menu does not open")
    problems += [f"/notes form: console error: {e}" for e in errors]
    ctx.close()
    return problems


if __name__ == "__main__":
    try:
        main()
    except PlaywrightTimeout as e:
        first = str(e).splitlines()[0]
        sys.exit(f"FAIL the browser waited too long: {first}\n"
                 f"Check that the app is running at {BASE} (make run), and that every page in PAGES "
                 "and every element the checks wait for still exists.")
    except PlaywrightError as e:
        first = str(e).splitlines()[0]
        sys.exit(f"FAIL the browser could not finish: {first}\nCheck that the app is running at {BASE} (make run).")
