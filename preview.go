package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"strings"
	"syscall"
	"time"
)

// This file guesses a job's details from its web page. The person checks them before saving.

const pageLimit = 3_000_000

var (
	metaTag   = regexp.MustCompile(`(?is)<meta\s((?:"[^"]*"|'[^']*'|[^>"'])*)>`)
	scriptTag = regexp.MustCompile(`(?is)<script\s((?:"[^"]*"|'[^']*'|[^>"'])*)>(.*?)</script`)
	titleTag  = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title`)
	attribute = regexp.MustCompile(`(?s)([\w:-]+)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`)
	day       = regexp.MustCompile(`^\d{4}-\d\d-\d\d`)
)

// preview reads a job page and returns the fields it found.
func preview(link string) (row, error) {
	request, err := http.NewRequest("GET", link, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", "Mozilla/5.0 (job-tracker)")
	request.Header.Set("Accept", "text/html")
	response, err := publicWeb.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != 200 || !strings.Contains(response.Header.Get("Content-Type"), "html") {
		return nil, errors.New("not a web page")
	}
	page, err := io.ReadAll(io.LimitReader(response.Body, pageLimit))
	if err != nil {
		return nil, err
	}
	return readPage(toUTF8(page)), nil
}

// ---- Reaching only public addresses

// publicWeb checks each address just before connecting, so a redirect or a DNS trick can't get around it.
// It uses no proxy, which would hide the real address.
var publicWeb = &http.Client{
	Timeout: 10 * time.Second,
	Transport: &http.Transport{
		DialContext: (&net.Dialer{Control: func(_, address string, _ syscall.RawConn) error {
			to, err := netip.ParseAddrPort(address)
			if err != nil || !isPublic(to.Addr()) {
				return fmt.Errorf("%s is a private address", address)
			}
			return nil
		}}).DialContext,
		ForceAttemptHTTP2: true,
		DisableKeepAlives: true,
	},
}

var notPublic = prefixes("0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15",
	"198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4", "2001::/23", "2001:db8::/32", "2002::/16")

func prefixes(list ...string) (out []netip.Prefix) {
	for _, text := range list {
		out = append(out, netip.MustParsePrefix(text))
	}
	return out
}

func isPublic(ip netip.Addr) bool {
	ip = ip.Unmap().WithZone("")
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Is6() && !netip.MustParsePrefix("2000::/3").Contains(ip) {
		return false
	}
	for _, prefix := range notPublic {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

// ---- Reading the page

func readPage(page string) row {
	found := row{}
	for _, script := range scriptTag.FindAllStringSubmatch(page, -1) {
		if !strings.EqualFold(strings.TrimSpace(attributes(script[1])["type"]), "application/ld+json") {
			continue
		}
		var data any
		if json.Unmarshal([]byte(noControls(script[2])), &data) != nil {
			continue
		}
		if posting := findPosting(data); posting != nil {
			readPosting(posting, found)
			break
		}
	}

	meta := map[string]string{}
	for _, tag := range metaTag.FindAllStringSubmatch(page, -1) {
		about := attributes(tag[1])
		name := about["property"]
		if name == "" {
			name = about["name"]
		}
		if name = strings.ToLower(name); meta[name] == "" {
			meta[name] = about["content"]
		}
	}
	if found["role"] == "" {
		found["role"] = clean(meta["og:title"])
	}
	if title := titleTag.FindStringSubmatch(page); found["role"] == "" && title != nil {
		found["role"] = clean(html.UnescapeString(title[1]))
	}
	if found["company"] == "" {
		found["company"] = clean(meta["og:site_name"])
	}
	for field, value := range found {
		if value == "" {
			delete(found, field)
		}
	}
	return found
}

// readPosting reads the JobPosting data that many job sites include for search engines.
func readPosting(posting map[string]any, found row) {
	found["role"] = clean(posting["title"])

	company := first(posting["hiringOrganization"])
	found["company"] = clean(company)
	if about, ok := company.(map[string]any); ok {
		found["company"] = clean(about["name"])
		site := clean(first(about["sameAs"]))
		if site == "" {
			site = clean(about["url"])
		}
		if isLink(site) {
			found["company_url"] = site
		}
	}

	if place, ok := first(posting["jobLocation"]).(map[string]any); ok {
		found["location"] = clean(place["address"])
		if address, ok := place["address"].(map[string]any); ok {
			city, region := clean(address["addressLocality"]), clean(address["addressRegion"])
			if city != "" && region != "" {
				city += ", "
			}
			found["location"] = city + region
		}
	}
	found["deadline"] = day.FindString(clean(posting["validThrough"]))
}

func findPosting(node any) map[string]any {
	switch node := node.(type) {
	case []any:
		for _, item := range node {
			if posting := findPosting(item); posting != nil {
				return posting
			}
		}
	case map[string]any:
		kinds, ok := node["@type"].([]any)
		if !ok {
			kinds = []any{node["@type"]}
		}
		for _, kind := range kinds {
			if kind == "JobPosting" {
				return node
			}
		}
		return findPosting(node["@graph"])
	}
	return nil
}

func attributes(tag string) map[string]string {
	out := map[string]string{}
	for _, a := range attribute.FindAllStringSubmatch(tag, -1) {
		out[strings.ToLower(a[1])] = html.UnescapeString(a[2] + a[3] + a[4])
	}
	return out
}

// first returns the first item of a list, or the value itself.
func first(value any) any {
	if list, ok := value.([]any); ok {
		if len(list) == 0 {
			return nil
		}
		return list[0]
	}
	return value
}

// clean makes one line of plain text. A leading = + - or @ would make a spreadsheet run it as a formula.
func clean(value any) string {
	text, _ := value.(string)
	text = strings.Join(strings.Fields(html.UnescapeString(text)), " ")
	text = strings.TrimLeft(text, " =+-@")
	if letters := []rune(text); len(letters) > 300 {
		text = string(letters[:300])
	}
	return strings.TrimSpace(text)
}

// noControls allows line breaks inside JSON text, which some sites leave in.
func noControls(text string) string {
	return strings.Map(func(r rune) rune {
		if r < ' ' {
			return ' '
		}
		return r
	}, text)
}
