package tui

import (
	"strings"

	tv "altscreen.io/mosaic"
	"altscreen.io/mosaic/ui"

	"git.toby.sh/toby/cooked/internal/feed"
)

// watchView is the watchlist: one row per symbol, or two when there is
// room, each with its price, the day's move and the day so far as a
// sparkline. What you hold is totalled at the foot.
type watchView struct {
	*ui.BaseView
	hands
	d *Desk

	rowH, listY, listH int     // the list's geometry, for clicks and paging
	addRow, holdRow    tv.Rect // the add-a-stock row and the holdings prompt
}

func newWatchView(d *Desk) *watchView {
	v := &watchView{BaseView: ui.NewBaseView(), d: d}
	v.bind(v)
	return v
}

// page is how many symbols one screen of the list shows.
func (v *watchView) page() int {
	if v.rowH <= 0 {
		return 10
	}
	return max(1, v.listH/v.rowH)
}

func (v *watchView) Draw() {
	d, th := v.d, v.d.th
	w, h := v.Size().X, v.Size().Y
	v.forget()
	blank(v, 0, 0, w, h)
	if w <= 0 || h <= 0 {
		return
	}
	edge := 0
	if !d.narrow {
		edge = 1
		vrule(v, w-1, 0, h, th.G.VRule, th.Rule)
	}
	cw := w - edge // content width

	label := th.Label
	if d.zone == zoneWatch && d.screen == screenDesk {
		label = th.AccentStrong
	}
	n := text(v, 2, 0, tracked("WATCHLIST"), label, cw-2)
	count := itoa(len(d.st.Watchlist))
	if d.sort != sortMine && cw-4-n-len(count) > tv.MeasureText(sortNames[d.sort])+4 {
		text(v, 2+n+3, 0, sortNames[d.sort], th.Faint, cw-n-5)
	}
	textRight(v, 0, 0, count, th.Faint, cw-2)

	v.addRow, v.holdRow = tv.Rect{}, tv.Rect{}
	foot := 0
	hold := d.holdings()
	switch {
	case hold.count > 0 && h >= 14:
		foot = 5
	case hold.count == 0 && h >= 26 && !d.narrow:
		foot = 4 // room to say what holdings are for
	}
	v.listY = 2
	// One row under the list always offers to add a stock.
	v.listH = h - v.listY - foot - 1
	syms := d.list()
	if len(syms) == 0 {
		v.rowH = 1
		lines := wrap("Nothing on the stove yet. Add a stock to watch: press a, or click below.", cw-4)
		for i, l := range lines {
			if 2+i >= h {
				break
			}
			text(v, 2, 2+i, l, th.Muted, cw-4)
		}
		v.drawAdd(2+len(lines)+1, cw)
		return
	}
	v.rowH = 1
	if len(syms)*2 <= v.listH && cw >= 34 {
		v.rowH = 2
	}
	per := v.page()
	// Keep the selection in view.
	if d.sel < d.top {
		d.top = d.sel
	}
	if d.sel >= d.top+per {
		d.top = d.sel - per + 1
	}
	d.top = max(0, min(d.top, max(len(syms)-per, 0)))

	for i := d.top; i < len(syms) && (i-d.top) < per; i++ {
		y := v.listY + (i-d.top)*v.rowH
		v.drawRow(syms[i], i == d.sel && d.peek == "", y, cw)
		v.clickable(tv.NewRect(0, y, cw, v.rowH))
	}
	if d.top > 0 {
		textRight(v, 0, v.listY-1, th.G.Up+" more", th.Faint, cw-2)
	}
	shown := min(len(syms)-d.top, per)
	addY := v.listY + shown*v.rowH
	v.drawAdd(addY, cw)
	if d.top+per < len(syms) {
		textRight(v, 0, addY, th.G.Down+" more", th.Faint, cw-2)
	}
	switch {
	case foot > 0 && hold.count > 0:
		v.drawHoldings(hold, h-foot, cw)
	case foot > 0:
		v.drawHoldingsPrompt(h-foot, cw)
	}
	// The markets fill the room the list leaves, above the holdings.
	used := addY + 1
	if room := h - foot - used; room >= len(tape)+4 && !d.narrow {
		v.drawMarkets(h-foot-len(tape)-2, cw)
	}
	if !d.narrow && d.newsPane.Visible() {
		if r := d.newsPane.Origin().Y - v.Origin().Y; r > 0 && r < h && th.G.VRule == "│" {
			v.SetCell(w-1, r, "├", th.Rule)
		}
	}
}

// drawAdd is the row under the list that adds a stock: the way in for
// anyone who has not found the key yet, and a click target besides.
func (v *watchView) drawAdd(y, w int) {
	th := v.d.th
	if y >= v.Size().Y {
		return
	}
	n := spans(v, 2, y, w-4,
		span{"+ ", th.AccentStrong},
		span{"Add a stock", th.Muted},
		span{"   a", th.Key})
	v.addRow = tv.NewRect(0, y, 2+n, 1)
	v.clickable(v.addRow)
}

// drawHoldingsPrompt stands where holdings will total, saying how to get
// them there.
func (v *watchView) drawHoldingsPrompt(y, w int) {
	d, th := v.d, v.d.th
	hrule(v, 1, y, w-2, th.G.Rule, th.Rule)
	text(v, 2, y+1, tracked("HOLDINGS"), th.Label, w-4)
	sym := d.symbol()
	lead := "Own some of these? Pick one and press "
	if sym != "" {
		lead = "Own some " + sym + "? Press "
	}
	lines := flow([]span{{lead, th.Faint}, {"p", th.Key}, {" to add your position; the total shows here.", th.Faint}}, w-4)
	for i, l := range lines {
		if i >= 2 {
			break
		}
		spans(v, 2, y+2+i, w-4, l...)
	}
	v.holdRow = tv.NewRect(0, y+1, w, 3)
	if sym != "" {
		v.clickable(v.holdRow)
	}
}

// drawMarkets is a compact table of the tape, for the space under a short
// watchlist.
func (v *watchView) drawMarkets(y, w int) {
	d, th := v.d, v.d.th
	hrule(v, 1, y-1, w-2, th.G.Rule, th.Rule)
	text(v, 2, y, tracked("MARKETS"), th.Label, w-4)
	for i, t := range tape {
		ry := y + 1 + i
		q, ok := d.quotes[t.symbol]
		text(v, 2, ry, t.label, th.Muted, 9)
		if !ok {
			continue
		}
		val := price(q.Price)
		if t.symbol == "^TNX" {
			val = priceAt(q.Price, 2) + "%"
		}
		attr := th.Text
		if fade, up := d.flashFade(t.symbol); fade > 0 {
			attr = th.Flash(map[bool]float64{true: 1, false: -1}[up], fade)
		}
		pill := " " + th.Arrow(q.Change()) + pctAbs(q.ChangePct()) + " "
		textRight(v, 0, ry, pill, th.Pill(q.Change()), w-1)
		textRight(v, 0, ry, val, attr, w-1-10)
		if sw := w - 1 - 10 - 11 - 12; sw >= 4 {
			v.drawSpark(q, 12, ry, sw, 1)
		}
	}
}

func (v *watchView) drawRow(sym string, selected bool, y, w int) {
	d, th := v.d, v.d.th
	q, ok := d.quote(sym)
	if selected {
		for r := 0; r < v.rowH; r++ {
			v.SetCell(0, y+r, th.G.Bar, th.Accent)
		}
	}
	symAttr := th.Strong
	if selected {
		symAttr = th.Select
	}
	left := 12
	text(v, 2, y, sym, symAttr, left)
	mx := 2 + min(tv.MeasureText(sym), left-1) + 1
	if _, held := d.st.Positions[sym]; held {
		v.SetCell(mx, y, "◆", th.Info) // you hold some
		mx += 2
	}
	if d.freshFor(sym) > 0 && mx < 2+left {
		v.SetCell(mx, y, "•", th.AccentStrong) // news since you looked
	}

	right := 10
	px := w - 1 - right
	if !ok {
		msg := "waiting"
		if e, seen := d.series[seriesKey(sym, feed.Ranges[0])]; seen && e.err != nil {
			msg = "no data"
		} else if d.quoteErr != nil {
			msg = "no quote"
		} else if !d.lastQuotes.IsZero() && !d.inflight["quotes"] {
			msg = "not found"
		}
		textRight(v, px, y, msg, th.Faint, right)
		return
	}

	priceAttr := th.Text
	if fade, up := d.flashFade(sym); fade > 0 {
		priceAttr = th.Flash(map[bool]float64{true: 1, false: -1}[up], fade)
	}
	ps := price(q.Price)
	pill := " " + th.Arrow(q.Change()) + pctAbs(q.ChangePct()) + " "

	if v.rowH == 2 {
		name := fitWords(shortName(q.Label()), left)
		text(v, 2, y+1, name, th.Muted, left)
		textRight(v, px, y, ps, priceAttr, right)
		textRight(v, px, y+1, pill, th.Pill(q.Change()), right)
		sx := 2 + left + 1
		sw := px - sx - 1
		if sw >= 6 {
			v.drawSpark(q, sx, y, sw, 2)
		}
		return
	}
	// One line: symbol, price, pill, and a spark if there is room.
	pw := tv.MeasureText(pill)
	sx := 2 + 8
	textRight(v, sx, y, ps, priceAttr, 10)
	text(v, sx+11, y, pill, th.Pill(q.Change()), pw)
	if spx := sx + 11 + pw + 1; w-1-spx >= 6 {
		v.drawSpark(q, spx, y, w-1-spx, 1)
	}
}

// drawSpark draws the day so far as a braille line across the session.
func (v *watchView) drawSpark(q feed.Quote, x, y, w, h int) {
	if len(q.Spark) < 2 {
		return
	}
	bars := make([]feed.Bar, len(q.Spark))
	for i, c := range q.Spark {
		bars[i] = feed.Bar{Time: q.SparkTime[i], Open: c, High: c, Low: c, Close: c}
	}
	tone := 1
	if q.Change() < 0 {
		tone = -1
	}
	// The list's sparklines run edge to edge over the day so far; the
	// chart above is where the shape of the whole session is told.
	style := styleLine
	if h == 1 {
		style = styleBars // one row of braille is only four dots tall
	}
	spec := chartSpec{bars: bars, style: style, cursor: -1, bare: true, tone: tone}
	drawChart(v, v.d.th, x, y, w, h, spec)
}

func (v *watchView) drawHoldings(hold holdings, y, w int) {
	th := v.d.th
	hrule(v, 1, y, w-2, th.G.Rule, th.Rule)
	n := text(v, 2, y+1, tracked("HOLDINGS"), th.Label, w-4)
	if hold.others > 0 {
		text(v, 2+n+2, y+1, "+"+itoa(hold.others)+" other currency", th.Faint, w-n-6-tv.MeasureText(moneyIn(hold.value, hold.currency)))
	}
	textRight(v, 0, y+1, moneyIn(hold.value, hold.currency), th.Strong, w-2)
	row := func(yy int, label string, amt, base float64) {
		text(v, 2, yy, label, th.Muted, 10)
		p := 0.0
		if base != 0 {
			p = amt / base * 100
		}
		spansRight(v, 0, yy, w-2,
			span{signedMoneyIn(amt, hold.currency), th.Move(amt)},
			span{"  ", th.Muted},
			span{pct(p), th.Move(amt)})
	}
	row(y+2, "today", hold.day, hold.value-hold.day)
	if hold.cost > 0 {
		row(y+3, "all time", hold.costValue-hold.cost, hold.cost)
	}
}

// HandleEvent: click a row to pick it, double-click to open it, and the
// wheel moves the selection.
func (v *watchView) HandleEvent(ev tv.Event) bool {
	d := v.d
	v.follow(ev)
	m, ok := tv.MouseEventData(ev)
	if !ok {
		return false
	}
	switch ev.Kind() {
	case tv.EvMouseWheel:
		switch {
		case m.Wheel&tv.MwUp != 0:
			d.selectIndex(d.sel - 1)
		case m.Wheel&tv.MwDown != 0:
			d.selectIndex(d.sel + 1)
		}
		d.zone = zoneWatch
		d.refresh()
		return true
	case tv.EvMouseDown:
		if v.addRow.Contains(m.Where) {
			d.startAdd()
			d.refresh()
			return true
		}
		if v.holdRow.Contains(m.Where) && d.symbol() != "" {
			d.openPosition()
			d.refresh()
			return true
		}
		if m.Where.Y < v.listY || v.rowH == 0 {
			return true
		}
		i := d.top + (m.Where.Y-v.listY)/v.rowH
		if i < len(d.list()) {
			d.selectIndex(i)
			d.zone = zoneWatch
			if m.EventFlags&tv.MeDoubleClick != 0 && d.narrow {
				d.showDetail = true
			}
		}
		d.refresh()
		return true
	}
	return false
}

// fitWords keeps as many whole words of s as fit in width, so a name that
// does not fit loses words rather than letters.
func fitWords(s string, width int) string {
	if tv.MeasureText(s) <= width {
		return s
	}
	out := ""
	for _, w := range strings.Fields(s) {
		next := w
		if out != "" {
			next = out + " " + w
		}
		if tv.MeasureText(next) > width {
			break
		}
		out = next
	}
	if out == "" {
		// One long word: show what fits of it rather than nothing.
		return tv.FitText(s, width, "")
	}
	return strings.TrimRight(out, ",.&-")
}
