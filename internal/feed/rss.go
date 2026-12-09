package feed

import (
	"context"
	"encoding/xml"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strings"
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
		if title == "" {
			continue
		}
		a := Article{
			ID:      strings.TrimSpace(it.GUID),
			Title:   title,
			Link:    strings.TrimSpace(it.Link),
			Summary: clean(it.Description),
			Time:    parseRSSTime(it.PubDate),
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

// TopStories fetches MarketWatch's top stories and the S&P 500's headlines,
// newest first, without repeats.
func (c *Client) TopStories(ctx context.Context) ([]Article, error) {
	var all []Article
	var firstErr error
	if body, err := c.get(ctx, c.MarketWatch+"/public/rss/mw_topstories"); err == nil {
		if arts, err := parseRSS(body); err == nil {
			for i := range arts {
				arts[i].Publisher = "MarketWatch"
			}
			all = append(all, arts...)
		} else {
			firstErr = err
		}
	} else {
		firstErr = err
	}
	if arts, err := c.Headlines(ctx, []string{"^GSPC"}); err == nil {
		for i := range arts {
			arts[i].Symbols = nil
		}
		all = append(all, arts...)
	} else if firstErr == nil {
		firstErr = err
	}
	if len(all) == 0 {
		return nil, firstErr
	}
	all = dedupe(all)
	sortArticles(all)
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
