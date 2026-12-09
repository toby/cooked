package tui

import (
	"strings"
	"testing"
	"time"

	"git.toby.sh/toby/cooked/internal/feed"
)

// hoursOn is a US trading day's periods on the given New York date.
func hoursOn(y int, m time.Month, d int) feed.Hours {
	at := func(h, min int) time.Time { return time.Date(y, m, d, h, min, 0, 0, newYork) }
	return feed.Hours{
		Pre:      feed.Period{Start: at(4, 0), End: at(9, 30)},
		Regular:  feed.Period{Start: at(9, 30), End: at(16, 0)},
		Post:     feed.Period{Start: at(16, 0), End: at(20, 0)},
		Location: newYork,
	}
}

func TestNextOpen(t *testing.T) {
	h := hoursOn(2026, 12, 11) // a Friday
	cases := []struct {
		now  time.Time
		want time.Time
	}{
		{time.Date(2026, 12, 11, 7, 0, 0, 0, newYork), time.Date(2026, 12, 11, 9, 30, 0, 0, newYork)},
		{time.Date(2026, 12, 11, 21, 0, 0, 0, newYork), time.Date(2026, 12, 14, 9, 30, 0, 0, newYork)}, // Friday night: Monday
		{time.Date(2026, 12, 12, 12, 0, 0, 0, newYork), time.Date(2026, 12, 14, 9, 30, 0, 0, newYork)}, // Saturday
	}
	for _, c := range cases {
		if got := nextOpen(h, c.now); !got.Equal(c.want) {
			t.Errorf("from %v: %v, want %v", c.now, got, c.want)
		}
	}
}

func TestClockSaysWhereTheMarketIs(t *testing.T) {
	d, _ := testDesk(t, "AAPL")
	h := hoursOn(2026, 12, 9)
	d.quotes["^GSPC"] = feed.Quote{Symbol: "^GSPC", Hours: h, Price: 1, PrevClose: 1}
	cases := map[time.Time]string{
		time.Date(2026, 12, 9, 12, 0, 0, 0, newYork): "open",
		time.Date(2026, 12, 9, 8, 0, 0, 0, newYork):  "pre-market",
		time.Date(2026, 12, 9, 17, 0, 0, 0, newYork): "after hours",
		time.Date(2026, 12, 9, 22, 0, 0, 0, newYork): "closed",
	}
	for at, want := range cases {
		d.now = func() time.Time { return at }
		var b strings.Builder
		for _, s := range d.header.clock() {
			b.WriteString(s.s)
		}
		if !strings.Contains(b.String(), want) {
			t.Errorf("at %v the clock says %q, want %q", at, b.String(), want)
		}
	}
	d.now = func() time.Time { return time.Date(2026, 12, 9, 12, 45, 0, 0, newYork) }
	var b strings.Builder
	for _, s := range d.header.clock() {
		b.WriteString(s.s)
	}
	// Halfway through the session: half the rule is drawn.
	if !strings.Contains(b.String(), "━━━━━━──────") || !strings.Contains(b.String(), "closes in 3h 15m") {
		t.Errorf("midday clock %q", b.String())
	}
}

func TestNextOpenAcrossAClockChange(t *testing.T) {
	// Hours arrive as Unix times, so they carry this machine's zone, not
	// New York's. Stepping a day must still land on 9:30 in New York after
	// the clocks spring forward on Sunday 14 March 2027.
	h := hoursOn(2027, 3, 12)
	h.Regular.Start = h.Regular.Start.In(time.FixedZone("Phoenix", -7*3600))
	friday := time.Date(2027, 3, 12, 21, 0, 0, 0, newYork)
	want := time.Date(2027, 3, 15, 9, 30, 0, 0, newYork)
	if got := nextOpen(h, friday); !got.Equal(want) {
		t.Fatalf("next open %v, want %v", got.In(newYork), want)
	}
}
