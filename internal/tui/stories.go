package tui

import (
	"strings"
	"time"

	tv "altscreen.io/mosaic"

	"git.toby.sh/toby/cooked/internal/feed"
)

// Headlines are set like a good newspaper's index, so they can be scanned
// rather than read:
//
//	▎ 21m   Apple Stocks Edge Lower as EU Court Hears Its     GuruFocus
//	        $2 Billion Fine Appeal                            AAPL
//
// A gutter for the selection and the new-story dot; the time, right-aligned
// and quiet; the headline in a column no wider than reads comfortably, its
// wrapped lines hanging under the first; and beside it, at one fixed
// place, who wrote it and which of your tickers it touches. The headline is
// the only thing at full strength, and it dims once you have read the
// story. When the list has room, stories get a line between them and the
// days are named.

// measure is the widest a headline line may run: past about seventy
// characters the eye loses its way back to the next line.
const measure = 72

// storyOpts say how a list of stories is set.
type storyOpts struct {
	focused bool // the list has the keyboard: band the selection
	dots    bool // mark stories new since you looked
	roomy   bool // a line between stories, and the days named
	tickers bool // name the watched tickers each story touches
}

// placed is a run of spans at a column.
type placed struct {
	x     int
	parts []span
}

// storyRow is one row of a laid-out list.
type storyRow struct {
	art   int // the article it belongs to, or -1 for a day or a gap
	band  bool
	items []placed
}

// storyGeom is where a list's columns fall within its width.
type storyGeom struct {
	headX, headW int
	metaX, metaW int // metaW 0: the meta sits under the headline
}

func storyGeometry(width int) storyGeom {
	g := storyGeom{headX: 7}
	avail := width - g.headX
	if avail >= 40+3+16 {
		g.metaW = min(max(avail/4, 16), 22)
		g.headW = min(avail-3-g.metaW, measure)
		// Room left over once the headline has its measure goes to the
		// source, so fewer names wrap.
		g.metaW = min(avail-3-g.headW, 26)
		g.metaX = g.headX + g.headW + 3
		return g
	}
	g.headW = max(min(avail, measure), 1)
	return g
}

// layoutStories sets out arts in rows, and says which rows each article
// spans: rows[first[i]:last[i]].
func (d *Desk) layoutStories(arts []feed.Article, width, sel int, o storyOpts) (rows []storyRow, first, last []int) {
	th := d.th
	g := storyGeometry(width)
	now := d.now()
	first = make([]int, len(arts))
	last = make([]int, len(arts))
	day := ""
	for i, a := range arts {
		if o.roomy {
			if label := dayLabel(a.Time, now); label != day {
				if i > 0 {
					rows = append(rows, storyRow{art: -1})
				}
				day = label
				rule := g.headW + g.headX - 1 - tv.MeasureText(label) - 1
				if g.metaW > 0 {
					rule += 3 + g.metaW
				}
				rows = append(rows, storyRow{art: -1, items: []placed{
					{1, []span{{label, th.Label}}},
					{1 + tv.MeasureText(label) + 1, []span{{strings.Repeat(th.G.Rule, max(rule, 0)), th.Rule}}},
				}})
			} else if i > 0 {
				rows = append(rows, storyRow{art: -1})
			}
		}
		on := i == sel && o.focused
		head := th.Text
		switch {
		case on:
			head = th.Strong
		case d.read[storyKey(a)]:
			head = th.Muted
		}
		headLines := flow([]span{{a.Title, head}}, g.headW)

		var source []span
		if p := feed.Masthead(a.Publisher); p != "" {
			source = []span{{p, th.Muted}}
		}
		tickers := d.storyTickers(a, o.tickers)
		var metaLines [][]span
		if g.metaW > 0 {
			metaLines = append(metaLines, flow(source, g.metaW)...)
			metaLines = append(metaLines, flow(tickers, g.metaW)...)
		} else {
			line := source
			if len(tickers) > 0 {
				if len(line) > 0 {
					line = append(line, span{"   ", th.Muted})
				}
				line = append(line, tickers...)
			}
			headLines = append(headLines, flow(line, g.headW)...)
		}

		first[i] = len(rows)
		n := max(len(headLines), len(metaLines))
		for r := 0; r < n; r++ {
			row := storyRow{art: i, band: on}
			if r == 0 {
				switch {
				case on:
					row.items = append(row.items, placed{0, []span{{th.G.Bar, th.Accent}}})
				case o.dots && d.fresh(a):
					row.items = append(row.items, placed{0, []span{{"•", th.AccentStrong}}})
				}
				when := ago(a.Time, now)
				row.items = append(row.items, placed{1 + max(4-tv.MeasureText(when), 0), []span{{when, th.Faint}}})
			} else if on {
				row.items = append(row.items, placed{0, []span{{th.G.Bar, th.Accent}}})
			}
			if r < len(headLines) {
				row.items = append(row.items, placed{g.headX, headLines[r]})
			}
			if r < len(metaLines) {
				row.items = append(row.items, placed{g.metaX, metaLines[r]})
			}
			rows = append(rows, row)
		}
		last[i] = len(rows)
	}
	return rows, first, last
}

// storyTickers are the tickers a story touches that you watch or are
// looking at, coloured by how they are doing today. Tickers you do not
// follow are left out of lists: they are noise until you open the story.
func (d *Desk) storyTickers(a feed.Article, want bool) []span {
	if !want {
		return nil
	}
	th := d.th
	var out []span
	for _, s := range a.Symbols {
		if !d.watching(s) && s != d.peek {
			continue
		}
		if len(out) > 0 {
			out = append(out, span{"  ", th.Muted})
		}
		attr := th.Faint
		if q, ok := d.quotes[s]; ok {
			attr = th.Move(q.Change())
		}
		out = append(out, span{s, attr})
	}
	return out
}

// dayLabel names the day a story is from, the way a person would.
func dayLabel(t, now time.Time) string {
	t, now = t.In(time.Local), now.In(time.Local)
	y1, m1, d1 := t.Date()
	y2, m2, d2 := now.Date()
	today := time.Date(y2, m2, d2, 0, 0, 0, 0, time.Local)
	that := time.Date(y1, m1, d1, 0, 0, 0, 0, time.Local)
	switch days := int(today.Sub(that).Hours() / 24); {
	case days <= 0:
		return "Today"
	case days == 1:
		return "Yesterday"
	case days < 7:
		return t.Format("Monday")
	}
	return t.Format("Monday, January 2")
}

// drawStoryRows draws rows from *top, scrolled so the selected story shows
// whole (with its day's name when that fits), and returns where each
// story landed, for clicks.
func (d *Desk) drawStoryRows(w tv.TextCellWriter, x, y, width, height int, rows []storyRow, first, last []int, sel int, top *int) []tv.Rect {
	th := d.th
	hits := make([]tv.Rect, len(first))
	if height <= 0 || len(rows) == 0 {
		return hits
	}
	if sel >= 0 && sel < len(first) {
		a, b := first[sel], last[sel]
		// Bring a day's name above the selection into view with it.
		if a >= 1 && rows[a-1].art < 0 && len(rows[a-1].items) > 0 {
			a--
		} else if a >= 2 && rows[a-1].art < 0 && rows[a-2].art < 0 && len(rows[a-2].items) > 0 {
			a -= 2
		}
		if a < *top {
			*top = a
		}
		if b > *top+height {
			*top = b - height
		}
	}
	*top = max(0, min(*top, len(rows)-height))
	band := th.Band()
	for r := 0; r < height && *top+r < len(rows); r++ {
		row := rows[*top+r]
		ry := y + r
		if row.band && !th.Mono {
			fill(w, x, ry, width, 1, tv.MakeStyleAttr(tv.CDefault, band))
		}
		for _, it := range row.items {
			parts := it.parts
			if row.band && !th.Mono {
				parts = make([]span, len(it.parts))
				for k, p := range it.parts {
					p.a.Back = band
					parts[k] = p
				}
			}
			spans(w, x+it.x, ry, width-it.x, parts...)
		}
		if row.art >= 0 {
			h := hits[row.art]
			if h.Width() == 0 {
				hits[row.art] = tv.NewRect(x, ry, width, 1)
			} else {
				hits[row.art] = tv.NewRect(x, h.Origin.Y, width, ry-h.Origin.Y+1)
			}
		}
	}
	return hits
}
