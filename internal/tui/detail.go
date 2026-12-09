package tui

import (
	"fmt"
	"math"
	"strings"
	"time"

	tv "altscreen.io/mosaic"
	"altscreen.io/mosaic/ui"

	"git.toby.sh/toby/cooked/internal/feed"
	"git.toby.sh/toby/cooked/internal/store"
)

// detailView is the selected symbol up close: its name and price, the
// chart over the chosen range with a crosshair to read it by, and the
// facts underneath, down to how well done it is.
type detailView struct {
	*ui.BaseView
	hands
	d *Desk

	geom      chartGeom
	chartRect tv.Rect
	tabRects  []tv.Rect
	ownRect   tv.Rect // the "own some?" prompt, a click target
}

func newDetailView(d *Desk) *detailView {
	v := &detailView{BaseView: ui.NewBaseView(), d: d}
	v.bind(v)
	return v
}

func (v *detailView) Draw() {
	d, th := v.d, v.d.th
	w, h := v.Size().X, v.Size().Y
	blank(v, 0, 0, w, h)
	v.geom = chartGeom{}
	v.chartRect = tv.NewRect(0, 0, 0, 0)
	v.tabRects = v.tabRects[:0]
	v.ownRect = tv.Rect{}
	v.forget()
	if w <= 4 || h <= 2 {
		return
	}
	x0, cw := 2, w-4
	sym := d.symbol()
	if sym == "" {
		for i, l := range wrap("Pick something from the list, or press / to find a symbol.", cw) {
			text(v, x0, 1+i, l, th.Muted, cw)
		}
		return
	}
	q, haveQ := d.quote(sym)
	prof := d.profiles[sym].p

	// The title: symbol and name, and where it trades.
	y := 0
	symAttr := th.Strong
	if d.zone != zoneWatch {
		symAttr = th.AccentStrong
	}
	used := text(v, x0, y, sym, symAttr, cw)
	var meta []string
	if q.Exchange != "" {
		meta = append(meta, q.Exchange)
	}
	if q.Currency != "" {
		meta = append(meta, q.Currency)
	}
	if prof.Sector != "" {
		meta = append(meta, prof.Sector)
	}
	if prof.Industry != "" && cw > 110 {
		meta = append(meta, prof.Industry)
	}
	metaS := strings.Join(meta, " "+th.G.Dot+" ")
	for len(meta) > 0 && used+2+tv.MeasureText(q.Label())+3+tv.MeasureText(metaS) > cw {
		meta = meta[:len(meta)-1]
		metaS = strings.Join(meta, " "+th.G.Dot+" ")
	}
	if haveQ {
		room := cw - used - 2
		if metaS != "" {
			room -= tv.MeasureText(metaS) + 3
		}
		used += 2 + text(v, x0+used+2, y, fitWords(q.Label(), room), th.Text, room)
	}
	if d.peek != "" {
		chip := " not on your list " + th.G.Dot + " a adds it "
		if used+2+tv.MeasureText(chip) <= cw-tv.MeasureText(metaS)-2 {
			text(v, x0+used+2, y, chip, th.Pill(0).WithTextAttr(tv.AttrItalic), cw-used-2)
		}
	}
	textRight(v, x0, y, metaS, th.Muted, cw)

	if !haveQ {
		msg := "Fetching " + sym + "."
		if e, ok := d.currentSeries(); ok && e.err != nil {
			msg = "Couldn't get " + sym + ": " + e.err.Error() + ". Trying again shortly."
		}
		for i, l := range wrap(msg, cw) {
			text(v, x0, 2+i, l, th.Muted, cw)
		}
		return
	}

	// The price, big when there is room.
	y = 2
	priceAttr := th.Strong
	if fade, up := d.flashFade(sym); fade > 0 {
		priceAttr = th.Flash(map[bool]float64{true: 1, false: -1}[up], fade)
	}
	ps := price(q.Price)
	change := []span{
		{th.Arrow(q.Change()) + " " + priceAt(math.Abs(q.Change()), decimals(q.Price)), th.MoveStrong(q.Change())},
		{"  " + pct(q.ChangePct()), th.MoveStrong(q.Change())},
		{"  today", th.Muted},
	}
	asOf := v.asOf(q)
	bw := bigWidth(ps)
	if h >= 20 && cw >= bw+28 {
		drawBig(v, th, x0, y, ps, priceAttr)
		bx := x0 + bw + 3
		spans(v, bx, y, cw-bw-3, change...)
		spans(v, bx, y+1, cw-bw-3, asOf...)
		if ext := v.extended(sym, q); ext != nil {
			spans(v, bx, y+2, cw-bw-3, ext...)
		} else if p, ok := d.st.Positions[sym]; ok && p.Shares != 0 {
			spans(v, bx, y+2, cw-bw-3, v.holdingLine(q, p, true)...)
		} else if q.Type != "INDEX" {
			// Say, where the holding would be, that it can be.
			prompt := []span{{"Own some? ", th.Faint}, {"p", th.Key}, {" adds your position", th.Faint}}
			if d.peek != "" {
				prompt = []span{{"Watch it? ", th.Faint}, {"a", th.Key}, {" adds it to your list", th.Faint}}
			}
			n := spans(v, bx, y+2, cw-bw-3, prompt...)
			v.ownRect = tv.NewRect(bx, y+2, n, 1)
			v.clickable(v.ownRect)
		}
		y += 4
	} else {
		n := text(v, x0, y, ps, priceAttr, cw)
		n += spans(v, x0+n+2, y, cw-n-2, change...)
		if h >= 12 {
			line := asOf
			if ext := v.extended(sym, q); ext != nil {
				line = ext
			}
			spans(v, x0, y+1, cw, line...)
			y++
		}
		y += 2
	}

	// The ranges, and what the range did or what the crosshair reads.
	e, haveS := d.currentSeries()
	tx := x0
	for i, r := range feed.Ranges {
		label := " " + r.Label + " "
		attr := th.Muted
		if i == d.rangeIdx {
			attr = th.Caret.WithTextAttr(tv.AttrBold)
		}
		n := text(v, tx, y, label, attr, x0+cw-tx)
		v.tabRects = append(v.tabRects, tv.NewRect(tx, y, n, 1))
		v.clickable(tv.NewRect(tx, y, n, 1))
		tx += n
	}
	// The readout waits for the chart: the crosshair reads its geometry.
	readY, readRoom := y, x0+cw-tx-2
	defer func() {
		if !haveS || len(v.spec(e.s).bars) == 0 {
			return
		}
		if r := v.readout(e.s); spansWidth(r...) <= readRoom {
			spansRight(v, x0, readY, cw, r...)
		}
	}()
	y += 1
	if h >= 26 {
		y++
	}

	// What sits under the chart decides how tall the chart can be.
	stats := v.statRows(sym, q, prof, cw)
	volH := 0
	if h >= 28 {
		volH = 2
	}
	chartH := h - y - volH - 1 - len(stats) - 1
	for chartH < 5 && len(stats) > 0 {
		stats = stats[:len(stats)-1]
		chartH = h - y - volH - 1 - len(stats) - 1
	}
	if chartH < 3 && volH > 0 {
		volH = 0
		chartH = h - y - 1 - len(stats) - 1
	}
	if chartH >= 3 {
		switch {
		case haveS && (len(e.s.Bars) > 0 || len(e.s.Extended) > 0):
			v.drawChartArea(e.s, x0, y, cw, chartH, volH)
		case haveS && e.err != nil:
			for i, l := range wrap("No chart: "+e.err.Error()+".", cw) {
				text(v, x0, y+chartH/2+i, l, th.Down, cw)
			}
		default:
			textCenter(v, x0, y+chartH/2, "Fetching the "+d.rng().Label+" chart", th.Faint, cw)
		}
		y += chartH + volH + 1
	}
	y++
	for _, row := range stats {
		if y >= h {
			break
		}
		row(y)
		y++
	}
}

// asOf says when the price is from, in the exchange's time, and what the
// market is doing.
func (v *detailView) asOf(q feed.Quote) []span {
	th := v.d.th
	if q.Time.IsZero() {
		return nil
	}
	loc := q.Hours.Location
	if loc == nil {
		loc = time.Local
	}
	t := q.Time.In(loc)
	stamp := t.Format("15:04 MST")
	if v.d.now().In(loc).YearDay() != t.YearDay() {
		stamp = t.Format("Mon Jan 2, 15:04 MST")
	}
	out := []span{{"as of " + stamp, th.Muted}}
	if q.Type == "CRYPTOCURRENCY" {
		out = append(out, span{"  " + th.G.Dot + " trades around the clock", th.Faint})
		return out
	}
	switch q.Hours.SessionAt(v.d.now()) {
	case feed.SessionRegular:
		out = append(out, span{"  " + th.G.Open + " live", th.Up})
	case feed.SessionPre:
		out = append(out, span{"  " + th.G.Dot + " pre-market", th.Accent})
	case feed.SessionPost:
		out = append(out, span{"  " + th.G.Dot + " after hours", th.Plum})
	case feed.SessionClosed:
		out = append(out, span{"  " + th.G.Dot + " at the close", th.Faint})
	}
	return out
}

// extended is the pre-market or after-hours price, when the day's chart has
// one later than the session's last trade.
func (v *detailView) extended(sym string, q feed.Quote) []span {
	th := v.d.th
	e, ok := v.d.series[seriesKey(sym, feed.Ranges[0])]
	if !ok {
		return nil
	}
	b, ok := e.s.LastExtended()
	if !ok || q.Price == 0 {
		return nil
	}
	label, attr := "after hours", th.Plum
	if !e.s.Hours.Regular.Start.IsZero() && b.Time.Before(e.s.Hours.Regular.Start) {
		label, attr = "pre-market", th.Accent
	}
	ref := q.Price
	if label == "pre-market" && q.PrevClose > 0 && len(e.s.Bars) == 0 {
		ref = q.PrevClose
	}
	ch := b.Close - ref
	return []span{
		{label + " ", attr},
		{price(b.Close), th.Text.WithTextAttr(tv.AttrBold)},
		{"  " + th.Arrow(ch) + " " + priceAt(math.Abs(ch), decimals(b.Close)) + "  " + pct(ch/ref*100), th.Move(ch)},
	}
}

// spec is how a series should be drawn.
func (v *detailView) spec(s feed.Series) chartSpec {
	d := v.d
	spec := chartSpec{bars: s.Bars, style: d.style, cursor: d.cursor}
	if s.Range.Span == "1d" {
		spec.baseline = s.PrevClose
		p := s.Hours.Regular
		if len(s.Bars) == 0 && len(s.Extended) > 0 {
			// Before the open, the morning so far is all there is.
			spec.bars, p = s.Extended, s.Hours.Pre
		}
		// Lay the day out across the whole session, so the chart shows how
		// much of it is left, unless the bars run outside it (crypto,
		// futures, currencies trade around the clock).
		b := spec.bars
		if !p.Start.IsZero() && len(b) > 0 && !b[0].Time.Before(p.Start) && !b[len(b)-1].Time.After(p.End) {
			spec.span = p
		}
	}
	return spec
}

func (v *detailView) drawChartArea(s feed.Series, x, y, w, h, volH int) {
	d, th := v.d, v.d.th
	spec := v.spec(s)
	aw := axisWidth(spec.bars)
	chartW := w - aw
	if chartW < 8 {
		aw, chartW = 0, w
	}
	v.geom = drawChart(v, th, x, y, chartW, h, spec)
	v.chartRect = tv.NewRect(x, y, chartW, h+volH)
	if aw > 0 {
		drawAxis(v, th, x+chartW, y, aw, h, v.geom)
	}
	if volH > 0 {
		drawVolume(v, th, x, y+h, chartW, volH, v.geom)
	}
	loc := s.Hours.Location
	for col, label := range timeLabels(v.geom, s.Range, loc) {
		if col+tv.MeasureText(label) <= chartW {
			text(v, x+col, y+h+volH, label, th.Faint, chartW-col)
		}
	}
	// Mark the latest price on the axis, in the colour of the day.
	if aw > 0 && v.geom.ok && d.cursor < 0 {
		last := spec.bars[len(spec.bars)-1].Close
		r := h - 1 - int(math.Floor(rowOf(last, v.geom.lo, v.geom.hi, h)))
		if r >= 0 && r < h {
			tag := " " + priceAt(last, decimals(last)) + " "
			text(v, x+chartW, y+r, tag, th.Tag(direction(spec)), aw)
		}
	}
}

// readout is what the range did, or what the crosshair is on.
func (v *detailView) readout(s feed.Series) []span {
	d, th := v.d, v.d.th
	bars := v.spec(s).bars
	ref := bars[0].Close
	if s.PrevClose > 0 {
		ref = s.PrevClose
	}
	if d.cursor >= 0 && v.geom.ok {
		b, ok := v.geom.at(d.cursor)
		if ok {
			ch := b.close - ref
			out := []span{{stamp(b.t, s.Range, s.Hours.Location), th.Muted}, {"  ", th.Muted}}
			if d.style == styleCandles {
				p := decimals(b.close)
				out = append(out,
					span{"O ", th.Faint}, span{priceAt(b.open, p) + " ", th.Text},
					span{"H ", th.Faint}, span{priceAt(b.high, p) + " ", th.Text},
					span{"L ", th.Faint}, span{priceAt(b.low, p) + " ", th.Text},
					span{"C ", th.Faint}, span{priceAt(b.close, p), th.Strong})
			} else {
				out = append(out, span{price(b.close), th.Strong})
			}
			return append(out, span{"  " + pct(ch/ref*100), th.MoveStrong(ch)})
		}
	}
	last := bars[len(bars)-1].Close
	ch := last - ref
	words := map[string]string{
		"1d": "today", "5d": "over 5 days", "1mo": "over a month", "6mo": "over 6 months",
		"ytd": "this year", "1y": "over a year", "5y": "over 5 years", "max": "all time",
	}
	return []span{
		{pct(ch / ref * 100), th.MoveStrong(ch)},
		{" " + words[s.Range.Span], th.Muted},
		{"   " + d.style.String(), th.Faint},
	}
}

// stamp formats a bar's time as precisely as its range warrants.
func stamp(t time.Time, r feed.Range, loc *time.Location) string {
	if loc == nil {
		loc = time.Local
	}
	t = t.In(loc)
	switch {
	case r.Intraday():
		return t.Format("Mon Jan 2 · 15:04")
	case r.Interval == "1d":
		return t.Format("Mon Jan 2, 2006")
	case r.Interval == "1wk":
		return "week of " + t.Format("Jan 2, 2006")
	}
	return t.Format("Jan 2006")
}

// statRows lays out the facts under the chart, most useful first; the
// chart takes back rows from the end when height is short.
func (v *detailView) statRows(sym string, q feed.Quote, prof feed.Profile, w int) []func(y int) {
	d, th := v.d, v.d.th
	x0 := 2
	var rows []func(int)

	type cell struct {
		label string
		value []span
	}
	var cells []cell
	if one, ok := d.series[seriesKey(sym, feed.Ranges[0])]; ok && len(one.s.Bars) > 0 {
		cells = append(cells, cell{"Open", []span{{price(one.s.Bars[0].Open), th.Text}}})
	}
	if q.PrevClose > 0 {
		cells = append(cells, cell{"Prev close", []span{{price(q.PrevClose), th.Text}}})
	}
	if q.Volume > 0 {
		cells = append(cells, cell{"Volume", []span{{compact(float64(q.Volume)), th.Text}}})
	}
	if prof.MarketCap > 0 {
		cells = append(cells, cell{"Mkt cap", []span{{compact(prof.MarketCap), th.Text}}})
	}
	if prof.Target > 0 && q.Price > 0 {
		up := (prof.Target - q.Price) / q.Price * 100
		cells = append(cells, cell{"Target", []span{{price(prof.Target), th.Text}, {" " + pct(up), th.Move(up)}}})
	}
	if prof.Yield > 0 {
		cells = append(cells, cell{"Yield", []span{{fmt.Sprintf("%.2f%%", prof.Yield), th.Text}}})
	}
	cols := max(1, min(4, w/28))
	for start := 0; start < len(cells); start += cols {
		chunk := cells[start:min(start+cols, len(cells))]
		rows = append(rows, func(y int) {
			for i, c := range chunk {
				cx := x0 + i*(w/cols)
				text(v, cx, y, c.label, th.Muted, 11)
				spans(v, cx+11, y, w/cols-12, c.value...)
			}
		})
	}

	// Where the price sits in the day's range and the year's.
	bars := []func(x, y, width int){}
	if q.DayHigh > q.DayLow {
		bars = append(bars, func(x, y, width int) { v.rangeBar(x, y, width, "Day", q.DayLow, q.DayHigh, q.Price, q.Change()) })
	}
	if q.High52 > q.Low52 {
		bars = append(bars, func(x, y, width int) { v.rangeBar(x, y, width, "52 weeks", q.Low52, q.High52, q.Price, 0) })
	}
	if len(bars) == 2 && w >= 70 {
		rows = append(rows, func(y int) {
			half := (w - 4) / 2
			bars[0](x0, y, half)
			bars[1](x0+half+4, y, half)
		})
	} else {
		for _, b := range bars {
			rows = append(rows, func(y int) { b(x0, y, min(w, 60)) })
		}
	}

	if q.High52 > 0 && q.Price > 0 && q.Type != "INDEX" && q.Type != "CURRENCY" {
		rows = append(rows, func(y int) { spans(v, x0, y, w, v.doneness(q)...) })
	}
	if p, ok := d.st.Positions[sym]; ok && p.Shares != 0 {
		rows = append(rows, func(y int) { spans(v, x0, y, w, v.holdingLine(q, p, false)...) })
	}
	var alerts []string
	for _, a := range d.st.Alerts {
		if a.Symbol == sym {
			if a.Above {
				alerts = append(alerts, "rises to "+price(a.Level))
			} else {
				alerts = append(alerts, "falls to "+price(a.Level))
			}
		}
	}
	if len(alerts) > 0 {
		rows = append(rows, func(y int) {
			spans(v, x0, y, w, span{"Alerts     ", th.Muted}, span{"when it " + strings.Join(alerts, " or "), th.Accent})
		})
	}
	return rows
}

// rangeBar draws lo ━━━●━━ hi with the price's place marked.
func (v *detailView) rangeBar(x, y, width int, label string, lo, hi, at, move float64) {
	th := v.d.th
	text(v, x, y, label, th.Muted, 11)
	los, his := price(lo), price(hi)
	track := width - 11 - tv.MeasureText(los) - tv.MeasureText(his) - 2
	if track < 4 {
		spans(v, x+11, y, width-11, span{los + " – " + his, th.Text})
		return
	}
	cx := x + 11
	cx += text(v, cx, y, los, th.Text, width)
	cx++
	f := (at - lo) / (hi - lo)
	f = math.Max(0, math.Min(1, f))
	knob := int(math.Round(f * float64(track-1)))
	for i := 0; i < track; i++ {
		attr := th.Rule
		if i < knob {
			attr = th.Faint
		}
		v.SetCell(cx+i, y, th.G.Track, attr)
	}
	knobAttr := th.Strong
	if move != 0 {
		knobAttr = th.MoveStrong(move)
	}
	v.SetCell(cx+knob, y, th.G.Knob, knobAttr)
	text(v, cx+track+1, y, his, th.Text, width)
}

// The doneness of a stock is how far it has come off its 52-week high,
// told the way a steak is.
var donenessScale = []struct {
	under float64 // percent below the high
	word  string
	tone  rgb
}{
	{0.5, "raw", rgb{0xff, 0x86, 0x95}},
	{3, "rare", rgb{0xf2, 0x60, 0x70}},
	{8, "medium rare", rgb{0xea, 0x7b, 0x6c}},
	{15, "medium", rgb{0xd8, 0x92, 0x70}},
	{25, "medium well", rgb{0xbd, 0x8b, 0x66}},
	{50, "well done", rgb{0x9e, 0x76, 0x56}},
	{math.Inf(1), "cooked", rgb{0x86, 0x5f, 0x44}},
}

func donenessOf(q feed.Quote) (word string, tone rgb, off float64) {
	off = (q.High52 - q.Price) / q.High52 * 100
	if off < 0 {
		off = 0
	}
	for _, s := range donenessScale {
		if off < s.under {
			return s.word, s.tone, off
		}
	}
	last := donenessScale[len(donenessScale)-1]
	return last.word, last.tone, off
}

func (v *detailView) doneness(q feed.Quote) []span {
	th := v.d.th
	word, tone, off := donenessOf(q)
	attr := tv.MakeStyleAttr(tone.color(), tv.CDefault).WithTextAttr(tv.AttrBold)
	if th.Mono {
		attr = th.Strong
	}
	note := fmt.Sprintf(" %s %.1f%% off its 52-week high", th.G.Dot, off)
	if off < 0.5 {
		note = " " + th.G.Dot + " right at its 52-week high"
	}
	return []span{{"Doneness   ", th.Muted}, {word, attr}, {note, th.Muted}}
}

// holdingLine sums up a position: what it is worth and how it has done.
func (v *detailView) holdingLine(q feed.Quote, p store.Position, short bool) []span {
	th := v.d.th
	worth := p.Shares * q.Price
	day := p.Shares * q.Change()
	out := []span{}
	if !short {
		out = append(out, span{"Holding    ", th.Muted})
	}
	out = append(out,
		span{trimFloat(p.Shares) + " shares", th.Info},
		span{" " + th.G.Dot + " worth ", th.Muted},
		span{moneyIn(worth, q.Currency), th.Text},
		span{" " + th.G.Dot + " today ", th.Muted},
		span{signedMoneyIn(day, q.Currency), th.Move(day)},
	)
	if p.Cost > 0 && !short {
		gain := worth - p.Shares*p.Cost
		out = append(out,
			span{" " + th.G.Dot + " since bought at " + price(p.Cost) + " ", th.Muted},
			span{signedMoneyIn(gain, q.Currency) + " " + pct(gain/(p.Shares*p.Cost)*100), th.Move(gain)})
	}
	return out
}

// trimFloat prints a share count without needless decimals.
func trimFloat(f float64) string {
	s := fmt.Sprintf("%.4f", f)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	return s
}

// HandleEvent: hover the chart to read it, click a range to switch, click
// the chart to give it the keyboard.
func (v *detailView) HandleEvent(ev tv.Event) bool {
	d := v.d
	v.follow(ev)
	m, ok := tv.MouseEventData(ev)
	if !ok {
		return false
	}
	in := v.chartRect.Contains(m.Where)
	switch ev.Kind() {
	case tv.EvMouseMove:
		if in {
			d.cursor = m.Where.X - v.chartRect.Origin.X
		} else if d.zone != zoneChart {
			d.cursor = -1
		}
		v.MarkDirty()
		d.app.RequestPaint()
		return true
	case tv.EvMouseLeave:
		if d.zone != zoneChart {
			d.cursor = -1
			v.MarkDirty()
		}
		return false
	case tv.EvMouseDown:
		if v.ownRect.Contains(m.Where) {
			if d.peek != "" {
				d.startAdd()
			} else {
				d.openPosition()
			}
			d.refresh()
			return true
		}
		for i, r := range v.tabRects {
			if r.Contains(m.Where) {
				d.setRange(i)
				d.refresh()
				return true
			}
		}
		if in {
			d.zone = zoneChart
			d.cursor = m.Where.X - v.chartRect.Origin.X
			d.refresh()
			return true
		}
	}
	return false
}
