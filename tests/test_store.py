import sys
import tempfile
import unittest
from datetime import date, timedelta
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parent.parent))
from preview import read_page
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


if __name__ == "__main__":
    unittest.main()
