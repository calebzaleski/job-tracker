"""Guesses a job's details from its web page. The person checks them before saving."""
import html
import json
import re
from html.parser import HTMLParser
from urllib.request import Request, urlopen

LIMIT = 3_000_000


class Page(HTMLParser):
    def __init__(self):
        super().__init__()
        self.meta, self.scripts, self.title = {}, [], ""
        self._in = None

    def handle_starttag(self, tag, attrs):
        attrs = dict(attrs)
        if tag == "meta":
            name = attrs.get("property") or attrs.get("name")
            if name and attrs.get("content"):
                self.meta.setdefault(name.lower(), attrs["content"])
        elif tag == "script" and (attrs.get("type") or "").lower() == "application/ld+json":
            self._in = "script"
            self.scripts.append("")
        elif tag == "title" and not self.title:
            self._in = "title"

    def handle_endtag(self, tag):
        if tag == self._in:
            self._in = None

    def handle_data(self, data):
        if self._in == "script":
            self.scripts[-1] += data
        elif self._in == "title":
            self.title += data


def clean(value):
    return re.sub(r"\s+", " ", html.unescape(value)).strip()[:300] if isinstance(value, str) else ""


def first(value):
    return (value[0] if value else {}) if isinstance(value, list) else value


def find_posting(node):
    if isinstance(node, list):
        return next(filter(None, map(find_posting, node)), None)
    if isinstance(node, dict):
        kind = node.get("@type")
        if kind == "JobPosting" or isinstance(kind, list) and "JobPosting" in kind:
            return node
        return find_posting(node.get("@graph"))
    return None


def read_page(text):
    page = Page()
    page.feed(text)
    found = {}
    for script in page.scripts:
        try:
            job = find_posting(json.loads(script, strict=False))
        except ValueError:
            continue
        if not job:
            continue
        found["role"] = clean(job.get("title"))
        org = first(job.get("hiringOrganization"))
        if isinstance(org, dict):
            found["company"] = clean(org.get("name"))
            site = clean(first(org.get("sameAs")) or org.get("url"))
            if site.startswith(("http://", "https://")):
                found["company_url"] = site
        else:
            found["company"] = clean(org)
        place = first(job.get("jobLocation"))
        address = place.get("address") if isinstance(place, dict) else None
        if isinstance(address, dict):
            parts = [clean(address.get(k)) for k in ("addressLocality", "addressRegion")]
            found["location"] = ", ".join(p for p in parts if p)
        elif isinstance(address, str):
            found["location"] = clean(address)
        until = clean(job.get("validThrough"))[:10]
        if re.fullmatch(r"\d{4}-\d\d-\d\d", until):
            found["deadline"] = until
        break
    if not found.get("role"):
        found["role"] = clean(page.meta.get("og:title") or page.title)
    if not found.get("company"):
        found["company"] = clean(page.meta.get("og:site_name"))
    return {k: v for k, v in found.items() if v}


def preview(url):
    request = Request(url, headers={"User-Agent": "Mozilla/5.0 (job-tracker)", "Accept": "text/html"})
    with urlopen(request, timeout=10) as response:
        if "html" not in response.headers.get_content_type():
            raise ValueError("not a web page")
        charset = response.headers.get_content_charset() or "utf-8"
        return read_page(response.read(LIMIT).decode(charset, errors="replace"))
