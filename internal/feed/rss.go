package feed

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

type rssDoc struct {
	Channel struct {
		Title string    `xml:"title"`
		Items []rssItem `xml:"item"`
	} `xml:"channel"`
}

type rssItem struct {
	GUID        string `xml:"guid"`
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	Description string `xml:"description"`
	PubDate     string `xml:"pubDate"`
	Creator     string `xml:"http://purl.org/dc/elements/1.1/ creator"`
	Source      string `xml:"source"`
	Sponsored   string `xml:"sponsored"` // CNBC marks paid placements
}

func parseRSS(body []byte) ([]Article, error) {
	var doc rssDoc
	dec := xml.NewDecoder(strings.NewReader(string(body)))
	dec.Strict = false
	dec.Entity = xml.HTMLEntity
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("rss: %w", err)
	}
	out := make([]Article, 0, len(doc.Channel.Items))
	for _, it := range doc.Channel.Items {
		title := clean(it.Title)
		if title == "" || strings.EqualFold(strings.TrimSpace(it.Sponsored), "true") {
			continue
		}
		a := Article{
			ID:      strings.TrimSpace(it.GUID),
			Title:   title,
			Link:    strings.TrimSpace(it.Link),
			Summary: clean(it.Description),
			Time:    parseRSSTime(it.PubDate),
		}
		if a.Summary == a.Title { // the Fed repeats the title as its summary
			a.Summary = ""
		}
		if a.ID == "" {
			a.ID = a.Link
		}
		a.Publisher = clean(it.Source)
		if a.Publisher == "" {
			a.Publisher = publisherFromLink(a.Link)
		}
		out = append(out, a)
	}
	return out, nil
}

var tags = regexp.MustCompile(`<[^>]*>`)

// clean strips markup and entities and folds whitespace.
func clean(s string) string {
	s = tags.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	return strings.Join(strings.Fields(s), " ")
}

func parseRSSTime(s string) time.Time {
	s = strings.TrimSpace(s)
	for _, layout := range []string{time.RFC1123Z, time.RFC1123, "Mon, 2 Jan 2006 15:04:05 -0700", "Mon, 2 Jan 2006 15:04:05 MST", time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

// knownPublishers names the sites stories most often come from, so a link
// reads as a masthead rather than a hostname.
var knownPublishers = map[string]string{
	"finance.yahoo.com":   "Yahoo Finance",
	"usatoday.com":        "USA Today",
	"marketwatch.com":     "MarketWatch",
	"barrons.com":         "Barron's",
	"wsj.com":             "WSJ",
	"cnbc.com":            "CNBC",
	"reuters.com":         "Reuters",
	"bloomberg.com":       "Bloomberg",
	"fool.com":            "Motley Fool",
	"investors.com":       "Investor's Business Daily",
	"benzinga.com":        "Benzinga",
	"seekingalpha.com":    "Seeking Alpha",
	"thestreet.com":       "TheStreet",
	"businessinsider.com": "Business Insider",
	"ft.com":              "Financial Times",
	"forbes.com":          "Forbes",
	"zacks.com":           "Zacks",
	"insidermonkey.com":   "Insider Monkey",
	"gurufocus.com":       "GuruFocus",
	"simplywall.st":       "Simply Wall St.",
	"fortune.com":         "Fortune",
	"apnews.com":          "AP",
	"theverge.com":        "The Verge",
	"techcrunch.com":      "TechCrunch",
}

// Masthead writes a publisher's name the way the publication does, so a
// list of sources reads evenly: "USA TODAY" as USA Today, "GuruFocus.com"
// as GuruFocus, "247wallst.com" as 24/7 Wall St.
func Masthead(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	lower := strings.ToLower(p)
	if !strings.Contains(p, " ") && strings.Contains(p, ".") {
		host := strings.TrimPrefix(lower, "www.")
		if m, ok := knownPublishers[host]; ok {
			return m
		}
		if m, ok := mastheads[host]; ok {
			return m
		}
		for _, tld := range []string{".com", ".net", ".org", ".io", ".co"} {
			if strings.HasSuffix(lower, tld) {
				p = p[:len(p)-len(tld)]
				break
			}
		}
		if m, ok := mastheads[strings.ToLower(p)]; ok {
			return m
		}
		if p == strings.ToLower(p) {
			return strings.ToUpper(p[:1]) + p[1:] // a bare domain: at least a capital
		}
	}
	if m, ok := mastheads[strings.ToLower(p)]; ok {
		return m
	}
	// Shouting names are set in title case, keeping short acronyms.
	if p == strings.ToUpper(p) && strings.ToLower(p) != p {
		words := strings.Fields(p)
		for i, w := range words {
			if len(w) > 3 {
				words[i] = w[:1] + strings.ToLower(w[1:])
			}
		}
		p = strings.Join(words, " ")
	}
	return p
}

// mastheads are names that neither a domain nor title case gets right.
var mastheads = map[string]string{
	"247wallst":          "24/7 Wall St.",
	"247wallst.com":      "24/7 Wall St.",
	"usa today":          "USA Today",
	"gurufocus":          "GuruFocus",
	"tipranks":           "TipRanks",
	"thestreet":          "TheStreet",
	"benzinga":           "Benzinga",
	"investorplace":      "InvestorPlace",
	"marketbeat":         "MarketBeat",
	"zacks":              "Zacks",
	"globenewswire":      "GlobeNewswire",
	"prnewswire":         "PR Newswire",
	"businesswire":       "Business Wire",
	"cnbc":               "CNBC",
	"tikr":               "TIKR",
	"beincrypto":         "BeInCrypto",
	"unchainedcrypto":    "Unchained",
	"coindesk":           "CoinDesk",
	"videos.coindesk":    "CoinDesk",
	"proactiveinvestors": "Proactive Investors",
	"barrons":            "Barron's",
	"insidermonkey":      "Insider Monkey",
}

func publisherFromLink(link string) string {
	u, err := url.Parse(link)
	if err != nil || u.Host == "" {
		return ""
	}
	host := strings.TrimPrefix(strings.ToLower(u.Host), "www.")
	if p, ok := knownPublishers[host]; ok {
		return p
	}
	// Try the registrable part: uk.finance.yahoo.com -> finance.yahoo.com.
	parts := strings.Split(host, ".")
	for i := 1; i < len(parts)-1; i++ {
		if p, ok := knownPublishers[strings.Join(parts[i:], ".")]; ok {
			return p
		}
	}
	return host
}

// A newsDesk is one public feed of general market news.
type newsDesk struct {
	publisher string
	url       func(c *Client) string
}

// newsDesks are the feeds MarketNews reads: the business desks' top
// stories, their markets and economy sections, breaking bulletins, and the
// Fed's own monetary-policy releases, which move everything else.
var newsDesks = []newsDesk{
	{"CNBC", cnbcSection("100003114")}, // top news
	{"CNBC", cnbcSection("20910258")},  // economy
	{"MarketWatch", dowJonesFeed("mw_topstories")},
	{"MarketWatch", dowJonesFeed("mw_bulletins")},
	{"WSJ", dowJonesFeed("RSSMarketsMain")},
	{"WSJ", dowJonesFeed("socialeconomyfeed")},
	{"Federal Reserve", func(c *Client) string { return c.Fed + "/feeds/press_monetary.xml" }},
}

func cnbcSection(id string) func(*Client) string {
	return func(c *Client) string {
		return c.CNBC + "/rs/search/combinedcms/view.xml?partnerId=wrss01&id=" + id
	}
}

func dowJonesFeed(name string) func(*Client) string {
	return func(c *Client) string { return c.DowJones + "/public/rss/" + name }
}

// newsHorizon is how far back market news reaches from its newest story:
// far enough to carry a Friday into a Monday morning, near enough that
// the slower feeds do not bury the day under last month.
const newsHorizon = 4 * 24 * time.Hour

// MarketNews is the market's own news, not any one company's: every news
// desk's feed and Yahoo's S&P 500 headlines, fetched together, newest
// first, each story once. A desk that fails is left out; only when every
// one fails is there an error.
func (c *Client) MarketNews(ctx context.Context) ([]Article, error) {
	type result struct {
		arts []Article
		err  error
	}
	results := make([]result, len(newsDesks)+1)
	var wg sync.WaitGroup
	for i, desk := range newsDesks {
		wg.Go(func() {
			body, err := c.get(ctx, desk.url(c))
			if err != nil {
				results[i].err = err
				return
			}
			arts, err := parseRSS(body)
			for j := range arts {
				arts[j].Publisher = desk.publisher
			}
			results[i] = result{arts, err}
		})
	}
	wg.Go(func() {
		arts, err := c.Headlines(ctx, []string{"^GSPC"})
		for j := range arts {
			// Every one is about the index; keep only the companies named.
			arts[j].Symbols = slices.DeleteFunc(arts[j].Symbols, func(s string) bool { return s == "^GSPC" })
		}
		results[len(newsDesks)] = result{arts, err}
	})
	wg.Wait()

	var all []Article
	var firstErr error
	for _, r := range results {
		all = append(all, r.arts...)
		if r.err != nil && firstErr == nil {
			firstErr = r.err
		}
	}
	if len(all) == 0 {
		if firstErr == nil {
			firstErr = errors.New("no news came back")
		}
		return nil, firstErr
	}
	all = dedupe(all)
	sortArticles(all)
	if newest := all[0].Time; !newest.IsZero() {
		all = slices.DeleteFunc(all, func(a Article) bool { return newest.Sub(a.Time) > newsHorizon })
	}
	return all, nil
}

// dedupe drops stories seen already, by id and by title.
func dedupe(arts []Article) []Article {
	seen := map[string]bool{}
	out := arts[:0]
	for _, a := range arts {
		key := strings.ToLower(a.Title)
		if seen[a.ID] || seen[key] {
			continue
		}
		seen[a.ID], seen[key] = true, true
		out = append(out, a)
	}
	return out
}
