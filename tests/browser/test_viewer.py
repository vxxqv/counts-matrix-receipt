from functools import partial
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
import json
from pathlib import Path
import threading
import unittest

from playwright.sync_api import expect, sync_playwright


SITE = Path(__file__).resolve().parents[2] / "site"


class QuietHandler(SimpleHTTPRequestHandler):
    def log_message(self, *args):
        pass


class ViewerTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        server = ThreadingHTTPServer(("127.0.0.1", 0), partial(QuietHandler, directory=str(SITE)))
        cls.addClassCleanup(server.server_close)
        threading.Thread(target=server.serve_forever, daemon=True).start()
        cls.addClassCleanup(server.shutdown)
        cls.origin = f"http://127.0.0.1:{server.server_port}/"
        cls.browser = cls.enterClassContext(sync_playwright()).chromium.launch()
        cls.addClassCleanup(cls.browser.close)

    def open_viewer(self, width, colors):
        page = self.browser.new_page(viewport={"width": width, "height": 800}, forced_colors=colors)
        self.addCleanup(page.close)
        requests = []
        page.on("request", lambda request: requests.append(request.url))
        page.route("**/*", lambda route: (
            route.continue_() if route.request.url.startswith(self.origin) else route.abort()
        ))
        self.assertTrue(page.goto(self.origin).ok)
        expect(page.locator("#compare-state")).to_have_text("Equal by ID")
        requests.clear()
        return page, requests

    def open_local(self, page, data):
        with page.expect_file_chooser() as chooser:
            page.get_by_role("button", name="Open local receipt").press("Enter")
        chooser.value.set_files({"name": "local.json", "mimeType": "application/json", "buffer": json.dumps(data).encode()})

    def assert_sharing_view(self, page, width):
        expect(page.locator("#compare-state")).to_have_text("Different by ID")
        expect(page.locator("#changed-count")).to_have_text("4")
        expect(page.locator("#sharing-boundary")).to_be_visible()
        expect(page.locator("#exact-evidence")).to_be_hidden()
        expect(page.locator("#fingerprints")).to_be_hidden()
        expect(page.locator("#coordinates > *")).to_have_count(0)
        expect(page.locator("#hash-list > *")).to_have_count(0)
        expect(page.locator("#representation-table")).to_contain_text("Nonzero coordinates")
        expect(page.locator("#representation-table")).not_to_contain_text("Semantic fingerprint")
        self.assertEqual(page.evaluate("document.documentElement.scrollWidth"), width)

    def test_keyboard_switches_from_detailed_to_aggregate_and_back(self):
        page, requests = self.open_viewer(320, "active")
        detailed = page.get_by_role("button", name="Changed counts, same totals")
        detailed.press("Enter")
        expect(page.locator("#coordinates table")).to_be_visible()
        page.keyboard.press("Tab")
        summary = page.get_by_role("button", name="Counts-only summary")
        expect(summary).to_be_focused()
        summary.press("Enter")
        expect(summary).to_have_attribute("aria-pressed", "true")
        expect(summary).to_be_focused()
        expect(summary).to_have_css("text-decoration-line", "underline")
        self.assert_sharing_view(page, 320)
        page.keyboard.press("Shift+Tab")
        expect(detailed).to_be_focused()
        detailed.press("Enter")
        expect(page.locator("#coordinates table")).to_be_visible()
        expect(page.locator("#fingerprints")).to_be_visible()
        expect(page.locator("#sharing-boundary")).to_be_hidden()
        self.assertEqual(requests, [
            self.origin + "examples/drift.json",
            self.origin + "examples/drift-summary.json",
            self.origin + "examples/drift.json",
        ])

    def test_local_summary_stays_local_and_rejects_unexpected_fields(self):
        page, requests = self.open_viewer(1280, "none")
        summary = json.loads((SITE / "examples" / "drift-summary.json").read_bytes())
        self.open_local(page, summary)
        expect(page.locator("#report-source")).to_have_text("Local summary · local.json")
        self.assert_sharing_view(page, 1280)
        summary["baseline"]["file"] = "DO_NOT_RENDER.mtx"
        self.open_local(page, summary)
        expect(page.locator("#notice")).to_contain_text("unexpected field")
        expect(page.locator("body")).not_to_contain_text("DO_NOT_RENDER")
        self.assert_sharing_view(page, 1280)
        self.assertEqual(requests, [])
        self.assertEqual(page.url, self.origin)

    def test_release_archives_and_verification_work_without_javascript(self):
        page = self.browser.new_page(viewport={"width": 320, "height": 800}, forced_colors="active",
                                    java_script_enabled=False)
        self.addCleanup(page.close)
        self.assertTrue(page.goto(self.origin).ok)
        page.get_by_role("link", name="CLI guide").press("Enter")
        guide = page.get_by_role("region", name="Make a receipt")
        expect(guide).to_be_focused()
        expect(guide.get_by_role("heading", name="Make a receipt")).to_have_css("outline-style", "solid")

        release = "https://github.com/vxxqv/counts-matrix-receipt/releases/download/v0.4.0/"
        install = guide.get_by_role("region", name="Choose a release archive")
        assets = (
            ("Windows x64 ZIP", "windows-amd64.zip"), ("Windows ARM64 ZIP", "windows-arm64.zip"),
            ("macOS Apple silicon", "darwin-arm64.tar.gz"), ("macOS Intel", "darwin-amd64.tar.gz"),
            ("Linux x86-64", "linux-amd64.tar.gz"), ("Linux ARM64", "linux-arm64.tar.gz"),
        )
        for label, suffix in assets:
            link = install.get_by_role("link", name=label, exact=False)
            filename = "counts-matrix-receipt-v0.4.0-" + suffix
            expect(link).to_contain_text(filename)
            expect(link).to_have_attribute("href", release + filename)
        expect(install.get_by_role("link", name="the 0.4.0 checksum manifest")).to_have_attribute(
            "href", release + "SHA256SUMS.txt"
        )

        summary = install.get_by_text("Check the SHA-256 and run the tool", exact=True)
        summary.press("Enter")
        expect(install.get_by_text("Get-FileHash", exact=False)).to_be_visible()
        expect(install.get_by_text("shasum -a 256", exact=False)).to_be_visible()
        expect(install.get_by_text("sha256sum 'ARCHIVE'", exact=True)).to_be_visible()
        self.assertEqual(page.evaluate("document.documentElement.scrollWidth"), 320)
