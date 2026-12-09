package tui

import (
	"sort"
	"strings"

	tv "altscreen.io/mosaic"
	"altscreen.io/mosaic/ui"

	"git.toby.sh/toby/cooked/internal/feed"
)

// marketView is the whole market at a glance: the stove (sector heat), the
// indices, the day's movers, what people are looking up, who reports, and
// the market's news.
type marketView struct {
	*ui.BaseView
	hands
	d *Desk

	tiles     map[string]tv.Rect // sector symbol -> tile, for clicks
	moverHits [3][]tv.Rect
	storyHits []tv.Rect
	storyTop  int
	rowsShown [3]int
}

func newMarketView(d *Desk) *marketView {
	v := &marketView{BaseView: ui.NewBaseView(), d: d, tiles: map[string]tv.Rect{}}
	v.bind(v)
	return v
}

var moverTitles = [3]string{"GAINERS", "LOSERS", "MOST ACTIVE"}

func (v *marketView) movers(col int) []feed.Mover {
	m := v.d.mkt
	switch col {
	case 0:
		return m.gainers
	case 1:
		return m.losers
	case 2:
		return m.actives
	}
	return nil
}

// clamp keeps the selection on something that exists.
func (v *marketView) clamp() {
	m := &v.d.mkt
	n := len(m.stories)
	if m.col < 3 {
		n = min(len(v.movers(m.col)), max(v.rowsShown[m.col], 1))
	}
	m.row = max(0, min(m.row, n-1))
}

func (v *marketView) hasSelection() bool {
	m := v.d.mkt
	if m.col == 3 {
		return len(m.stories) > 0
	}
	return len(v.movers(m.col)) > 0
}

func (v *marketView) selectedMover() (feed.Mover, bool) {
	m := v.d.mkt
	if m.col > 2 {
		return feed.Mover{}, false
	}
	ms := v.movers(m.col)
	if m.row < 0 || m.row >= len(ms) {
		return feed.Mover{}, false
	}
	return ms[m.row], true
}

// activate looks closer at the selection.
func (v *marketView) activate() {
	d := v.d
	if mv, ok := v.selectedMover(); ok {
		d.peekAt(mv.Symbol)
		return
	}
	if d.mkt.col == 3 && d.mkt.row < len(d.mkt.stories) {
		d.openReader(d.mkt.stories[d.mkt.row])
	}
}

func (v *marketView) open() {
	d := v.d
	if mv, ok := v.selectedMover(); ok {
		d.openURL(feed.QuoteURL(mv.Symbol))
		return
	}
	if d.mkt.col == 3 && d.mkt.row < len(d.mkt.stories) {
		d.openStory(d.mkt.stories[d.mkt.row])
	}
}

func (v *marketView) Draw() {
	d, th := v.d, v.d.th
	w, h := v.Size().X, v.Size().Y
	blank(v, 0, 0, w, h)
	defer func() {
		v.forget()
		for _, r := range v.tiles {
			v.clickable(r)
		}
		for _, hs := range v.moverHits {
			for _, r := range hs {
				v.clickable(r)
			}
		}
		for _, r := range v.storyHits {
			v.clickable(r)
		}
	}()
	if w < 20 || h < 4 {
		return
	}
	x0, cw := 2, w-4
	y := 0

	// The stove.
	y = v.drawStove(x0, y, cw, h)
	y++

	// Indices, in two columns when there is room.
	if y < h-4 {
		text(v, x0, y, tracked("MARKETS"), th.Label, cw)
		y++
		cols := 1
		if cw >= 96 {
			cols = 2
		}
		per := (len(tape) + cols - 1) / cols
		colW := (cw - (cols-1)*4) / cols
		for i, t := range tape {
			c, r := i/per, i%per
			if y+r >= h {
				continue
			}
			v.drawIndex(t.symbol, t.label, x0+c*(colW+4), y+r, colW)
		}
		y += per + 1
	}

	// Movers, three abreast.
	moverRows := min(8, max(0, (h-y-2)/2))
	if moverRows >= 3 {
		colW := (cw - 8) / 3
		for c := 0; c < 3; c++ {
			v.rowsShown[c] = moverRows
			v.drawMovers(c, x0+c*(colW+4), y, colW, moverRows)
		}
		y += moverRows + 2
	} else {
		v.rowsShown = [3]int{}
	}

	// The market's news beside what is trending and who reports.
	if y < h-2 {
		side := 0
		if cw >= 100 {
			side = cw * 34 / 100
		}
		storyW := cw - side
		if side > 0 {
			storyW -= 4
		}
		label := th.Label
		if d.mkt.col == 3 {
			label = th.AccentStrong
		}
		text(v, x0, y, tracked("MARKET NEWS"), label, storyW)
		arts := d.mkt.stories
		switch {
		case len(arts) > 0:
			sel := d.mkt.row
			if d.mkt.col != 3 {
				sel = -1
			}
			rows, first, last := d.layoutStories(arts, storyW+1, sel, storyOpts{focused: d.mkt.col == 3})
			v.storyHits = d.drawStoryRows(v, x0-1, y+1, storyW+1, h-y-1, rows, first, last, sel, &v.storyTop)
		case d.mkt.storiesErr != nil:
			text(v, x0, y+1, "No market news right now. "+sentence(d.mkt.storiesErr), th.Down, storyW)
		default:
			text(v, x0, y+1, "Fetching the market's news.", th.Faint, storyW)
		}
		if side > 0 {
			v.drawSide(x0+storyW+4, y, side, h-y)
		}
	}
}

// drawStove draws the sector tiles, hottest first, and returns the row
// after them.
func (v *marketView) drawStove(x, y, w, h int) int {
	d, th := v.d, v.d.th
	type tile struct {
		sym, label string
		q          feed.Quote
	}
	var ts []tile
	for _, s := range sectors {
		if q, ok := d.quotes[s.symbol]; ok {
			ts = append(ts, tile{s.symbol, s.label, q})
		}
	}
	title := tracked("THE STOVE")
	n := text(v, x, y, title, th.AccentStrong, w)
	text(v, x+n+3, y, "how hot each sector is running today", th.Faint, w-n-3)
	y++
	if len(ts) == 0 {
		text(v, x, y+1, "Lighting the burners.", th.Faint, w)
		return y + 3
	}
	sort.SliceStable(ts, func(i, j int) bool { return ts[i].q.ChangePct() > ts[j].q.ChangePct() })
	per := len(ts)
	for per > 1 && w/per < 15 {
		per = (per + 1) / 2
	}
	tileH, gapH := 3, 0
	if h < 30 {
		tileH = 2
	}
	if h >= 38 {
		gapH = 1
	}
	rows := (len(ts) + per - 1) / per
	tw := w / per
	clear(v.tiles)
	for i, t := range ts {
		r, c := i/per, i%per
		tx, ty := x+c*tw, y+r*(tileH+gapH)
		width := tw - 1
		if c == per-1 {
			width = w - c*tw
		}
		attr, faint := th.Heat(t.q.ChangePct())
		fill(v, tx, ty, width, tileH, attr)
		text(v, tx+1, ty, t.label, attr, width-2)
		pctS := th.Arrow(t.q.Change()) + pctAbs(t.q.ChangePct())
		if tileH == 3 {
			text(v, tx+1, ty+1, pctS, attr, width-2)
			text(v, tx+1, ty+2, t.sym, faint, width-2)
		} else {
			textRight(v, tx, ty+1, pctS+" ", attr, width)
			text(v, tx+1, ty+1, t.sym, faint, width-2)
		}
		if fade, up := d.flashFade(t.sym); fade > 0 {
			textRight(v, tx, ty, th.Arrow(map[bool]float64{true: 1, false: -1}[up])+" ", attr, width)
		}
		v.tiles[t.sym] = tv.NewRect(tx, ty, width, tileH)
	}
	return y + rows*(tileH+gapH) - gapH
}

func (v *marketView) drawIndex(sym, label string, x, y, w int) {
	d, th := v.d, v.d.th
	q, ok := d.quotes[sym]
	text(v, x, y, label, th.Muted, 10)
	if !ok {
		text(v, x+10, y, "waiting", th.Faint, w-10)
		return
	}
	val := price(q.Price)
	if sym == "^TNX" {
		val = priceAt(q.Price, 2) + "%"
	}
	attr := th.Text
	if fade, up := d.flashFade(sym); fade > 0 {
		attr = th.Flash(map[bool]float64{true: 1, false: -1}[up], fade)
	}
	textRight(v, x+10, y, val, attr, 11)
	pill := " " + th.Arrow(q.Change()) + pctAbs(q.ChangePct()) + " "
	textRight(v, x+22, y, pill, th.Pill(q.Change()), 9)
	if sw := w - 33; sw >= 6 && len(q.Spark) > 1 {
		bars := make([]feed.Bar, len(q.Spark))
		for i, c := range q.Spark {
			bars[i] = feed.Bar{Time: q.SparkTime[i], Open: c, High: c, Low: c, Close: c}
		}
		tone := 1
		if q.Change() < 0 {
			tone = -1
		}
		drawChart(v, th, x+33, y, sw, 1, chartSpec{bars: bars, style: styleBars, cursor: -1, bare: true, tone: tone})
	}
}

func (v *marketView) drawMovers(col, x, y, w, rows int) {
	d, th := v.d, v.d.th
	m := d.mkt
	label := th.Label
	if m.col == col {
		label = th.AccentStrong
	}
	text(v, x, y, tracked(moverTitles[col]), label, w)
	ms := v.movers(col)
	v.moverHits[col] = v.moverHits[col][:0]
	if len(ms) == 0 {
		msg := "Fetching."
		if m.moversErr != nil {
			msg = "Unavailable right now."
		}
		text(v, x, y+2, msg, th.Faint, w)
		return
	}
	for i := 0; i < rows && i < len(ms); i++ {
		mv := ms[i]
		ry := y + 2 + i
		on := m.col == col && m.row == i
		if on {
			v.SetCell(x-1, ry, th.G.Bar, th.Accent)
		}
		symAttr := th.Strong
		if on {
			symAttr = th.Select
		}
		text(v, x, ry, mv.Symbol, symAttr, 7)
		pill := " " + th.Arrow(mv.Change()) + pctAbs(mv.ChangePct()) + " "
		right := 10 + 1 + tv.MeasureText(pill)
		if col == 2 {
			right = 10 + 1 + 7
		}
		nameW := w - 8 - right - 1
		if nameW >= 4 {
			text(v, x+8, ry, fitWords(shortName(mv.Label()), nameW), th.Muted, nameW)
		}
		textRight(v, x+w-right, ry, price(mv.Price), th.Text, 10)
		if col == 2 {
			textRight(v, x+w-7, ry, compact(float64(mv.Volume)), th.Info, 7)
		} else {
			textRight(v, x+w-tv.MeasureText(pill), ry, pill, th.Pill(mv.Change()), tv.MeasureText(pill))
		}
		v.moverHits[col] = append(v.moverHits[col], tv.NewRect(x, ry, w, 1))
	}
}

// drawSide is what is trending and who reports earnings.
func (v *marketView) drawSide(x, y, w, h int) {
	d, th := v.d, v.d.th
	m := d.mkt
	text(v, x, y, tracked("TRENDING"), th.Label, w)
	row := y + 1
	if len(m.trending) > 0 {
		var parts []span
		for i, s := range m.trending {
			if i > 0 {
				parts = append(parts, span{"   ", th.Muted})
			}
			label, attr := s, th.Text
			if q, ok := d.quotes[s]; ok {
				label = s + " " + th.Arrow(q.Change()) + pctAbs(q.ChangePct())
				attr = th.Move(q.Change())
			}
			parts = append(parts, span{strings.ReplaceAll(label, " ", " "), attr})
		}
		for _, l := range flow(parts, w) {
			if row >= y+h {
				return
			}
			spans(v, x, row, w, l...)
			row++
		}
	} else {
		text(v, x, row, "Nothing yet.", th.Faint, w)
		row++
	}
	row++
	if row >= y+h-1 {
		return
	}
	when := "TODAY"
	if !m.earningsDay.IsZero() && m.earningsDay.YearDay() != d.now().In(newYork).YearDay() {
		when = strings.ToUpper(m.earningsDay.Format("Monday"))
	}
	text(v, x, row, tracked("EARNINGS")+"  "+when, th.Label, w)
	row++
	if len(m.earnings) == 0 {
		text(v, x, row, "No one reports.", th.Faint, w)
		return
	}
	for _, e := range m.earnings {
		if row >= y+h {
			break
		}
		text(v, x, row, e.Symbol, th.Strong, 7)
		nameW := w - 8 - 13
		text(v, x+8, row, fitWords(shortName(e.Name), nameW), th.Muted, nameW)
		textRight(v, x, row, e.When, th.Faint, w)
		row++
	}
}

// HandleEvent: click a tile or a mover to look closer, a story to pick it.
func (v *marketView) HandleEvent(ev tv.Event) bool {
	d := v.d
	v.follow(ev)
	m, ok := tv.MouseEventData(ev)
	if !ok || ev.Kind() != tv.EvMouseDown {
		return false
	}
	for sym, r := range v.tiles {
		if r.Contains(m.Where) {
			d.peekAt(sym)
			d.refresh()
			return true
		}
	}
	for c := 0; c < 3; c++ {
		for i, r := range v.moverHits[c] {
			if r.Contains(m.Where) {
				if d.mkt.col == c && d.mkt.row == i {
					v.activate()
				}
				d.mkt.col, d.mkt.row = c, i
				d.refresh()
				return true
			}
		}
	}
	for i, r := range v.storyHits {
		if r.Contains(m.Where) {
			if d.mkt.col == 3 && d.mkt.row == i {
				v.activate()
			}
			d.mkt.col, d.mkt.row = 3, i
			d.refresh()
			return true
		}
	}
	return false
}
