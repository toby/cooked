package tui

import (
	"math"
	"time"

	tv "altscreen.io/mosaic"

	"git.toby.sh/toby/cooked/internal/feed"
)

// Charts are drawn from cells, not pixels, so each style picks the glyphs
// that give it the most resolution where it matters:
//
//	area     the braille line over a faint wash of its colour, filled
//	         down to the floor, or on a day toward the previous close
//	line     braille, two columns and four rows of dots a cell, coloured
//	         above and below the previous close
//	bars     one column per cell, eighth blocks for eight steps a row,
//	         a bright crest over a body that fades into the background
//	candles  one candle per column at half-row resolution, with the
//	         heavy and light box-drawing halves for bodies and wicks

type chartStyle int

const (
	styleArea chartStyle = iota
	styleLine
	styleBars
	styleCandles
)

var styleNames = []string{"area", "line", "bars", "candles"}

func (s chartStyle) String() string { return styleNames[s] }

func parseStyle(s string) chartStyle {
	for i, n := range styleNames {
		if n == s {
			return chartStyle(i)
		}
	}
	return styleArea
}

// bucket is the bars that fall in one column (or half-column, for braille).
type bucket struct {
	ok                     bool // holds a real bar, not an interpolation
	has                    bool // holds a value at all
	open, high, low, close float64
	vol                    int64
	t                      time.Time
	bar                    int // index of the bucket's last bar
}

// chartSpec is what to draw.
type chartSpec struct {
	bars     []feed.Bar
	baseline float64 // the previous close, drawn as a dashed line; 0 for none
	// span, when set, lays bars out by time across it rather than evenly by
	// index: a 1D chart covers the whole session, filled up to now.
	span  feed.Period
	style chartStyle
	// cursor is the column the crosshair stands in, or -1.
	cursor int
	// bare leaves out the gridlines, for sparklines.
	bare bool
	// tone fixes the colour: 1 basil, -1 chili, 0 decided by the bars.
	tone int
}

// chartGeom is what a drawn chart can tell the view about itself.
type chartGeom struct {
	buckets []bucket // one per column
	lo, hi  float64
	ok      bool
}

// at finds the bucket under column x, or the nearest real one.
func (g chartGeom) at(x int) (bucket, bool) {
	if len(g.buckets) == 0 {
		return bucket{}, false
	}
	x = max(0, min(x, len(g.buckets)-1))
	for d := 0; d < len(g.buckets); d++ {
		for _, i := range []int{x - d, x + d} {
			if i >= 0 && i < len(g.buckets) && g.buckets[i].ok {
				return g.buckets[i], true
			}
		}
	}
	return bucket{}, false
}

// lastCol is the rightmost column with data.
func (g chartGeom) lastCol() int {
	for i := len(g.buckets) - 1; i >= 0; i-- {
		if g.buckets[i].ok {
			return i
		}
	}
	return -1
}

// place says where bar i falls, from 0 to 1 across the chart.
func (s chartSpec) place(i int) float64 {
	n := len(s.bars)
	if !s.span.Start.IsZero() && s.span.End.After(s.span.Start) {
		d := s.span.End.Sub(s.span.Start)
		return float64(s.bars[i].Time.Sub(s.span.Start)) / float64(d)
	}
	if n <= 1 {
		return 0
	}
	return float64(i) / float64(n-1)
}

// sample buckets bars into n columns. Dense data aggregates; sparse data is
// spread out, and with fill the gaps between real points are interpolated
// so a line stays continuous.
func (s chartSpec) sample(n int, interpolate bool) []bucket {
	out := make([]bucket, n)
	if n <= 0 || len(s.bars) == 0 {
		return out
	}
	for i, b := range s.bars {
		p := s.place(i)
		if p < 0 || p > 1.0001 {
			continue
		}
		c := int(math.Round(p * float64(n-1)))
		c = max(0, min(c, n-1))
		k := &out[c]
		if !k.ok {
			*k = bucket{ok: true, has: true, open: b.Open, high: b.High, low: b.Low, close: b.Close, vol: b.Volume, t: b.Time, bar: i}
			continue
		}
		k.high = math.Max(k.high, b.High)
		k.low = math.Min(k.low, b.Low)
		k.close = b.Close
		k.vol += b.Volume
		k.t = b.Time
		k.bar = i
	}
	if !interpolate {
		return out
	}
	prev := -1
	for i := range out {
		if !out[i].ok {
			continue
		}
		if prev >= 0 && i-prev > 1 {
			a, b := out[prev].close, out[i].close
			for j := prev + 1; j < i; j++ {
				t := float64(j-prev) / float64(i-prev)
				v := a + (b-a)*t
				out[j] = bucket{has: true, open: v, high: v, low: v, close: v, t: out[prev].t, bar: out[prev].bar}
			}
		}
		prev = i
	}
	return out
}

// bounds is the value range to draw, padded so nothing touches an edge,
// and stretched to keep the baseline in view.
func bounds(bs []bucket, baseline float64, wicks bool) (lo, hi float64, ok bool) {
	lo, hi = math.Inf(1), math.Inf(-1)
	for _, b := range bs {
		if !b.has {
			continue
		}
		l, h := b.close, b.close
		if wicks {
			l, h = b.low, b.high
		}
		lo, hi = math.Min(lo, l), math.Max(hi, h)
	}
	if math.IsInf(lo, 1) {
		return 0, 0, false
	}
	if baseline > 0 {
		// Only stretch for a baseline that is near: a previous close far
		// outside the day would squash the day into a sliver.
		span := math.Max(hi-lo, hi*0.002)
		if baseline >= lo-span && baseline <= hi+span {
			lo, hi = math.Min(lo, baseline), math.Max(hi, baseline)
		}
	}
	if hi-lo < math.Abs(hi)*1e-6 || hi == lo {
		pad := math.Max(math.Abs(hi)*0.001, 0.01)
		lo, hi = lo-pad, hi+pad
	}
	pad := (hi - lo) * 0.08
	return lo - pad, hi + pad, true
}

var eighths = []string{" ", "▁", "▂", "▃", "▄", "▅", "▆", "▇", "█"}

// drawChart draws spec into the rectangle and returns its geometry.
func drawChart(w tv.TextCellWriter, th *Theme, x, y, width, height int, spec chartSpec) chartGeom {
	if width < 2 || height < 1 || (height < 2 && !spec.bare) || len(spec.bars) == 0 {
		return chartGeom{}
	}
	switch spec.style {
	case styleLine:
		return drawLine(w, th, x, y, width, height, spec, false)
	case styleBars:
		return drawBars(w, th, x, y, width, height, spec)
	case styleCandles:
		return drawCandles(w, th, x, y, width, height, spec)
	}
	return drawLine(w, th, x, y, width, height, spec, true)
}

// direction is whether the chart as a whole went up: against the baseline
// when there is one, else first bar to last.
func direction(spec chartSpec) bool {
	if spec.tone != 0 {
		return spec.tone > 0
	}
	last := spec.bars[len(spec.bars)-1].Close
	if spec.baseline > 0 {
		return last >= spec.baseline
	}
	return last >= spec.bars[0].Close
}

// rowOf maps a value to a fractional row from the bottom, 0..height.
func rowOf(v, lo, hi float64, height int) float64 {
	return (v - lo) / (hi - lo) * float64(height)
}

func drawGuides(w tv.TextCellWriter, th *Theme, x, y, width, height int, lo, hi float64, spec chartSpec, filled func(cx, cy int) bool, under func(cx, cy int) (tv.Color, bool)) {
	baseline, cursor := spec.baseline, spec.cursor
	set := func(cx, cy int, g string, a tv.StyleAttr) {
		if under != nil {
			if c, ok := under(cx, cy); ok {
				a.Back = c
			}
		}
		w.SetCell(x+cx, y+cy, g, a)
	}
	// Gridlines at the axis ticks, in soot, only where nothing is drawn.
	for _, t := range ticks(lo, hi, max(2, height/3)) {
		if spec.bare {
			break
		}
		r := height - 1 - int(math.Floor(rowOf(t, lo, hi, height)))
		if r < 0 || r >= height {
			continue
		}
		for cx := 0; cx < width; cx += 2 {
			if !filled(cx, r) {
				set(cx, r, th.G.Grid, th.Rule)
			}
		}
	}
	if baseline > lo && baseline < hi {
		r := height - 1 - int(math.Floor(rowOf(baseline, lo, hi, height)))
		if r >= 0 && r < height {
			for cx := 0; cx < width; cx++ {
				if !filled(cx, r) {
					set(cx, r, th.G.Dash, th.Faint)
				}
			}
		}
	}
	if cursor >= 0 && cursor < width {
		for r := 0; r < height; r++ {
			if !filled(cursor, r) {
				set(cursor, r, th.G.VRule, th.Accent.WithTextAttr(tv.AttrDim))
			}
		}
	}
}

func drawBars(w tv.TextCellWriter, th *Theme, x, y, width, height int, spec chartSpec) chartGeom {
	bs := spec.sample(width, true)
	lo, hi, ok := bounds(bs, spec.baseline, false)
	if !ok {
		return chartGeom{}
	}
	up := direction(spec)
	// level[c] is the column's height in eighths of a row.
	level := make([]int, width)
	for c, b := range bs {
		if b.has {
			level[c] = max(1, int(math.Round(rowOf(b.close, lo, hi, height)*8)))
		}
	}
	filled := func(cx, cy int) bool {
		return level[cx] > 0 && (height-1-cy)*8 < level[cx]
	}
	drawGuides(w, th, x, y, width, height, lo, hi, spec, filled, nil)
	crest := th.Line(up)
	if spec.bare {
		crest = th.Shade(up, 0.3) // a sparkline whispers
	}
	for c := 0; c < width; c++ {
		e := level[c]
		if e <= 0 {
			continue
		}
		top := (e - 1) / 8 // the row, from the bottom, holding the crest
		for r := 0; r <= top && r < height; r++ {
			row := y + height - 1 - r
			if r < top {
				// The body fades with depth, anchored to the chart box so
				// every column shares one gradient.
				fromTop := float64(height-1-r) / float64(max(height-1, 1))
				w.SetCell(x+c, row, "█", th.Shade(up, 0.34+0.6*fromTop))
				continue
			}
			part := e - top*8
			g := eighths[max(1, min(part, 8))]
			if c == spec.cursor {
				w.SetCell(x+c, row, g, th.AccentStrong)
				continue
			}
			w.SetCell(x+c, row, g, crest)
		}
	}
	return chartGeom{buckets: bs, lo: lo, hi: hi, ok: true}
}

// Braille dot bits, by column (0, 1) and row (0..3) within a cell.
var brailleBits = [2][4]rune{
	{0x01, 0x02, 0x04, 0x40},
	{0x08, 0x10, 0x20, 0x80},
}

func drawLine(w tv.TextCellWriter, th *Theme, x, y, width, height int, spec chartSpec, wash bool) chartGeom {
	sub := spec.sample(width*2, true)
	lo, hi, ok := bounds(sub, spec.baseline, false)
	if !ok {
		return chartGeom{}
	}
	dots := make([]rune, width*height)
	above := make([]int, width*height) // votes: dots above the baseline minus below
	rows := height * 4
	dotRow := func(v float64) int {
		r := rows - 1 - int(math.Floor(rowOf(v, lo, hi, rows)))
		return max(0, min(r, rows-1))
	}
	// The line's highest and lowest dot in each column, for the wash.
	topDot, lowDot := make([]int, width), make([]int, width)
	for i := range topDot {
		topDot[i], lowDot[i] = -1, -1
	}
	set := func(sx, sy int, v float64) {
		cx, cy := sx/2, sy/4
		if cx < 0 || cx >= width || cy < 0 || cy >= height {
			return
		}
		dots[cy*width+cx] |= brailleBits[sx%2][sy%4]
		if topDot[cx] < 0 || sy < topDot[cx] {
			topDot[cx] = sy
		}
		lowDot[cx] = max(lowDot[cx], sy)
		if spec.baseline > 0 {
			if v >= spec.baseline {
				above[cy*width+cx]++
			} else {
				above[cy*width+cx]--
			}
		}
	}
	prev := -1
	for sx, b := range sub {
		if !b.has {
			prev = -1
			continue
		}
		r := dotRow(b.close)
		if prev < 0 {
			set(sx, r, b.close)
		} else {
			// Join to the previous point with a vertical run, so steep
			// moves stay connected.
			a, z := prev, r
			if a > z {
				a, z = z, a
			}
			for yy := a; yy <= z; yy++ {
				set(sx, yy, b.close)
			}
		}
		prev = r
	}
	filled := func(cx, cy int) bool { return dots[cy*width+cx] != 0 }
	up := direction(spec)

	// The wash: cells between the line and the floor, or on a day between
	// the line and the previous close, tinted with the line's colour and
	// fading the further they are from it.
	var under func(cx, cy int) (tv.Color, bool)
	if wash && !th.Mono {
		baseDot := -1
		if spec.baseline > lo && spec.baseline < hi {
			// Meet the dashed line where drawGuides puts it: mid-cell.
			r := height - 1 - int(math.Floor(rowOf(spec.baseline, lo, hi, height)))
			baseDot = max(0, min(r, height-1))*4 + 2
		}
		under = func(cx, cy int) (tv.Color, bool) {
			if topDot[cx] < 0 {
				return 0, false
			}
			line := (topDot[cx] + lowDot[cx]) / 2
			from, to, hue := lowDot[cx], rows-1, up
			if baseDot >= 0 {
				if line <= baseDot {
					from, to, hue = line, baseDot, true
				} else {
					from, to, hue = baseDot, line, false
				}
			}
			cellTop, cellLow := cy*4, cy*4+3
			if cellLow < from || cellTop > to || to <= from {
				return 0, false
			}
			// Strongest against the line, fading toward the far edge.
			mid := float64(cellTop+cellLow) / 2
			dist := math.Abs(mid-float64(line)) / math.Max(float64(to-from), 4)
			alpha := 0.24 - 0.19*math.Min(dist, 1)
			if cellTop <= line && line <= cellLow {
				alpha *= 0.6 // the line's own cell is only partly under it
			}
			return th.Wash(hue, alpha), true
		}
		for cy := 0; cy < height; cy++ {
			for cx := 0; cx < width; cx++ {
				if c, ok := under(cx, cy); ok && dots[cy*width+cx] == 0 {
					w.SetCell(x+cx, y+cy, " ", tv.MakeStyleAttr(tv.CDefault, c))
				}
			}
		}
	}
	drawGuides(w, th, x, y, width, height, lo, hi, spec, filled, under)
	for cy := 0; cy < height; cy++ {
		for cx := 0; cx < width; cx++ {
			d := dots[cy*width+cx]
			if d == 0 {
				continue
			}
			attr := th.Line(up)
			if spec.baseline > 0 && spec.tone == 0 {
				attr = th.Line(above[cy*width+cx] >= 0)
			}
			if cx == spec.cursor {
				attr = th.AccentStrong
			}
			if under != nil {
				if c, ok := under(cx, cy); ok {
					attr.Back = c
				}
			}
			w.SetCell(x+cx, y+cy, string(0x2800+d), attr)
		}
	}
	// The geometry speaks in whole cells: keep the right half of each.
	cells := make([]bucket, width)
	for cx := range cells {
		r, l := sub[cx*2+1], sub[cx*2]
		switch {
		case r.ok:
			cells[cx] = r
		case l.ok:
			cells[cx] = l
		default:
			cells[cx] = r
			cells[cx].ok = false
		}
	}
	return chartGeom{buckets: cells, lo: lo, hi: hi, ok: true}
}

// candle glyphs by what fills the top and bottom halves of a cell:
// 0 nothing, 1 wick, 2 body.
var candleGlyphs = [3][3]string{
	{" ", "╷", "╻"},
	{"╵", "│", "╽"},
	{"╹", "╿", "┃"},
}

func drawCandles(w tv.TextCellWriter, th *Theme, x, y, width, height int, spec chartSpec) chartGeom {
	// Leave a gap between candles when there is room, so they read as
	// separate sticks rather than a wall.
	n := width
	gap := len(spec.bars)*2 <= width
	if gap {
		n = (width + 1) / 2
	}
	bs := spec.sample(n, false)
	lo, hi, ok := bounds(bs, spec.baseline, true)
	if !ok {
		return chartGeom{}
	}
	half := height * 2
	halfOf := func(v float64) int { // half-rows from the bottom
		return int(math.Floor(rowOf(v, lo, hi, half)))
	}
	cols := make([]bucket, width)
	occupied := make(map[[2]int]bool)
	type stick struct {
		col            int
		bodyLo, bodyHi int
		wickLo, wickHi int
		up             bool
	}
	var sticks []stick
	for i, b := range bs {
		if !b.ok {
			continue
		}
		col := i
		if gap {
			col = i * 2
		}
		if col >= width {
			continue
		}
		cols[col] = b
		if gap && col+1 < width {
			cols[col+1] = b
		}
		s := stick{col: col, up: b.close >= b.open,
			bodyLo: halfOf(math.Min(b.open, b.close)), bodyHi: halfOf(math.Max(b.open, b.close)),
			wickLo: halfOf(b.low), wickHi: halfOf(b.high)}
		for hr := s.wickLo; hr <= s.wickHi; hr++ {
			occupied[[2]int{col, height - 1 - hr/2}] = true
		}
		sticks = append(sticks, s)
	}
	drawGuides(w, th, x, y, width, height, lo, hi, spec,
		func(cx, cy int) bool { return occupied[[2]int{cx, cy}] }, nil)
	for _, s := range sticks {
		attr := th.Line(s.up)
		if s.col == spec.cursor || (gap && s.col+1 == spec.cursor) {
			attr = th.AccentStrong
		}
		what := func(hr int) int {
			switch {
			case hr >= s.bodyLo && hr <= s.bodyHi:
				return 2
			case hr >= s.wickLo && hr <= s.wickHi:
				return 1
			}
			return 0
		}
		for r := 0; r < height; r++ {
			bottomHalf := (height - 1 - r) * 2
			top, bot := what(bottomHalf+1), what(bottomHalf)
			if top == 0 && bot == 0 {
				continue
			}
			w.SetCell(x+s.col, y+r, candleGlyphs[top][bot], attr)
		}
	}
	return chartGeom{buckets: cols, lo: lo, hi: hi, ok: true}
}

// drawVolume draws volume as eighth-block bars along the chart's columns.
func drawVolume(w tv.TextCellWriter, th *Theme, x, y, width, height int, g chartGeom) {
	var peak int64
	for _, b := range g.buckets {
		if b.ok && b.vol > peak {
			peak = b.vol
		}
	}
	if peak == 0 || height <= 0 {
		return
	}
	for c, b := range g.buckets {
		if !b.ok || b.vol == 0 || c >= width {
			continue
		}
		e := max(1, int(math.Round(float64(b.vol)/float64(peak)*float64(height*8))))
		attr := th.Volume(b.close >= b.open)
		for r := 0; r < height && e > 0; r++ {
			w.SetCell(x+c, y+height-1-r, eighths[min(e, 8)], attr)
			e -= 8
		}
	}
}

// ticks are round values between lo and hi, about n of them.
func ticks(lo, hi float64, n int) []float64 {
	if hi <= lo || n < 1 {
		return nil
	}
	step := niceStep((hi - lo) / float64(n))
	var out []float64
	for v := math.Ceil(lo/step) * step; v <= hi; v += step {
		out = append(out, v)
	}
	return out
}

// niceStep rounds a raw step up to 1, 2, 2.5 or 5 times a power of ten.
func niceStep(raw float64) float64 {
	if raw <= 0 {
		return 1
	}
	p := math.Pow(10, math.Floor(math.Log10(raw)))
	for _, m := range []float64{1, 2, 2.5, 5, 10} {
		if raw <= m*p {
			return m * p
		}
	}
	return 10 * p
}

// tickPlaces is how many decimals tick labels need for a step to show.
func tickPlaces(step float64) int {
	switch {
	case step >= 1:
		return 0
	case step >= 0.1:
		return 1
	case step >= 0.01:
		return 2
	case step >= 0.001:
		return 3
	}
	return 4
}

// drawAxis labels the ticks down the right-hand side of a chart.
func drawAxis(w tv.TextCellWriter, th *Theme, x, y, width, height int, g chartGeom) {
	if !g.ok {
		return
	}
	ts := ticks(g.lo, g.hi, max(2, height/3))
	if len(ts) == 0 {
		return
	}
	step := ts[0]
	if len(ts) > 1 {
		step = ts[1] - ts[0]
	}
	places := tickPlaces(step)
	for _, t := range ts {
		r := height - 1 - int(math.Floor(rowOf(t, g.lo, g.hi, height)))
		if r < 0 || r >= height {
			continue
		}
		text(w, x+1, y+r, priceAt(t, places), th.Muted, width-1)
	}
}

// axisWidth is how wide the price axis must be for a chart of these bars.
func axisWidth(bars []feed.Bar) int {
	peak := 0.0
	for _, b := range bars {
		peak = math.Max(peak, b.High)
	}
	return tv.MeasureText(priceAt(peak, 2)) + 2
}

// timeLabels lays out labels under the chart where the period turns over:
// hours on a day, days on a week, months, then years.
func timeLabels(g chartGeom, r feed.Range, loc *time.Location) map[int]string {
	if loc == nil {
		loc = time.Local
	}
	key := func(t time.Time) (int, string) {
		t = t.In(loc)
		switch r.Span {
		case "1d":
			return t.Hour(), t.Format("15:04")[:2] + ":00"
		case "5d", "1mo":
			if r.Span == "5d" {
				return t.YearDay(), t.Format("Mon 2")
			}
			_, wk := t.ISOWeek()
			return wk, t.Format("Jan 2")
		case "6mo", "ytd", "1y":
			return int(t.Month()), t.Format("Jan")
		}
		return t.Year(), t.Format("2006")
	}
	out := map[int]string{}
	last, have := 0, false
	nextFree := 0
	for c, b := range g.buckets {
		if !b.ok {
			continue
		}
		k, label := key(b.t)
		if have && k == last {
			continue
		}
		first := !have
		last, have = k, true
		if first && c < 2 {
			continue // the chart's very start is not a turn
		}
		if c < nextFree {
			continue
		}
		out[c] = label
		nextFree = c + tv.MeasureText(label) + 2
	}
	return out
}
