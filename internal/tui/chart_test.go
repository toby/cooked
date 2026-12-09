package tui

import (
	"math"
	"strings"
	"testing"
	"time"

	tv "altscreen.io/mosaic"

	"git.toby.sh/toby/cooked/internal/feed"
)

// grid is a cell canvas for tests.
type grid struct {
	w, h  int
	cells []string
	attrs []tv.StyleAttr
}

func newGrid(w, h int) *grid {
	g := &grid{w: w, h: h, cells: make([]string, w*h), attrs: make([]tv.StyleAttr, w*h)}
	for i := range g.cells {
		g.cells[i] = " "
	}
	return g
}

func (g *grid) SetCell(x, y int, s string, a tv.StyleAttr) {
	if x < 0 || y < 0 || x >= g.w || y >= g.h {
		return
	}
	g.cells[y*g.w+x] = s
	g.attrs[y*g.w+x] = a
}

func (g *grid) String() string {
	var b strings.Builder
	for y := 0; y < g.h; y++ {
		b.WriteString(strings.Join(g.cells[y*g.w:(y+1)*g.w], ""))
		b.WriteByte('\n')
	}
	return b.String()
}

func (g *grid) row(y int) string { return strings.Join(g.cells[y*g.w:(y+1)*g.w], "") }

func wave(n int) []feed.Bar {
	t0 := time.Date(2026, 12, 9, 14, 30, 0, 0, time.UTC)
	bars := make([]feed.Bar, n)
	for i := range bars {
		v := 100 + 10*math.Sin(float64(i)/float64(n)*2*math.Pi)
		bars[i] = feed.Bar{Time: t0.Add(time.Duration(i) * 5 * time.Minute), Open: v - 0.5, High: v + 1, Low: v - 1, Close: v, Volume: int64(1000 + i*10)}
	}
	return bars
}

func TestAreaWashesUnderTheLine(t *testing.T) {
	th := NewTheme(false, false)
	g := newGrid(40, 10)
	drawChart(g, th, 0, 0, 40, 10, chartSpec{bars: wave(80), cursor: -1})
	washed := 0
	for i, c := range g.cells {
		if c == " " && g.attrs[i].Back != 0 && g.attrs[i].Back != tv.CDefault {
			washed++
		}
	}
	if washed < 40 {
		t.Fatalf("only %d washed cells under the line\n%s", washed, g)
	}
	// Nothing above the line is washed: the top row is clear at the
	// trough, three quarters across.
	if a := g.attrs[0*40+30]; a.Back != 0 && a.Back != tv.CDefault {
		t.Fatalf("washed above the line")
	}
}

func TestBarsChartShape(t *testing.T) {
	th := NewTheme(false, false)
	g := newGrid(40, 10)
	geom := drawChart(g, th, 0, 0, 40, 10, chartSpec{bars: wave(80), cursor: -1, style: styleBars})
	if !geom.ok || len(geom.buckets) != 40 {
		t.Fatalf("geom %+v", geom.ok)
	}
	// A sine starts mid-height, peaks a quarter in and troughs three
	// quarters in: the peak column must stand taller than the trough's.
	height := func(c int) int {
		n := 0
		for y := 0; y < 10; y++ {
			if g.cells[y*40+c] != " " && g.cells[y*40+c] != th.G.Grid {
				n++
			}
		}
		return n
	}
	if height(10) <= height(30) {
		t.Fatalf("peak %d not above trough %d\n%s", height(10), height(30), g)
	}
	// Every column has something: the area reaches the floor everywhere.
	for c := 0; c < 40; c++ {
		if g.cells[9*40+c] == " " {
			t.Fatalf("column %d does not reach the floor\n%s", c, g)
		}
	}
}

func TestSessionSpanLeavesTheFutureEmpty(t *testing.T) {
	th := NewTheme(false, false)
	bars := wave(20) // 100 minutes of a 390-minute session
	start := bars[0].Time
	spec := chartSpec{bars: bars, span: feed.Period{Start: start, End: start.Add(390 * time.Minute)}, cursor: -1}
	spec.style = styleBars
	g := newGrid(78, 8)
	geom := drawChart(g, th, 0, 0, 78, 8, spec)
	last := geom.lastCol()
	if last < 15 || last > 25 {
		t.Fatalf("100 of 390 minutes should end about a quarter across 78 columns, ended at %d", last)
	}
	if g.cells[7*78+70] != " " {
		t.Fatalf("the rest of the session should be empty\n%s", g)
	}
}

func TestLineChartIsBraille(t *testing.T) {
	th := NewTheme(false, false)
	g := newGrid(30, 6)
	drawChart(g, th, 0, 0, 30, 6, chartSpec{bars: wave(100), style: styleLine, baseline: 100, cursor: -1})
	dots := 0
	for _, c := range g.cells {
		if r := []rune(c)[0]; r >= 0x2800 && r <= 0x28ff {
			dots++
		}
	}
	if dots < 30 {
		t.Fatalf("only %d braille cells\n%s", dots, g)
	}
	// Above the baseline is basil and below is chili.
	sawUp, sawDown := false, false
	for i, c := range g.cells {
		if r := []rune(c)[0]; r >= 0x2801 && r <= 0x28ff {
			switch g.attrs[i] {
			case th.Line(true):
				sawUp = true
			case th.Line(false):
				sawDown = true
			}
		}
	}
	if !sawUp || !sawDown {
		t.Fatalf("up %v down %v\n%s", sawUp, sawDown, g)
	}
}

func TestCandles(t *testing.T) {
	th := NewTheme(false, false)
	g := newGrid(40, 12)
	geom := drawChart(g, th, 0, 0, 40, 12, chartSpec{bars: wave(15), style: styleCandles, cursor: -1})
	if !geom.ok {
		t.Fatal("no geometry")
	}
	sticks := 0
	for c := 0; c < 40; c++ {
		col := ""
		for y := 0; y < 12; y++ {
			col += g.cells[y*40+c]
		}
		if strings.ContainsAny(col, "┃╻╹╽╿") {
			sticks++
		}
	}
	if sticks != 15 {
		t.Fatalf("drew %d candles for 15 bars\n%s", sticks, g)
	}
}

func TestChartSurvivesOddInput(t *testing.T) {
	th := NewTheme(false, false)
	flat := []feed.Bar{{Time: time.Now(), Open: 5, High: 5, Low: 5, Close: 5}}
	for _, s := range []chartStyle{styleArea, styleLine, styleBars, styleCandles} {
		for _, bars := range [][]feed.Bar{nil, flat, wave(1), wave(500)} {
			for _, size := range [][2]int{{1, 1}, {2, 2}, {3, 9}, {120, 3}} {
				g := newGrid(size[0], size[1])
				drawChart(g, th, 0, 0, size[0], size[1], chartSpec{bars: bars, style: s, cursor: 1})
			}
		}
	}
}

func TestTicks(t *testing.T) {
	ts := ticks(350.71, 354.2, 3)
	if len(ts) < 2 {
		t.Fatalf("ticks %v", ts)
	}
	for _, v := range ts {
		if v < 350.71 || v > 354.2 {
			t.Fatalf("tick %v out of range", v)
		}
	}
	if s := niceStep(0.37); s != 0.5 {
		t.Fatalf("niceStep(0.37) = %v", s)
	}
}

func TestTimeLabels(t *testing.T) {
	ny, _ := time.LoadLocation("America/New_York")
	bars := wave(78)
	th := NewTheme(false, false)
	g := newGrid(78, 6)
	geom := drawChart(g, th, 0, 0, 78, 6, chartSpec{bars: bars, cursor: -1})
	labels := timeLabels(geom, feed.Ranges[0], ny)
	if len(labels) < 3 {
		t.Fatalf("labels %v", labels)
	}
	for c, l := range labels {
		if !strings.HasSuffix(l, ":00") || c < 2 {
			t.Fatalf("label %q at %d", l, c)
		}
	}
}
