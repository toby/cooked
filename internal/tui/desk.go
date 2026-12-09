package tui

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	tv "altscreen.io/mosaic"
	"altscreen.io/mosaic/ui"

	"git.toby.sh/toby/cooked/internal/feed"
	"git.toby.sh/toby/cooked/internal/store"
)

// cooked has three screens. The desk is home: your watchlist on the left,
// and on the right the selected symbol's price, chart and facts over its
// news. The market screen is the whole market at a glance: sector heat,
// indices, the day's movers, what is trending, who reports, and the
// market's news. The wire is the news to read: every headline about
// everything you watch, or the market's own.

type screen int

const (
	screenDesk screen = iota
	screenMarket
	screenWire
)

var screenNames = []string{"Desk", "Market", "Wire"}

// wireTab is which of the wire's two sections is showing.
type wireTab int

const (
	wireYours  wireTab = iota // headlines on what you watch
	wireMarket                // the market's own news
)

var wireTabNames = [...]string{"Your stocks", "The market"}

// zone is where the keyboard is on the desk.
type zone int

const (
	zoneWatch zone = iota
	zoneChart
	zoneNews
)

// narrowWidth is the width below which the desk shows one column at a time.
const narrowWidth = 100

// tape is the strip of markets along the top.
var tape = []struct{ symbol, label string }{
	{"^GSPC", "S&P 500"},
	{"^IXIC", "Nasdaq"},
	{"^DJI", "Dow"},
	{"^RUT", "Russell"},
	{"^VIX", "VIX"},
	{"^TNX", "10Y"},
	{"CL=F", "Oil"},
	{"GC=F", "Gold"},
	{"BTC-USD", "Bitcoin"},
	{"EURUSD=X", "EUR/USD"},
}

// sectors are the SPDR sector funds the stove heats up.
var sectors = []struct{ symbol, label string }{
	{"XLK", "Technology"},
	{"XLC", "Communications"},
	{"XLY", "Discretionary"},
	{"XLP", "Staples"},
	{"XLV", "Health Care"},
	{"XLF", "Financials"},
	{"XLI", "Industrials"},
	{"XLE", "Energy"},
	{"XLB", "Materials"},
	{"XLU", "Utilities"},
	{"XLRE", "Real Estate"},
}

// flash is a price that just ticked, fading out.
type flash struct {
	up bool
	at time.Time
}

const flashFor = 1200 * time.Millisecond

type newsEntry struct {
	arts    []feed.Article
	fetched time.Time
	err     error
}

type profileEntry struct {
	p       feed.Profile
	fetched time.Time
	err     error
}

type seriesEntry struct {
	s       feed.Series
	fetched time.Time
	err     error
}

// Desk owns every bit of state the screens show, and every view. All of it
// is touched on the UI thread only; fetches run elsewhere and hand their
// results back through app.Queue.
type Desk struct {
	app   *ui.Application
	th    *Theme
	feed  *feed.Client
	store *store.Store
	st    store.State
	now   func() time.Time
	ctx   context.Context

	root     *ui.Group
	header   *headerView
	watch    *watchView
	detail   *detailView
	newsPane *newsView
	market   *marketView
	wire     *wireView
	footer   *footerView
	card     *cardView

	screen     screen
	zone       zone
	narrow     bool
	showDetail bool // narrow desk: the detail column instead of the list
	sel, top   int  // watchlist selection and scroll
	peek       string
	selAt      time.Time // when the selection last moved, to settle fetches
	rangeIdx   int
	style      chartStyle
	sort       sortMode
	cursor     int // chart crosshair column, or -1
	newsSel    int
	undo       *undoRemove
	saveErr    string
	quitting   bool

	quotes   map[string]feed.Quote
	seen     map[string]bool // stories looked at, by storyKey
	read     map[string]bool // stories opened, by storyKey
	flashes  map[string]flash
	series   map[string]seriesEntry
	news     map[string]newsEntry
	profiles map[string]profileEntry
	mkt      marketState
	wireTab  wireTab
	wireSel  [2]int // each section keeps its own place

	lastQuotes  time.Time
	quotesAgain bool // something changed while quotes were out
	quoteErr    error
	inflight    map[string]bool
	animating   bool

	status     string
	statusWarn bool
	statusAt   time.Time
}

type undoRemove struct {
	symbol string
	index  int
	pos    *store.Position
}

// NewDesk builds the desk and its views. It fetches nothing yet.
func NewDesk(app *ui.Application, th *Theme, client *feed.Client, st *store.Store, state store.State, now func() time.Time) *Desk {
	d := &Desk{
		app: app, th: th, feed: client, store: st, st: state, now: now,
		ctx:      context.Background(),
		cursor:   -1,
		quotes:   map[string]feed.Quote{},
		flashes:  map[string]flash{},
		series:   map[string]seriesEntry{},
		news:     map[string]newsEntry{},
		profiles: map[string]profileEntry{},
		seen:     map[string]bool{},
		read:     map[string]bool{},
		inflight: map[string]bool{},
	}
	if d.st.Positions == nil {
		d.st.Positions = map[string]store.Position{}
	}
	for i, r := range feed.Ranges {
		if r.Label == state.Range {
			d.rangeIdx = i
		}
	}
	d.style = parseStyle(state.Chart)
	d.sort = parseSort(state.Sort)
	if state.Wire == "market" {
		d.wireTab = wireMarket
	}

	d.header = newHeaderView(d)
	d.watch = newWatchView(d)
	d.detail = newDetailView(d)
	d.newsPane = newNewsView(d)
	d.market = newMarketView(d)
	d.wire = newWireView(d)
	d.footer = newFooterView(d)
	d.card = newCardView(d)
	d.root = ui.NewGroup(ui.WithLayout(deskLayout{d}))
	for _, v := range []ui.View{d.header, d.watch, d.detail, d.newsPane, d.market, d.wire, d.footer, d.card} {
		d.root.Add(v)
	}
	return d
}

// Root is the view to hand the application.
func (d *Desk) Root() ui.View { return d.root }

// deskLayout places every view for the current screen and width.
type deskLayout struct{ d *Desk }

func (l deskLayout) Layout(bounds tv.Rect, _ []ui.View) {
	d := l.d
	w, h := bounds.Width(), bounds.Height()
	d.narrow = w < narrowWidth
	none := tv.NewRect(0, 0, 0, 0)
	place := func(v ui.View, r tv.Rect) {
		v.SetBounds(r)
		if r.Width() > 0 && r.Height() > 0 {
			v.Show()
		} else {
			v.Hide()
		}
	}
	for _, v := range []ui.View{d.watch, d.detail, d.newsPane, d.market, d.wire} {
		place(v, none)
	}
	if h < 3 {
		place(d.header, none)
		place(d.footer, none)
		place(d.card, none)
		return
	}
	place(d.header, tv.NewRect(0, 0, w, 2))
	place(d.footer, tv.NewRect(0, h-1, w, 1))
	top, bh := 2, h-3

	switch d.screen {
	case screenMarket:
		place(d.market, tv.NewRect(0, top, w, bh))
	case screenWire:
		place(d.wire, tv.NewRect(0, top, w, bh))
	default:
		ww := min(max(w*3/10, 36), 48)
		rx, rw := ww, w-ww
		if d.narrow {
			if !d.showDetail {
				place(d.watch, tv.NewRect(0, top, w, bh))
				break
			}
			rx, rw = 0, w
		} else {
			place(d.watch, tv.NewRect(0, top, ww, bh))
		}
		newsH := 0
		switch {
		case bh >= 34:
			newsH = bh * 3 / 10
		case bh >= 22:
			newsH = 7
		}
		place(d.detail, tv.NewRect(rx, top, rw, bh-newsH))
		if newsH > 0 {
			place(d.newsPane, tv.NewRect(rx, top+bh-newsH, rw, newsH))
		}
	}

	if d.card.kind == cardNone {
		place(d.card, none)
		return
	}
	cw, ch := d.card.want(w, bh)
	place(d.card, tv.NewRect((w-cw)/2, top+max((bh-ch)/3, 0), cw, ch))
}

// refresh relays out and repaints everything.
func (d *Desk) refresh() {
	if d.root == nil {
		return
	}
	d.root.InvalidateLayout()
	d.root.MarkDirtyTree()
	if d.app != nil {
		d.app.RequestPaint()
	}
}

// say puts a message in the footer for a while.
func (d *Desk) say(msg string) {
	d.status, d.statusWarn, d.statusAt = msg, false, d.now()
	d.footer.MarkDirty()
}

// warn is say for something that went wrong.
func (d *Desk) warn(msg string) {
	d.status, d.statusWarn, d.statusAt = msg, true, d.now()
	d.footer.MarkDirty()
}

// sortMode is the order the watchlist is shown in.
type sortMode int

const (
	sortMine sortMode = iota
	sortGainers
	sortLosers
	sortName
)

var sortNames = []string{"your order", "gainers first", "losers first", "A to Z"}

func parseSort(s string) sortMode {
	for i, n := range sortNames {
		if n == s {
			return sortMode(i)
		}
	}
	return sortMine
}

// list is the watchlist in the order it is shown. The selection indexes it.
func (d *Desk) list() []string {
	if d.sort == sortMine {
		return d.st.Watchlist
	}
	out := slices.Clone(d.st.Watchlist)
	move := func(s string) (float64, bool) {
		q, ok := d.quotes[s]
		return q.ChangePct(), ok && q.PrevClose > 0
	}
	slices.SortStableFunc(out, func(a, b string) int {
		if d.sort == sortName {
			return strings.Compare(a, b)
		}
		pa, oka := move(a)
		pb, okb := move(b)
		switch {
		case oka != okb: // the unquoted sink to the bottom
			if oka {
				return -1
			}
			return 1
		case d.sort == sortGainers:
			return cmp.Compare(pb, pa)
		}
		return cmp.Compare(pa, pb)
	})
	return out
}

// resel puts the selection back on sym after the list's order changed.
func (d *Desk) resel(sym string) {
	if i := slices.Index(d.list(), sym); i >= 0 {
		d.sel = i
	}
}

// cycleSort shows the watchlist in the next order.
func (d *Desk) cycleSort() {
	sym := d.symbol()
	d.sort = (d.sort + 1) % sortMode(len(sortNames))
	d.st.Sort = sortNames[d.sort]
	if d.peek == "" {
		d.resel(sym)
	}
	d.save()
	d.say("Sorted: " + sortNames[d.sort] + ".")
}

// symbol is the symbol the desk is showing.
func (d *Desk) symbol() string {
	if d.peek != "" {
		return d.peek
	}
	l := d.list()
	if d.sel >= 0 && d.sel < len(l) {
		return l[d.sel]
	}
	return ""
}

// rng is the chart range in use.
func (d *Desk) rng() feed.Range { return feed.Ranges[d.rangeIdx] }

func seriesKey(sym string, r feed.Range) string { return sym + "|" + r.Label }

// currentSeries is the selected symbol's chart in the current range.
func (d *Desk) currentSeries() (seriesEntry, bool) {
	e, ok := d.series[seriesKey(d.symbol(), d.rng())]
	return e, ok
}

// quote is the best quote known for sym: the spark one, else what a chart
// said.
func (d *Desk) quote(sym string) (feed.Quote, bool) {
	if q, ok := d.quotes[sym]; ok {
		return q, true
	}
	for _, r := range feed.Ranges {
		if e, ok := d.series[seriesKey(sym, r)]; ok && e.s.Quote.Price != 0 {
			return e.s.Quote, true
		}
	}
	return feed.Quote{}, false
}

// watching reports whether sym is on the watchlist.
func (d *Desk) watching(sym string) bool { return slices.Contains(d.st.Watchlist, sym) }

// select moves the watchlist selection, leaving any peek.
func (d *Desk) selectIndex(i int) {
	n := len(d.st.Watchlist)
	if n == 0 {
		d.sel = 0
		return
	}
	i = max(0, min(i, n-1))
	if i != d.sel || d.peek != "" {
		d.leave(d.symbol())
		d.sel = i
		d.peek = ""
		d.selAt = d.now()
		d.cursor = -1
		d.newsSel = 0
	}
}

// peekAt shows sym on the desk without adding it, or selects it if it is
// on the list already.
func (d *Desk) peekAt(sym string) {
	sym = strings.ToUpper(sym)
	if i := slices.Index(d.list(), sym); i >= 0 {
		d.selectIndex(i)
		d.peek = ""
	} else {
		d.leave(d.symbol())
		d.peek = sym
		d.selAt = d.now()
		d.cursor = -1
		d.newsSel = 0
	}
	d.screen = screenDesk
	d.showDetail = true
	d.ensure(true)
}

// add puts sym on the watchlist after the selection and selects it.
func (d *Desk) add(sym string) {
	sym = strings.ToUpper(strings.TrimSpace(sym))
	if sym == "" {
		return
	}
	if i := slices.Index(d.list(), sym); i >= 0 {
		d.selectIndex(i)
		d.say(sym + " is already on your list.")
		return
	}
	at := len(d.st.Watchlist)
	if i := slices.Index(d.st.Watchlist, d.symbol()); d.peek == "" && i >= 0 {
		at = i + 1
	}
	d.st.Watchlist = slices.Insert(d.st.Watchlist, at, sym)
	d.peek = ""
	d.resel(sym)
	d.selAt = d.now()
	d.cursor = -1
	d.save()
	d.say("Added " + sym + ".")
	d.fetchQuotes()
	d.ensure(true)
}

// remove takes the selection off the watchlist, remembering how to undo it.
func (d *Desk) remove() {
	if d.peek != "" || len(d.st.Watchlist) == 0 {
		return
	}
	sym := d.symbol()
	at := slices.Index(d.st.Watchlist, sym)
	if at < 0 {
		return
	}
	u := &undoRemove{symbol: sym, index: at}
	if p, ok := d.st.Positions[sym]; ok {
		u.pos = &p
		delete(d.st.Positions, sym)
	}
	d.undo = u
	d.st.Watchlist = slices.Delete(d.st.Watchlist, at, at+1)
	d.selectIndex(min(d.sel, len(d.st.Watchlist)-1))
	d.selAt = d.now()
	d.save()
	d.say("Removed " + sym + ". u puts it back.")
}

// restore undoes the last removal.
func (d *Desk) restore() {
	u := d.undo
	if u == nil {
		return
	}
	d.undo = nil
	if d.watching(u.symbol) {
		return
	}
	at := min(u.index, len(d.st.Watchlist))
	d.st.Watchlist = slices.Insert(d.st.Watchlist, at, u.symbol)
	if u.pos != nil {
		d.st.Positions[u.symbol] = *u.pos
	}
	d.resel(u.symbol)
	d.peek = ""
	d.save()
	d.say("Put " + u.symbol + " back.")
}

// move shifts the selection up or down the list.
func (d *Desk) move(by int) {
	if d.peek != "" {
		return
	}
	if d.sort != sortMine {
		d.say("Moving works in your own order: s to get back to it.")
		return
	}
	j := d.sel + by
	if j < 0 || j >= len(d.st.Watchlist) {
		return
	}
	d.st.Watchlist[d.sel], d.st.Watchlist[j] = d.st.Watchlist[j], d.st.Watchlist[d.sel]
	d.sel = j
	d.save()
}

// setRange switches the chart range.
func (d *Desk) setRange(i int) {
	i = max(0, min(i, len(feed.Ranges)-1))
	if i == d.rangeIdx {
		return
	}
	d.rangeIdx = i
	d.cursor = -1
	d.st.Range = feed.Ranges[i].Label
	d.save()
	d.ensure(true)
}

// cycleStyle moves to the next chart style.
func (d *Desk) cycleStyle() {
	d.style = (d.style + 1) % chartStyle(len(styleNames))
	d.st.Chart = d.style.String()
	d.save()
	d.say("Chart: " + d.style.String() + ".")
}

// save writes the state, keeping quiet unless it fails.
func (d *Desk) save() {
	if d.store == nil {
		return
	}
	if err := d.store.Save(d.st); err != nil {
		d.saveErr = err.Error()
		d.warn("Couldn't save: " + err.Error())
		return
	}
	d.saveErr = ""
}

// marketHours is the trading day of the main market on screen: the S&P's,
// else whatever quote has hours.
func (d *Desk) marketHours() (feed.Hours, bool) {
	if q, ok := d.quotes["^GSPC"]; ok && !q.Hours.Regular.Start.IsZero() {
		return q.Hours, true
	}
	for _, q := range d.quotes {
		if !q.Hours.Regular.Start.IsZero() && q.Type == "EQUITY" {
			return q.Hours, true
		}
	}
	return feed.Hours{}, false
}

// session is where the main market is right now.
func (d *Desk) session() feed.Session {
	h, ok := d.marketHours()
	if !ok {
		return feed.SessionUnknown
	}
	return h.SessionAt(d.now())
}

// flashFade is how much of sym's flash is left, 0..1, and which way it went.
func (d *Desk) flashFade(sym string) (float64, bool) {
	f, ok := d.flashes[sym]
	if !ok {
		return 0, false
	}
	left := 1 - float64(d.now().Sub(f.at))/float64(flashFor)
	if left <= 0 {
		return 0, f.up
	}
	return left, f.up
}

// holdings totals the positions you have quotes for.
type holdings struct {
	value, day, cost float64
	costValue        float64 // what the positions with a known cost are worth
	count            int
	currency         string
	others           int // positions in other currencies, not in the sums
}

// holdings totals what you hold in the currency most of it is in; holdings
// in other currencies are counted, not added, since adding dollars to
// euros would be wrong.
func (d *Desk) holdings() holdings {
	by := map[string]*holdings{}
	for sym, p := range d.st.Positions {
		q, ok := d.quote(sym)
		if !ok || p.Shares == 0 || q.Price == 0 {
			continue
		}
		cur := q.Currency
		if cur == "" {
			cur = "USD"
		}
		h := by[cur]
		if h == nil {
			h = &holdings{currency: cur}
			by[cur] = h
		}
		h.count++
		h.value += p.Shares * q.Price
		h.day += p.Shares * q.Change()
		if p.Cost > 0 {
			// All-time gains only add up where the price paid is known.
			h.cost += p.Shares * p.Cost
			h.costValue += p.Shares * q.Price
		}
	}
	var best holdings
	total := 0
	for _, h := range by {
		total += h.count
		if h.count > best.count || (h.count == best.count && (h.currency == "USD" || (best.currency != "USD" && h.currency < best.currency))) {
			best = *h
		}
	}
	best.others = total - best.count
	return best
}

// farewell is what cooked prints on the way out, so the day's tally
// survives the alternate screen.
func (d *Desk) farewell() string {
	up, down := 0, 0
	var sum float64
	n := 0
	for _, sym := range d.st.Watchlist {
		q, ok := d.quotes[sym]
		if !ok || q.PrevClose == 0 {
			continue
		}
		n++
		sum += q.ChangePct()
		switch {
		case q.Change() > 0:
			up++
		case q.Change() < 0:
			down++
		}
	}
	if n == 0 {
		return ""
	}
	avg := sum / float64(n)
	mood := "simmering"
	switch {
	case avg >= 2:
		mood = "on fire"
	case avg >= 0.5:
		mood = "cooking"
	case avg <= -2:
		mood = "cooked"
	case avg <= -0.5:
		mood = "burning"
	}
	line := "Your watchlist is " + mood + ": " + pct(avg) + " on average, " +
		plural(up, "up") + ", " + plural(down, "down") + "."
	if h := d.holdings(); h.count > 0 {
		line += " Holdings " + moneyIn(h.value, h.currency) + ", " + signedMoneyIn(h.day, h.currency) + " today."
	}
	return line
}

func plural(n int, what string) string {
	return strconv.Itoa(n) + " " + what
}
