package main

import (
	"maps"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestFindJobDetails(t *testing.T) {
	for name, c := range map[string]struct {
		page string
		want Job
	}{
		"job posting": {`<title>x</title><script type="application/ld+json">{"@type":"Organization"}</script>
			<script id=a type='application/ld+json'>{"@graph":[{"@type":["JobPosting"],"title":"=Intern &amp; more",
			"description":"two
lines","hiringOrganization":{"name":"Acme","sameAs":["https://acme.com"]},"validThrough":"2027-01-31T00:00",
			"jobLocation":[{"address":{"addressLocality":"Boston","addressRegion":"MA"}}]}]}</script>`,
			Job{"role": "Intern & more", "type": "Internship", "company": "Acme", "company_url": "https://acme.com", "deadline": "2027-01-31", "location": "Boston, MA"}},
		"simple posting": {`<script type="application/ld+json">[{"@type":"JobPosting","title":"Dev","hiringOrganization":"Acme",
			"jobLocation":{"address":"Remote"},"validThrough":"soon"}]</script>`,
			Job{"role": "Dev", "company": "Acme", "location": "Remote"}},
		"meta tags": {`<TITLE>no</TITLE><meta content="Intern > Junior &quot;A&quot;" property="og:title"/><meta property='og:site_name' content='Acme'>`,
			Job{"role": `Intern > Junior "A"`, "type": "Internship", "company": "Acme"}},
		"title only": {"<title>\n Jobs &amp; more </title><script type=\"application/ld+json\">{broken</script>", Job{"role": "Jobs & more"}},
		"internship": {"<title>Summer 2027 INTERNSHIPS</title>", Job{"role": "Summer 2027 INTERNSHIPS", "type": "Internship"}},
		"not intern": {"<title>Internal Tools, International</title>", Job{"role": "Internal Tools, International"}},
		"nothing":    {"", Job{}},
	} {
		if got := findJobDetails(c.page); !maps.Equal(got, c.want) {
			t.Errorf("%s: got %v", name, got)
		}
	}
}

func TestPrivateAddressesAreRefused(t *testing.T) {
	for _, ip := range []string{"127.0.0.1", "10.0.0.1", "192.168.1.1", "172.16.0.1", "169.254.169.254", "100.64.0.1", "0.0.0.0",
		"224.0.0.1", "255.255.255.255", "::1", "::", "fe80::1%en0", "fd00::1", "::ffff:127.0.0.1", "64:ff9b::7f00:1", "2002:7f00:1::"} {
		if isPublic(netip.MustParseAddr(ip)) {
			t.Errorf("%s was allowed", ip)
		}
	}
	for _, ip := range []string{"8.8.8.8", "140.82.112.3", "2606:4700::1111", "::ffff:8.8.8.8"} {
		if !isPublic(netip.MustParseAddr(ip)) {
			t.Errorf("%s was refused", ip)
		}
	}
	server := httptest.NewServer(newServer())
	defer server.Close()
	if _, err := readJobPage(server.URL); err == nil {
		t.Error("a link to this computer was opened")
	}
}
