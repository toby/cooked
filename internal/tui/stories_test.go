package tui

import (
	"strings"
	"testing"
	"time"

	tv "altscreen.io/mosaic"

	"git.toby.sh/toby/cooked/internal/feed"
)

func someStories(now time.Time) []feed.Article {
	return []feed.Article{
		{ID: "1", Title: "Apple Stocks Edge Lower as EU Court Hears Its $2 Billion Fine Appeal and the Headline Runs Long", Publisher: "GuruFocus.com", Time: now.Add(-25 * time.Minute), Symbols: []string{"AAPL", "OPAI.PVT"}},
		{ID: "2", Title: "Short one", Publisher: "The Wall Street Journal", Time: now.Add(-time.Hour), Symbols: []string{"MSFT"}},
		{ID: "3", Title: "Yesterday's news", Publisher: "USA TODAY", Time: now.Add(-30 * time.Hour)},
	}
}

func rowText(r storyRow) map[int]string {
	out := map[int]string{}
	for _, it := range r.items {
		s := ""
		for _, p := range it.parts {
			s += p.s
		}
		out[it.x] = s
	}
	return out
}

func TestStoriesKeepAMeasureAndAColumn(t *testing.T) {
	d, _ := testDesk(t, "AAPL")
	arts := someStories(d.now())
	rows, first, last := d.layoutStories(arts, 140, -1, storyOpts{tickers: true})
	g := storyGeometry(140)
	if g.metaW == 0 || g.headW > measure {
		t.Fatalf("geometry %+v", g)
	}
	sources := map[int]bool{}
	for i := range arts {
		for _, r := range rows[first[i]:last[i]] {
			for x, s := range rowText(r) {
				if x == g.headX && tv.MeasureText(s) > g.headW {
					t.Fatalf("headline line wider than the measure: %q", s)
				}
			}
		}
		top := rowText(rows[first[i]])
		if _, ok := top[g.metaX]; ok {
			sources[g.metaX] = true
		} else {
			t.Fatalf("story %d has no source at the meta column: %v", i, top)
		}
	}
	if !strings.Contains(rowText(rows[first[0]])[g.metaX], "GuruFocus") || strings.Contains(rowText(rows[first[0]])[g.metaX], ".com") {
		t.Fatalf("masthead not cleaned: %v", rowText(rows[first[0]]))
	}
	// Only tickers you follow are named in a list.
	all := ""
	for _, r := range rows {
		for _, s := range rowText(r) {
			all += s + "\n"
		}
	}
	if !strings.Contains(all, "AAPL") || strings.Contains(all, "OPAI.PVT") || strings.Contains(all, "MSFT") {
		t.Fatalf("tickers: %q", all)
	}
}

func TestReadStoriesDim(t *testing.T) {
	d, _ := testDesk(t, "AAPL")
	arts := someStories(d.now())
	d.openReader(arts[1])
	d.card.close()
	rows, first, _ := d.layoutStories(arts, 140, -1, storyOpts{})
	g := storyGeometry(140)
	headAttr := func(i int) tv.StyleAttr {
		for _, it := range rows[first[i]].items {
			if it.x == g.headX {
				return it.parts[0].a
			}
		}
		return tv.StyleAttr{}
	}
	if headAttr(1) != d.th.Muted || headAttr(0) != d.th.Text {
		t.Fatal("a read story should dim and an unread one stay bright")
	}
}

func TestRoomyNamesTheDays(t *testing.T) {
	d, _ := testDesk(t, "AAPL")
	arts := someStories(d.now())
	rows, first, _ := d.layoutStories(arts, 140, 0, storyOpts{roomy: true, focused: true})
	var days []string
	for _, r := range rows {
		if r.art < 0 {
			if s, ok := rowText(r)[1]; ok {
				days = append(days, s)
			}
		}
	}
	if len(days) != 2 || days[0] != "Today" || days[1] != "Yesterday" {
		t.Fatalf("days %v", days)
	}
	// A blank line sits between stories of the same day.
	if gap := rows[first[1]-1]; gap.art != -1 || len(gap.items) != 0 {
		t.Fatalf("no gap before the second story: %+v", gap)
	}
	if !rows[first[0]].band {
		t.Fatal("the selected story should be banded")
	}
}

func TestNarrowStoriesStackTheirSource(t *testing.T) {
	d, _ := testDesk(t, "AAPL")
	arts := someStories(d.now())
	rows, first, last := d.layoutStories(arts, 50, -1, storyOpts{})
	if storyGeometry(50).metaW != 0 {
		t.Fatal("50 columns should stack")
	}
	if last[1]-first[1] != 2 || !strings.Contains(rowText(rows[first[1]+1])[7], "Wall Street Journal") {
		t.Fatalf("stacked: %v", rowText(rows[first[1]+1]))
	}
}
