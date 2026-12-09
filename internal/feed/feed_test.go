package feed

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestParseSpark(t *testing.T) {
	qs, err := parseSpark(fixture(t, "spark.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(qs) != 3 {
		t.Fatalf("got %d quotes, want 3", len(qs))
	}
	var nvda Quote
	for _, q := range qs {
		if q.Symbol == "NVDA" {
			nvda = q
		}
	}
	if nvda.Price <= 0 || nvda.PrevClose <= 0 {
		t.Fatalf("NVDA price %v prev %v", nvda.Price, nvda.PrevClose)
	}
	if len(nvda.Spark) == 0 || len(nvda.Spark) != len(nvda.SparkTime) {
		t.Fatalf("spark %d points, %d times", len(nvda.Spark), len(nvda.SparkTime))
	}
	if nvda.Hours.Regular.Start.IsZero() || nvda.Hours.Location == nil {
		t.Fatalf("hours missing: %+v", nvda.Hours)
	}
}

func TestParseSparkIndices(t *testing.T) {
	qs, err := parseSpark(fixture(t, "spark_indices.json"))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]Quote{}
	for _, q := range qs {
		seen[q.Symbol] = q
	}
	for _, s := range []string{"^GSPC", "^IXIC", "^DJI", "^VIX", "BTC-USD", "GC=F", "CL=F", "^TNX", "EURUSD=X"} {
		if seen[s].Price == 0 {
			t.Errorf("%s has no price", s)
		}
	}
	if pct := seen["^GSPC"].ChangePct(); pct > 0 || pct < -1 {
		t.Errorf("S&P change %.3f%%, want the fixture's -0.197%%", pct)
	}
}

func TestParseChart(t *testing.T) {
	s, err := parseChart(fixture(t, "chart_1d.json"), Ranges[0])
	if err != nil {
		t.Fatal(err)
	}
	if s.Symbol != "AAPL" || len(s.Bars) == 0 {
		t.Fatalf("symbol %q bars %d", s.Symbol, len(s.Bars))
	}
	if s.PrevClose != 354.05 {
		t.Errorf("prev close %v, want 354.05", s.PrevClose)
	}
	b := s.Bars[0]
	if b.High < b.Low || b.Open == 0 || b.Volume == 0 {
		t.Errorf("first bar looks wrong: %+v", b)
	}

	y, err := parseChart(fixture(t, "chart_1y.json"), Ranges[5])
	if err != nil {
		t.Fatal(err)
	}
	if len(y.Bars) < 200 {
		t.Errorf("1y has %d bars", len(y.Bars))
	}
	if y.PrevClose != 0 {
		t.Errorf("a 1y chart must not claim a previous close, got %v", y.PrevClose)
	}
}

func TestChartSplitsExtendedHours(t *testing.T) {
	s, err := parseChart(fixture(t, "chart_1d_prepost.json"), Ranges[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Bars) == 0 || len(s.Extended) == 0 {
		t.Fatalf("regular %d, extended %d", len(s.Bars), len(s.Extended))
	}
	for _, b := range s.Bars {
		if !s.Hours.Regular.Contains(b.Time) {
			t.Fatalf("a regular bar at %v is outside the session", b.Time)
		}
	}
	// Mid-session, the pre-market is history, not the latest price.
	if _, ok := s.LastExtended(); ok {
		t.Fatal("pre-market bars claimed to be the latest price mid-session")
	}
}

func TestParseChartError(t *testing.T) {
	_, err := parseChart([]byte(`{"chart":{"result":null,"error":{"code":"Not Found","description":"No data found, symbol may be delisted"}}}`), Ranges[0])
	if err == nil || !strings.Contains(err.Error(), "delisted") {
		t.Fatalf("err = %v", err)
	}
}

func TestParseSearch(t *testing.T) {
	ms, news, err := parseSearch(fixture(t, "search.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(ms) == 0 || ms[0].Symbol != "AAPL" || ms[0].Name == "" {
		t.Fatalf("matches %+v", ms)
	}
	if len(news) == 0 || news[0].Publisher == "" || news[0].Time.IsZero() {
		t.Fatalf("news %+v", news)
	}
}

func TestParseRSS(t *testing.T) {
	arts, err := parseRSS(fixture(t, "headline.xml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(arts) < 10 {
		t.Fatalf("got %d articles", len(arts))
	}
	a := arts[0]
	if a.Title == "" || a.Summary == "" || a.Link == "" || a.Time.IsZero() || a.ID == "" {
		t.Fatalf("first article incomplete: %+v", a)
	}
	if strings.Contains(a.Title, "&amp;") || strings.Contains(a.Summary, "<") {
		t.Errorf("markup survived: %q / %q", a.Title, a.Summary)
	}

	mw, err := parseRSS(fixture(t, "marketwatch.xml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(mw) == 0 || strings.Contains(mw[0].Title, "&#x") {
		t.Fatalf("marketwatch: %+v", mw)
	}
	if mw[0].Publisher != "MarketWatch" {
		t.Errorf("publisher %q", mw[0].Publisher)
	}
}

func TestMergePublishers(t *testing.T) {
	arts, _ := parseRSS(fixture(t, "headline.xml"))
	_, news, _ := parseSearch(fixture(t, "search.json"))
	merged := mergePublishers(arts, news)
	found := false
	for _, a := range merged {
		if a.ID == "8bfcbe5b-b367-3855-accb-a3215b397ff5" {
			found = true
			if a.Publisher != "USA TODAY" || a.Summary == "" {
				t.Errorf("merge lost something: %+v", a)
			}
		}
	}
	if !found {
		t.Fatal("merged list lost the shared story")
	}
}

func TestParseScreener(t *testing.T) {
	ms, err := parseScreener(fixture(t, "screener.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(ms) == 0 || ms[0].Symbol == "" || ms[0].Price == 0 || ms[0].MarketCap == 0 {
		t.Fatalf("movers %+v", ms)
	}
	if ms[0].ChangePct() < 1 {
		t.Errorf("a day gainer should be up, got %.2f%%", ms[0].ChangePct())
	}
}

func TestParseTrending(t *testing.T) {
	ss, err := parseTrending(fixture(t, "trending.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(ss) != 10 || ss[0] != "MU" {
		t.Fatalf("trending %v", ss)
	}
}

func TestParseNasdaq(t *testing.T) {
	p, err := parseNasdaqSummary(fixture(t, "nasdaq_summary.json"))
	if err != nil {
		t.Fatal(err)
	}
	if p.Sector != "Technology" || p.MarketCap < 1e12 || p.Yield != 0.31 || p.Target != 360 {
		t.Fatalf("profile %+v", p)
	}
	parseNasdaqProfile(fixture(t, "nasdaq_profile.json"), &p)
	if !strings.HasPrefix(p.Description, "Apple revolutionized") || p.Website != "https://www.apple.com" || p.Name != "Apple Inc." {
		t.Fatalf("profile %+v", p)
	}
	es, err := parseEarnings(fixture(t, "nasdaq_earnings.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(es) == 0 || es[0].Symbol != "AVGO" || es[0].When != "after close" {
		t.Fatalf("earnings %+v", es[:min(3, len(es))])
	}
	for i := 1; i < len(es); i++ {
		if es[i].MarketCap > es[i-1].MarketCap {
			t.Fatalf("earnings not sorted by size at %d", i)
		}
	}
}

func TestSessionAt(t *testing.T) {
	qs, _ := parseSpark(fixture(t, "spark.json"))
	h := qs[0].Hours
	cases := map[time.Time]Session{
		h.Pre.Start.Add(time.Minute):     SessionPre,
		h.Regular.Start.Add(time.Minute): SessionRegular,
		h.Post.Start.Add(time.Minute):    SessionPost,
		h.Post.End.Add(time.Hour):        SessionClosed,
		h.Pre.Start.Add(-3 * time.Hour):  SessionClosed,
		h.Regular.End.Add(-time.Second):  SessionRegular,
	}
	for at, want := range cases {
		if got := h.SessionAt(at); got != want {
			t.Errorf("at %v: %v, want %v", at, got, want)
		}
	}
}

func TestClientAgainstFakeServer(t *testing.T) {
	hits := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits[r.URL.Path]++
		if ua := r.Header.Get("User-Agent"); !strings.HasPrefix(ua, "Mozilla/5.0") {
			t.Errorf("user agent %q", ua)
		}
		switch {
		case r.URL.Path == "/v7/finance/spark":
			if n := len(strings.Split(r.URL.Query().Get("symbols"), ",")); n > SparkLimit {
				t.Errorf("spark asked for %d symbols", n)
			}
			w.Write(fixture(t, "spark.json"))
		case strings.HasPrefix(r.URL.Path, "/v8/finance/chart/"):
			w.Write(fixture(t, "chart_1d.json"))
		case r.URL.Path == "/rss/2.0/headline":
			w.Write(fixture(t, "headline.xml"))
		case r.URL.Path == "/v1/finance/search":
			w.Write(fixture(t, "search.json"))
		case r.URL.Path == "/limited":
			w.WriteHeader(http.StatusTooManyRequests)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := New()
	c.Yahoo, c.YahooFeeds = srv.URL, srv.URL
	ctx := context.Background()

	syms := make([]string, 45)
	for i := range syms {
		syms[i] = "SYM" + string(rune('A'+i%26))
	}
	if _, err := c.Spark(ctx, syms); err != nil {
		t.Fatal(err)
	}
	if hits["/v7/finance/spark"] != 3 {
		t.Errorf("45 symbols took %d spark calls, want 3", hits["/v7/finance/spark"])
	}
	s, err := c.Chart(ctx, "AAPL", Ranges[0])
	if err != nil || len(s.Bars) == 0 || s.Fetched.IsZero() {
		t.Fatalf("chart %v %d", err, len(s.Bars))
	}
	arts, err := c.Headlines(ctx, []string{"AAPL"})
	if err != nil || len(arts) == 0 {
		t.Fatalf("headlines %v %d", err, len(arts))
	}
	for i := 1; i < len(arts); i++ {
		if arts[i].Time.After(arts[i-1].Time) {
			t.Fatal("headlines not newest first")
		}
	}

	if _, err := c.get(ctx, srv.URL+"/limited"); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("429 gave %v", err)
	}
	before := hits["/v7/finance/spark"]
	if _, err := c.Spark(ctx, []string{"AAPL"}); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("a cooled-down host should refuse locally, got %v", err)
	}
	if hits["/v7/finance/spark"] != before {
		t.Error("a cooled-down host was asked anyway")
	}
}

func TestUnreachableIsFriendly(t *testing.T) {
	c := New()
	c.Yahoo = "http://127.0.0.1:1" // nothing listens on port 1
	_, err := c.Spark(context.Background(), []string{"AAPL"})
	var u *Unreachable
	if !errors.As(err, &u) {
		t.Fatalf("err %T %v", err, err)
	}
	if err.Error() != "can't reach 127.0.0.1:1" {
		t.Fatalf("message %q", err.Error())
	}
	if Source("query1.finance.yahoo.com") != "Yahoo Finance" || Source("api.nasdaq.com") != "Nasdaq" {
		t.Fatal("sources misnamed")
	}
}

func TestPublisherFromLink(t *testing.T) {
	cases := map[string]string{
		"https://www.usatoday.com/story/x":    "USA Today",
		"https://uk.finance.yahoo.com/news/x": "Yahoo Finance",
		"https://example.org/a":               "example.org",
		"not a url":                           "",
	}
	for in, want := range cases {
		if got := publisherFromLink(in); got != want {
			t.Errorf("%q -> %q, want %q", in, got, want)
		}
	}
}
