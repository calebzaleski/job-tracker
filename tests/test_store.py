import sys
import tempfile
import threading
import unittest
from datetime import date, timedelta
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).parent.parent))
from preview import is_public, preview, read_page
from store import Store, StoreError


class StoreTest(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.store = Store(self.temp.name)

    def write(self, text):
        self.store.path.write_text(text, encoding="utf-8")

    def test_add_update_delete(self):
        job = self.store.add({"company": "Acme, Inc.", "notes": 'line one\nline "two"'})
        self.assertEqual(self.store.list()[0]["notes"], 'line one\nline "two"')
        self.assertEqual(self.store.update(job["id"], {"status": "Applied"})["company"], "Acme, Inc.")
        self.assertIsNone(self.store.update("nope", {}))
        self.assertTrue(self.store.delete(job["id"]))
        self.assertEqual(self.store.list(), [])

    def test_hand_edits_survive(self):
        self.write("\ufeffcompany,deadline,status,my column\nAcme,1/5/27,applied,keep me\nGlobex,soon,,x\n")
        jobs = {j["company"]: j for j in self.store.list()}
        self.assertEqual(jobs["Acme"]["deadline"], "2027-01-05")
        self.assertEqual(jobs["Acme"]["status"], "Applied")
        self.assertEqual(jobs["Globex"]["deadline"], "soon")
        self.store.update(jobs["Globex"]["id"], {"role": "Intern"})
        again = {j["company"]: j for j in self.store.list()}
        self.assertEqual(again["Acme"]["my column"], "keep me")
        self.assertEqual(again["Acme"]["id"], jobs["Acme"]["id"])
        self.assertEqual(again["Globex"]["deadline"], "soon")

    def test_copied_row_gets_its_own_id(self):
        self.write("id,company\na1,Acme\na1,Globex\n")
        self.assertEqual(len({j["id"] for j in self.store.list()}), 2)

    def test_broken_file_is_not_overwritten(self):
        for text in ("id,company\na1,Acme,extra\n", "Acme,Intern\n"):
            self.write(text)
            with self.assertRaises(StoreError):
                self.store.add({"company": "New"})
            self.assertEqual(self.store.path.read_text(), text)

    def test_order_and_overdue(self):
        day = lambda n: (date.today() + timedelta(days=n)).isoformat()
        for company, status, due in (("Closed", "Rejected", day(1)), ("None", "Saved", ""),
                                     ("Later", "Saved", day(9)), ("Late", "Saved", day(-1)),
                                     ("Sent", "Applied", day(-1))):
            self.store.add({"company": company, "status": status, "deadline": due})
        jobs = self.store.list()
        self.assertEqual([j["company"] for j in jobs], ["Late", "Later", "None", "Sent", "Closed"])
        self.assertEqual([j["company"] for j in jobs if j["overdue"]], ["Late"])


class PreviewTest(unittest.TestCase):
    def test_job_posting(self):
        self.assertEqual(read_page("""<title>x</title><script type="application/ld+json">
            {"@graph": [{"@type": "JobPosting", "title": "SWE Intern &amp; Co", "validThrough": "2027-01-31T00:00",
            "hiringOrganization": {"name": "Acme", "sameAs": "https://acme.test"},
            "jobLocation": [{"address": {"addressLocality": "Columbus", "addressRegion": "OH"}}]}]}</script>"""),
            {"role": "SWE Intern & Co", "company": "Acme", "company_url": "https://acme.test",
             "location": "Columbus, OH", "deadline": "2027-01-31"})

    def test_plain_page(self):
        self.assertEqual(read_page("<title>Data Intern</title>"), {"role": "Data Intern"})

    def test_formulas_are_defused(self):
        self.assertEqual(read_page("<title> =HYPERLINK(1)</title>"), {"role": "HYPERLINK(1)"})
        self.assertEqual(read_page("<title>&#61;@+-SUM(1)</title>"), {"role": "SUM(1)"})


class PrivateAddressTest(unittest.TestCase):
    def setUp(self):
        hits = self.hits = []

        class Handler(BaseHTTPRequestHandler):
            def do_GET(self):
                hits.append(self.path)
                self.send_response(302 if self.path == "/go" else 200)
                self.send_header("Location", "/secret")
                self.send_header("Content-Type", "text/html")
                self.end_headers()
                self.wfile.write(b"<title>Page</title>")

            def log_message(self, *args):
                pass

        server = HTTPServer(("127.0.0.1", 0), Handler)
        self.url = f"http://127.0.0.1:{server.server_port}"
        threading.Thread(target=server.serve_forever, args=(0.05,), daemon=True).start()
        self.addCleanup(server.server_close)
        self.addCleanup(server.shutdown)

    def test_addresses(self):
        for address in ("127.0.0.1", "10.0.0.1", "192.168.1.1", "169.254.169.254", "::1", "fe80::1%en0",
                        "::ffff:192.168.1.1"):
            self.assertFalse(is_public(address), address)
        self.assertTrue(is_public("140.82.112.3"))

    def test_private_link_is_never_requested(self):
        with self.assertRaises(ValueError):
            preview(self.url + "/secret")
        self.assertEqual(self.hits, [])

    def test_redirect_is_checked_too(self):
        with patch("preview.is_public", side_effect=[True, False]), self.assertRaises(ValueError):
            preview(self.url + "/go")
        self.assertEqual(self.hits, ["/go"])


if __name__ == "__main__":
    unittest.main()
