package main

// This file opens a pasted job link and guesses the job's details from the page.
// You check the details in the form before anything is saved.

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

const (
	maxPageSize   = 3_000_000 // bytes
	maxTextLength = 300       // letters
)

// readJobPage opens a link and returns the job details it found.
func readJobPage(link string) (Job, error) {
	page, err := downloadPage(link)
	if err != nil {
		return nil, err
	}
	return findJobDetails(page), nil
}

// ---------- Finding the details ----------

// findJobDetails looks in the page's hidden job data first, then uses the page's title for what is missing.
func findJobDetails(page string) Job {
	job := Job{}
	posting := findPosting(page)
	if posting != nil {
		job = readPosting(posting)
	}

	if job["role"] == "" {
		job["role"] = findMeta(page, "og:title")
	}
	if job["role"] == "" {
		job["role"] = findTitle(page)
	}
	if job["company"] == "" {
		job["company"] = findMeta(page, "og:site_name")
	}

	if internPattern.MatchString(job["role"]) {
		job["type"] = "Internship"
	}

	// Leave out anything that wasn't found.
	for column, value := range job {
		if value == "" {
			delete(job, column)
		}
	}
	return job
}

// readPosting takes the details out of a page's job data. Many job sites include this data for search engines:
//
//	{"@type": "JobPosting", "title": "Intern", "hiringOrganization": {"name": "Acme"}, ...}
func readPosting(posting map[string]any) Job {
	job := Job{}
	job["role"] = cleanText(posting["title"])

	// The company is either just a name, or an object with a name and a website.
	company := firstItem(posting["hiringOrganization"])
	details, isObject := company.(map[string]any)
	if isObject {
		job["company"] = cleanText(details["name"])
		website := cleanText(firstItem(details["sameAs"]))
		if website == "" {
			website = cleanText(details["url"])
		}
		if isLink(website) {
			job["company_url"] = website
		}
	} else {
		job["company"] = cleanText(company)
	}

	place, isObject := firstItem(posting["jobLocation"]).(map[string]any)
	if isObject {
		job["location"] = readAddress(place["address"])
	}

	// This is a date and maybe a time, such as 2027-01-31T23:59. Keep only the date.
	date, _, _ := strings.Cut(cleanText(posting["validThrough"]), "T")
	date, _, _ = strings.Cut(date, " ")
	_, err := time.Parse(time.DateOnly, date)
	if err == nil {
		job["deadline"] = date
	}
	return job
}

// readAddress returns "Boston, MA". The address is either just text, or an object with a city and a region.
func readAddress(address any) string {
	details, isObject := address.(map[string]any)
	if !isObject {
		return cleanText(address)
	}
	city := cleanText(details["addressLocality"])
	region := cleanText(details["addressRegion"])
	if city != "" && region != "" {
		return city + ", " + region
	}
	return city + region // at least one of them is empty
}

// ---------- Searching the page ----------

// Patterns for the parts of a page that can hold job details.
var (
	insideTag = `((?:"[^"]*"|'[^']*'|[^>"'])*)` // everything up to the closing >, skipping any > inside quotes

	scriptPattern    = regexp.MustCompile(`(?is)<script\s` + insideTag + `>(.*?)</script`)
	metaPattern      = regexp.MustCompile(`(?is)<meta\s` + insideTag + `>`)
	titlePattern     = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title`)
	internPattern    = regexp.MustCompile(`(?i)\bintern(s|ship|ships)?\b`)                           // not "internal" or "international"
	attributePattern = regexp.MustCompile(`(?s)([\w:-]+)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`) // name="value"
)

// findPosting returns the first job data in the page, or nil if there isn't any.
func findPosting(page string) map[string]any {
	for _, script := range scriptPattern.FindAllStringSubmatch(page, -1) {
		tag, contents := script[1], script[2]
		kind := strings.ToLower(strings.TrimSpace(readAttributes(tag)["type"]))
		if kind != "application/ld+json" {
			continue
		}

		var data any
		err := json.Unmarshal([]byte(removeControls(contents)), &data)
		if err != nil {
			continue // this one is broken, so try the next
		}
		posting := searchForPosting(data)
		if posting != nil {
			return posting
		}
	}
	return nil
}

// searchForPosting looks for the JobPosting inside the data, which may be a list or have a list called "@graph".
func searchForPosting(data any) map[string]any {
	list, isList := data.([]any)
	if isList {
		for _, item := range list {
			posting := searchForPosting(item)
			if posting != nil {
				return posting
			}
		}
		return nil
	}

	object, isObject := data.(map[string]any)
	if !isObject {
		return nil
	}
	if isJobPosting(object["@type"]) {
		return object
	}
	return searchForPosting(object["@graph"])
}

// isJobPosting checks a type, which is either one name or a list of names.
func isJobPosting(kind any) bool {
	names, isList := kind.([]any)
	if !isList {
		return kind == "JobPosting"
	}
	for _, name := range names {
		if name == "JobPosting" {
			return true
		}
	}
	return false
}

// findMeta returns the content of a tag like <meta property="og:title" content="Intern">.
func findMeta(page, name string) string {
	for _, tag := range metaPattern.FindAllStringSubmatch(page, -1) {
		attributes := readAttributes(tag[1])
		tagName := attributes["property"]
		if tagName == "" {
			tagName = attributes["name"]
		}
		if strings.EqualFold(tagName, name) && attributes["content"] != "" {
			return cleanText(attributes["content"])
		}
	}
	return ""
}

func findTitle(page string) string {
	title := titlePattern.FindStringSubmatch(page)
	if title == nil {
		return ""
	}
	return cleanText(html.UnescapeString(title[1]))
}

// readAttributes turns `name="a" content="b"` into a map.
func readAttributes(tag string) map[string]string {
	attributes := map[string]string{}
	for _, match := range attributePattern.FindAllStringSubmatch(tag, -1) {
		name := strings.ToLower(match[1])
		value := match[2] + match[3] + match[4] // "double", 'single' or no quotes. Only one is filled in
		attributes[name] = html.UnescapeString(value)
	}
	return attributes
}

// ---------- Cleaning up text ----------

// firstItem returns the first item if the value is a list, or else the value itself.
func firstItem(value any) any {
	list, isList := value.([]any)
	if !isList {
		return value
	}
	if len(list) == 0 {
		return nil
	}
	return list[0]
}

// cleanText returns a value as one line of plain text. If the value isn't text, it returns "".
func cleanText(value any) string {
	text, _ := value.(string)
	text = html.UnescapeString(text)               // &amp; becomes &
	text = strings.Join(strings.Fields(text), " ") // line breaks and extra spaces become one space
	text = strings.TrimLeft(text, " =+-@")         // a spreadsheet would run text starting with = as a formula
	letters := []rune(text)
	if len(letters) > maxTextLength {
		text = string(letters[:maxTextLength])
	}
	return strings.TrimSpace(text)
}

// removeControls replaces line breaks and tabs with spaces. Some sites leave them where JSON doesn't allow them.
func removeControls(text string) string {
	letters := []rune(text)
	for i, letter := range letters {
		if letter < ' ' {
			letters[i] = ' '
		}
	}
	return string(letters)
}

// ---------- Downloading ----------

func downloadPage(link string) (string, error) {
	request, err := http.NewRequest("GET", link, nil)
	if err != nil {
		return "", err
	}
	request.Header.Set("User-Agent", "Mozilla/5.0 (job-tracker)")
	request.Header.Set("Accept", "text/html")

	response, err := browser.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()

	isPage := strings.Contains(response.Header.Get("Content-Type"), "html")
	if response.StatusCode != 200 || !isPage {
		return "", errors.New("not a web page")
	}
	contents, err := io.ReadAll(io.LimitReader(response.Body, maxPageSize))
	if err != nil {
		return "", err
	}
	return toUTF8(contents), nil
}

// browser downloads pages. It checks every address right before connecting to it, so a public link
// can't send the app on to something private.
var browser = &http.Client{
	Timeout: 10 * time.Second,
	Transport: &http.Transport{
		DialContext:       (&net.Dialer{Control: refusePrivateAddress}).DialContext,
		ForceAttemptHTTP2: true,
		DisableKeepAlives: true,
	},
}

// refusePrivateAddress stops links that lead to this computer or your home network.
func refusePrivateAddress(_, address string, _ syscall.RawConn) error {
	target, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	if !isPublic(target.Addr()) {
		return fmt.Errorf("%s is a private address", address)
	}
	return nil
}

// reservedRanges are more addresses that aren't normal public websites.
var reservedRanges = []string{
	"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24",
	"203.0.113.0/24", "240.0.0.0/4", "2001::/23", "2001:db8::/32", "2002::/16",
}

// publicIPv6 is the range that every public IPv6 address is in.
var publicIPv6 = netip.MustParsePrefix("2000::/3")

func isPublic(address netip.Addr) bool {
	address = address.Unmap().WithZone("") // the plain form of the address
	if !address.IsGlobalUnicast() || address.IsPrivate() {
		return false
	}
	if address.Is6() && !publicIPv6.Contains(address) {
		return false
	}
	for _, reserved := range reservedRanges {
		if netip.MustParsePrefix(reserved).Contains(address) {
			return false
		}
	}
	return true
}
