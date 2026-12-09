package feed

import (
	"context"
	"os"
	"testing"
	"time"
)

// TestLive talks to the real sources. It only runs with COOKED_LIVE=1, so
// the suite never depends on the network or on Yahoo's mood.
func TestLive(t *testing.T) {
	if os.Getenv("COOKED_LIVE") != "1" {
		t.Skip("set COOKED_LIVE=1 to hit the real endpoints")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	c := New()

	qs, err := c.Spark(ctx, []string{"AAPL", "^GSPC", "BTC-USD"})
	if err != nil || len(qs) != 3 {
		t.Fatalf("spark: %v (%d)", err, len(qs))
	}
	for s, q := range qs {
		t.Logf("%-8s %10.2f %+6.2f%%  %d points", s, q.Price, q.ChangePct(), len(q.Spark))
	}
	for _, r := range Ranges {
		s, err := c.Chart(ctx, "AAPL", r)
		if err != nil || len(s.Bars) == 0 {
			t.Errorf("chart %s: %v", r.Label, err)
			continue
		}
		t.Logf("chart %-3s %4d bars from %s", r.Label, len(s.Bars), s.Bars[0].Time.Format(time.DateOnly))
	}
	arts, err := c.Headlines(ctx, []string{"AAPL"})
	if err != nil || len(arts) == 0 {
		t.Fatalf("headlines: %v", err)
	}
	t.Logf("headline: %s — %s", arts[0].Publisher, arts[0].Title)
	// MarketNews quietly skips a desk that fails, so ask each one here.
	for _, desk := range newsDesks {
		body, err := c.get(ctx, desk.url(c))
		if err != nil {
			t.Errorf("%s %s: %v", desk.publisher, desk.url(c), err)
			continue
		}
		arts, err := parseRSS(body)
		if err != nil || len(arts) == 0 {
			t.Errorf("%s %s: %d stories, %v", desk.publisher, desk.url(c), len(arts), err)
			continue
		}
		sortArticles(arts)
		t.Logf("%-15s %2d stories, newest %s", desk.publisher, len(arts), arts[0].Time.Format(time.DateTime))
	}
	top, err := c.MarketNews(ctx)
	if err != nil || len(top) == 0 {
		t.Errorf("market news: %v", err)
	} else {
		t.Logf("market news: %d stories, from %s back to %s", len(top), top[0].Time.Format(time.DateTime), top[len(top)-1].Time.Format(time.DateTime))
	}
	for _, id := range []Screener{DayGainers, DayLosers, MostActives} {
		ms, err := c.Screen(ctx, id, 5)
		if err != nil || len(ms) == 0 {
			t.Errorf("screen %s: %v", id, err)
		}
	}
	if _, err := c.Trending(ctx, "US", 10); err != nil {
		t.Errorf("trending: %v", err)
	}
	p, err := c.Profile(ctx, "AAPL")
	if err != nil {
		t.Errorf("profile: %v", err)
	}
	t.Logf("profile: %+v", p)
	if _, err := c.Earnings(ctx, time.Now()); err != nil {
		t.Errorf("earnings: %v", err)
	}
}
