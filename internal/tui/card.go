package tui

import (
	"context"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	tv "altscreen.io/mosaic"
	"altscreen.io/mosaic/ui"

	"git.toby.sh/toby/cooked/internal/feed"
	"git.toby.sh/toby/cooked/internal/store"
)

// Cards are what sits on top: butcher paper in a crust frame, holding the
// keyboard while open. One at a time.

type cardKind int

const (
	cardNone cardKind = iota
	cardSearch
	cardReader
	cardHelp
	cardPosition
	cardAlert
	cardAbout
)

type cardView struct {
	*ui.BaseView
	hands
	d    *Desk
	kind cardKind
	sym  string

	// Search.
	query     field
	results   []feed.Match
	resultSel int
	seq       int
	searching bool
	searchErr error

	// Reader and help scroll.
	article feed.Article
	scroll  int
	maxScr  int

	// Position and alert.
	shares, cost, level field
	focus               int
	problem             string
	added               bool // the position card follows adding the stock
}

func newCardView(d *Desk) *cardView {
	v := &cardView{BaseView: ui.NewBaseView(), d: d}
	v.bind(v)
	return v
}

func numeric(r rune) bool { return unicode.IsDigit(r) || r == '.' || r == ',' }

func (d *Desk) openSearch(q string) {
	c := d.card
	c.kind = cardSearch
	c.query = field{accept: func(r rune) bool { return r != '\t' }}
	c.query.Set(q)
	c.results, c.resultSel, c.searchErr = nil, 0, nil
	if q != "" {
		c.search()
	}
}

func (d *Desk) openReader(a feed.Article) {
	d.markSeen([]feed.Article{a})
	d.read[storyKey(a)] = true
	c := d.card
	c.kind, c.article, c.scroll = cardReader, a, 0
}

func (d *Desk) openAbout() {
	c := d.card
	c.kind, c.sym, c.scroll = cardAbout, d.symbol(), 0
}

func (d *Desk) openHelp() {
	c := d.card
	c.kind, c.scroll = cardHelp, 0
}

func (d *Desk) openPosition() { d.askPosition(d.symbol(), false) }

// askPosition opens the position card for sym. added says it follows
// adding sym, so the card asks whether you own any rather than assuming.
func (d *Desk) askPosition(sym string, added bool) {
	c := d.card
	c.kind, c.sym, c.focus, c.problem, c.added = cardPosition, sym, 0, "", added
	c.shares = field{accept: numeric}
	c.cost = field{accept: numeric}
	// Only what you told cooked before is filled in: today's price as the
	// price paid would quietly make every gain read zero.
	if p, ok := d.st.Positions[c.sym]; ok {
		c.shares.Set(trimFloat(p.Shares))
		if p.Cost > 0 {
			c.cost.Set(trimFloat(p.Cost))
		}
	}
}

func (d *Desk) openAlert() {
	c := d.card
	c.kind, c.sym, c.problem = cardAlert, d.symbol(), ""
	c.level = field{accept: numeric}
	if q, ok := d.quote(c.sym); ok {
		c.level.Set(strings.ReplaceAll(priceAt(q.Price, decimals(q.Price)), ",", ""))
	}
}

func (c *cardView) close() {
	c.kind = cardNone
	c.seq++ // any search still out is no longer wanted
}

// want is the card's size for a screen of w by h.
func (c *cardView) want(w, h int) (int, int) {
	switch c.kind {
	case cardSearch:
		return min(76, w-4), min(6+max(len(c.results), 3)*2, h-2)
	case cardReader:
		cw := min(86, w-4)
		need := c.d.drawArticle(nopWriter{}, c.article, 0, 0, cw-6, 1000, true) + 5
		return cw, min(need, h-2)
	case cardHelp:
		cw := min(96, w-4)
		return cw, min(len(c.helpLines(cw-6))+5, h-2)
	case cardAbout:
		cw := min(84, w-4)
		return cw, min(len(c.aboutLines(cw-6))+5, h-2)
	case cardPosition:
		if c.added {
			return min(66, w-4), min(16, h-2)
		}
		return min(62, w-4), min(13, h-2)
	case cardAlert:
		return min(62, w-4), min(11+len(c.alertsFor()), h-2)
	}
	return 0, 0
}

// nopWriter measures without drawing.
type nopWriter struct{}

func (nopWriter) SetCell(int, int, string, tv.StyleAttr) {}

func (c *cardView) Draw() {
	d, th := c.d, c.d.th
	w, h := c.Size().X, c.Size().Y
	c.forget()
	if c.kind == cardNone || w < 8 || h < 4 {
		return
	}
	title := map[cardKind]string{
		cardSearch: "Add a stock", cardReader: "The story", cardHelp: "Keys",
		cardPosition: "Your position in " + c.sym, cardAlert: "Alert me about " + c.sym,
		cardAbout: "About " + c.sym,
	}[c.kind]
	if c.kind == cardPosition && c.added {
		title = c.sym + " is on your list"
	}
	bx, by, bw := c.frame(w, h, title)
	bh := h - by - 3
	switch c.kind {
	case cardSearch:
		c.drawSearch(bx, by, bw, bh)
	case cardReader:
		c.drawScrolled(bx, by, bw, bh, func(cw tv.TextCellWriter, height int) int {
			return d.drawArticle(cw, c.article, 0, 0, bw, height, true)
		})
	case cardHelp:
		lines := c.helpLines(bw)
		c.drawScrolled(bx, by, bw, bh, func(cw tv.TextCellWriter, height int) int {
			for i, l := range lines {
				spans(cw, 0, i, bw, l...)
			}
			return len(lines)
		})
	case cardAbout:
		lines := c.aboutLines(bw)
		c.drawScrolled(bx, by, bw, bh, func(cw tv.TextCellWriter, height int) int {
			for i, l := range lines {
				spans(cw, 0, i, bw, l...)
			}
			return len(lines)
		})
	case cardPosition:
		c.drawPosition(bx, by, bw)
	case cardAlert:
		c.drawAlert(bx, by, bw)
	}
	// The foot: what the keys do.
	var foot []span
	for _, b := range c.bindings() {
		if b.hint == "" || !b.available() {
			continue
		}
		if len(foot) > 0 {
			foot = append(foot, span{"   ", th.Card})
		}
		foot = append(foot, span{d.keyLabel(b), th.CardKey}, span{" " + b.hint, th.CardMuted})
	}
	spans(c, bx, h-2, bw, foot...)
}

// frame draws the paper, its frame and title, and returns the body.
func (c *cardView) frame(w, h int, title string) (bx, by, bw int) {
	th := c.d.th
	g := th.G
	fill(c, 0, 0, w, h, th.Card)
	for i := 1; i < w-1; i++ {
		c.SetCell(i, 0, g.H, th.CardFrame)
		c.SetCell(i, h-1, g.H, th.CardFrame)
	}
	for j := 1; j < h-1; j++ {
		c.SetCell(0, j, g.V, th.CardFrame)
		c.SetCell(w-1, j, g.V, th.CardFrame)
	}
	c.SetCell(0, 0, g.TL, th.CardFrame)
	c.SetCell(w-1, 0, g.TR, th.CardFrame)
	c.SetCell(0, h-1, g.BL, th.CardFrame)
	c.SetCell(w-1, h-1, g.BR, th.CardFrame)
	text(c, 2, 0, " "+title+" ", th.CardTitle, w-4)
	return 3, 2, w - 6
}

// offsetWriter shifts and clips drawing into a window of a card.
type offsetWriter struct {
	w         tv.TextCellWriter
	dx, dy    int
	top, rows int
}

func (o offsetWriter) SetCell(x, y int, s string, a tv.StyleAttr) {
	y -= o.top
	if y < 0 || y >= o.rows {
		return
	}
	o.w.SetCell(x+o.dx, y+o.dy, s, a)
}

// drawScrolled draws content taller than the body, scrolled, with a hint
// of how much is left.
func (c *cardView) drawScrolled(x, y, w, h int, draw func(tv.TextCellWriter, int) int) {
	th := c.d.th
	total := draw(nopWriter{}, 10000)
	c.maxScr = max(total-h, 0)
	c.scroll = max(0, min(c.scroll, c.maxScr))
	draw(offsetWriter{w: c, dx: x, dy: y, top: c.scroll, rows: h}, 10000)
	if c.maxScr > 0 {
		more := ""
		switch {
		case c.scroll == 0:
			more = th.G.Down + " more"
		case c.scroll >= c.maxScr:
			more = th.G.Up + " top"
		default:
			more = th.G.Up + th.G.Down
		}
		textRight(c, x, y+h, more, th.CardMuted, w)
	}
}

func (c *cardView) drawSearch(x, y, w, h int) {
	d, th := c.d, c.d.th
	c.query.draw(c, x, y, w, th.CardField, th.CardCaret, th.CardPlaceholder, "a ticker or a company: NVDA, Netflix, BTC-USD")
	c.typeable(tv.NewRect(x, y, w, 1))
	row := y + 2
	switch {
	case strings.TrimSpace(c.query.String()) == "":
		for i, l := range wrap("Type a ticker or a company name, then enter to add it. Next you can say how much of it you own. Stocks, funds, indices (^GSPC), crypto (BTC-USD), futures (GC=F) and currencies (EURUSD=X) all work.", w) {
			text(c, x, row+i, l, th.CardMuted, w)
		}
		return
	case c.searching && len(c.results) == 0:
		text(c, x, row, "Looking.", th.CardMuted, w)
		return
	case c.searchErr != nil && len(c.results) == 0:
		text(c, x, row, "Search failed: "+c.searchErr.Error(), th.CardDown, w)
		return
	case len(c.results) == 0:
		text(c, x, row, "Nothing by that name.", th.CardMuted, w)
		return
	}
	for i, m := range c.results {
		if row+1 >= y+h {
			break
		}
		on := i == c.resultSel
		symAttr, nameAttr, metaAttr := th.CardStrong, th.Card, th.CardMuted
		if on {
			fill(c, x-1, row, w+2, 2, th.CardSelect)
			symAttr, nameAttr, metaAttr = th.CardSelect, th.CardSelect.WithTextAttr(0), th.CardSelect.WithTextAttr(0)
		}
		text(c, x, row, m.Symbol, symAttr, 12)
		meta := strings.Join(nonEmpty(m.Type, m.Exchange), " "+th.G.Dot+" ")
		if d.watching(m.Symbol) {
			meta = "on your list " + th.G.Dot + " " + meta
		}
		textRight(c, x, row, meta, metaAttr, w)
		text(c, x, row+1, fitWords(m.Name, w), nameAttr, w)
		c.clickable(tv.NewRect(x-1, row, w+2, 2))
		row += 2
	}
}

func nonEmpty(ss ...string) []string {
	var out []string
	for _, s := range ss {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

// search asks Yahoo about the query, once typing pauses.
func (c *cardView) search() {
	d := c.d
	q := strings.TrimSpace(c.query.String())
	c.seq++
	seq := c.seq
	if q == "" {
		c.results, c.searching = nil, false
		return
	}
	c.searching = true
	run := func() {
		ctx, cancel := context.WithTimeout(d.ctx, 10*time.Second)
		defer cancel()
		ms, _, err := d.feed.Search(ctx, q, 8, 0)
		d.post(func() {
			if seq != c.seq {
				return
			}
			c.searching, c.searchErr = false, err
			c.results = withTyped(ms, q)
			c.resultSel = min(c.resultSel, max(len(c.results)-1, 0))
			d.refresh()
		})
	}
	if d.app == nil {
		run()
		return
	}
	go func() {
		time.Sleep(180 * time.Millisecond)
		stale := make(chan bool, 1)
		d.post(func() { stale <- seq != c.seq })
		select {
		case s := <-stale:
			if s {
				return
			}
		case <-d.ctx.Done():
			return
		}
		run()
	}()
}

// withTyped adds the query itself as a symbol when it looks like one and
// search did not offer it, so anything Yahoo can quote can be added.
func withTyped(ms []feed.Match, q string) []feed.Match {
	sym := strings.ToUpper(q)
	if len(sym) > 12 || strings.ContainsFunc(sym, func(r rune) bool {
		return !(unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("^=-.", r))
	}) {
		return ms
	}
	for _, m := range ms {
		if m.Symbol == sym {
			return ms
		}
	}
	return append(ms, feed.Match{Symbol: sym, Name: "Add " + sym + " as typed", Type: "as typed"})
}

func (c *cardView) drawPosition(x, y, w int) {
	th := c.d.th
	if c.added {
		for _, l := range flow([]span{
			{"Do you own any? ", th.CardStrong},
			{"Enter your shares to track what they're worth and how you've done, or leave it blank to just watch.", th.CardMuted},
		}, w) {
			spans(c, x, y, w, l...)
			y++
		}
		y++
	}
	labels := []string{"Shares", "Paid per share"}
	hints := []string{"e.g. 10", "optional"}
	fields := []*field{&c.shares, &c.cost}
	for i, f := range fields {
		la := th.CardMuted
		if c.focus == i {
			la = th.CardStrong
		}
		text(c, x, y+i*2, labels[i], la, 16)
		caret := th.CardField
		if c.focus == i {
			caret = th.CardCaret
		}
		f.draw(c, x+17, y+i*2, min(w-17, 24), th.CardField, caret, th.CardPlaceholder, hints[i])
		c.typeable(tv.NewRect(x+17, y+i*2, min(w-17, 24), 1))
	}
	row := y + 5
	if c.problem != "" {
		text(c, x, row, c.problem, th.CardDown, w)
		return
	}
	shares, _ := parseNumber(c.shares.String())
	cost, _ := parseNumber(c.cost.String())
	if q, ok := c.d.quote(c.sym); ok && shares > 0 {
		worth := shares * q.Price
		parts := []span{{"Worth " + moneyIn(worth, q.Currency) + " now", th.Card}}
		if cost > 0 {
			gain := worth - shares*cost
			parts = append(parts, span{", ", th.Card}, span{signedMoneyIn(gain, q.Currency) + " " + pct(gain/(shares*cost)*100), th.CardMove(gain)}, span{" since you bought", th.Card})
		}
		for i, l := range flow(parts, w) {
			spans(c, x, row+i, w, l...)
		}
		return
	}
	if _, held := c.d.st.Positions[c.sym]; held {
		text(c, x, row, "Clear the shares to forget the position.", th.CardMuted, w)
	}
}

func (c *cardView) alertsFor() []store.Alert {
	var out []store.Alert
	for _, a := range c.d.st.Alerts {
		if a.Symbol == c.sym {
			out = append(out, a)
		}
	}
	return out
}

func (c *cardView) drawAlert(x, y, w int) {
	th := c.d.th
	text(c, x, y, "Price", th.CardStrong, 16)
	c.level.draw(c, x+17, y, min(w-17, 24), th.CardField, th.CardCaret, th.CardPlaceholder, "")
	row := y + 2
	level, err := parseNumber(c.level.String())
	q, ok := c.d.quote(c.sym)
	switch {
	case c.problem != "":
		text(c, x, row, c.problem, th.CardDown, w)
	case err == nil && ok && level > 0:
		dir, attr := "rises to", th.CardUp
		if level < q.Price {
			dir, attr = "falls to", th.CardDown
		}
		away := (level - q.Price) / q.Price * 100
		spans(c, x, row, w,
			span{"When " + c.sym + " ", th.Card}, span{dir + " " + price(level), attr},
			span{" (" + pct(away) + " from " + price(q.Price) + ")", th.CardMuted})
	default:
		text(c, x, row, "Type the price to watch for.", th.CardMuted, w)
	}
	row += 2
	as := c.alertsFor()
	if len(as) == 0 {
		text(c, x, row, "No alerts set for "+c.sym+" yet. Each fires once.", th.CardMuted, w)
		return
	}
	text(c, x, row, "Set already (x clears them):", th.CardMuted, w)
	for i, a := range as {
		dir := "falls to"
		if a.Above {
			dir = "rises to"
		}
		text(c, x+2, row+1+i, dir+" "+price(a.Level), th.Card, w-2)
	}
}

// parseNumber reads what someone typed as a number: commas are thousands.
func parseNumber(s string) (float64, error) {
	s = strings.ReplaceAll(strings.TrimSpace(s), ",", "")
	if s == "" {
		return 0, nil
	}
	return strconv.ParseFloat(s, 64)
}

// helpLines lays out every key, by where it works.
func (c *cardView) helpLines(w int) [][]span {
	d, th := c.d, c.d.th
	sections := []struct {
		name string
		bs   []binding
	}{
		{"The watchlist", d.watchBindings()},
		{"The chart (tab to it)", d.chartBindings()},
		{"The news (tab to it)", d.newsBindings()},
		{"The market (m)", d.marketBindings()},
		{"The wire (n)", d.wireBindings()},
		{"Anywhere", d.globalBindings()},
	}
	keyW := 12
	var out [][]span
	out = append(out, flow([]span{{"cooked tracks the market and its news from free sources: Yahoo Finance, Nasdaq, CNBC, MarketWatch, the Wall Street Journal and the Federal Reserve. Quotes may be delayed.", th.CardMuted}}, w)...)
	for _, sec := range sections {
		out = append(out, nil, []span{{sec.name, th.CardTitle}})
		seen := map[string]bool{}
		for _, b := range sec.bs {
			if b.title == "" || seen[b.title] {
				continue
			}
			seen[b.title] = true
			keys := b.show
			if keys == "" {
				var ks []string
				for _, k := range b.keys {
					ks = append(ks, d.prettyKey(k))
				}
				keys = strings.Join(ks, " ")
			}
			for i, l := range flow([]span{{b.title, th.Card}}, w-keyW) {
				k := ""
				if i == 0 {
					k = keys
				}
				pad := strings.Repeat(" ", max(keyW-tv.MeasureText(k), 1))
				out = append(out, append([]span{{k + pad, th.CardKey}}, l...))
			}
		}
		if sec.name == "Anywhere" {
			out = append(out, []span{{"1-8" + strings.Repeat(" ", keyW-3), th.CardKey}, {"Chart range: " + rangeLabels(), th.Card}})
		}
	}
	out = append(out, nil)
	out = append(out, flow([]span{
		{"Doneness", th.CardStrong},
		{" is how far a stock sits below its 52-week high, told the way a steak is: raw at the high, then rare, medium rare, medium, medium well, well done, and past half off, cooked.", th.CardMuted},
	}, w)...)
	return out
}

// aboutLines sets out what is known about the company behind a symbol.
func (c *cardView) aboutLines(w int) [][]span {
	d, th := c.d, c.d.th
	q, _ := d.quote(c.sym)
	pe := d.profiles[c.sym]
	p := pe.p
	name := p.Name
	if name == "" {
		name = q.Label()
	}
	var out [][]span
	out = append(out, flow([]span{{name, th.CardStrong}}, w)...)
	where := nonEmpty(p.Sector, p.Industry, p.Region)
	if len(where) == 0 {
		where = nonEmpty(q.Type, q.Exchange, q.Currency)
	}
	if len(where) > 0 {
		out = append(out, flow([]span{{strings.Join(where, "  "+th.G.Dot+"  "), th.CardMuted}}, w)...)
	}
	if p.Website != "" {
		out = append(out, flow([]span{{p.Website, th.CardMuted.WithTextAttr(tv.AttrUnderline)}}, w)...)
	}
	out = append(out, nil)
	switch {
	case p.Description != "":
		out = append(out, flow([]span{{p.Description, th.Card}}, w)...)
	case pe.fetched.IsZero() && q.Type == "EQUITY":
		out = append(out, []span{{"Asking Nasdaq about it.", th.CardMuted}})
	default:
		out = append(out, flow([]span{{"Nasdaq has no profile for " + c.sym + "; it covers US-listed companies.", th.CardMuted}}, w)...)
	}
	var facts [][2]string
	add := func(k, v string) {
		if v != "" {
			facts = append(facts, [2]string{k, v})
		}
	}
	if p.MarketCap > 0 {
		add("Market cap", "$"+compact(p.MarketCap))
	}
	if p.Target > 0 && q.Price > 0 {
		add("Analyst target", price(p.Target)+" ("+pct((p.Target-q.Price)/q.Price*100)+")")
	}
	if p.Dividend > 0 {
		add("Dividend", priceAt(p.Dividend, 2)+" a year, yielding "+priceAt(p.Yield, 2)+"%")
	}
	add("Ex-dividend", p.ExDividend)
	add("Paid", p.PayDate)
	if q.High52 > 0 {
		add("52 weeks", price(q.Low52)+" to "+price(q.High52))
	}
	add("Trades on", q.Exchange)
	if len(facts) > 0 {
		out = append(out, nil)
		for _, f := range facts {
			for i, l := range flow([]span{{f[1], th.Card}}, w-16) {
				k := ""
				if i == 0 {
					k = f[0]
				}
				out = append(out, append([]span{{k + strings.Repeat(" ", 16-tv.MeasureText(k)), th.CardMuted}}, l...))
			}
		}
	}
	return out
}

func rangeLabels() string {
	var ls []string
	for _, r := range feed.Ranges {
		ls = append(ls, r.Label)
	}
	return strings.Join(ls, " ")
}

// bindings are the card's keys.
func (c *cardView) bindings() []binding {
	d := c.d
	closeB := binding{keys: []string{"esc"}, hint: "close", run: c.close}
	switch c.kind {
	case cardSearch:
		has := func() bool { return len(c.results) > 0 }
		return []binding{
			{keys: []string{"enter"}, hint: "add", run: func() {
				m := c.results[c.resultSel]
				c.close()
				d.screen = screenDesk
				d.add(m.Symbol)
				d.askPosition(m.Symbol, true)
			}, ok: has},
			{keys: []string{"tab"}, hint: "just look", run: func() {
				m := c.results[c.resultSel]
				c.close()
				d.peekAt(m.Symbol)
			}, ok: has},
			{keys: []string{"up", "ctrl+p"}, show: "↑↓", hint: "pick", run: func() { c.resultSel = max(c.resultSel-1, 0) }, ok: has},
			{keys: []string{"down", "ctrl+n"}, run: func() { c.resultSel = min(c.resultSel+1, len(c.results)-1) }, ok: has},
			closeB,
		}
	case cardReader:
		return []binding{
			{keys: []string{"o"}, hint: "open in browser", run: func() { d.openURL(c.article.Link) }, ok: func() bool { return c.article.Link != "" }},
			{keys: []string{"y"}, hint: "copy link", run: func() { d.copy(c.article.Link, "Copied the link.") }, ok: func() bool { return c.article.Link != "" }},
			{keys: []string{"up", "k"}, run: func() { c.scroll-- }},
			{keys: []string{"down", "j", "space"}, run: func() { c.scroll++ }},
			{keys: []string{"enter", "q"}, run: c.close},
			closeB,
		}
	case cardAbout:
		site := func() string {
			if p := d.profiles[c.sym].p; p.Website != "" {
				return p.Website
			}
			return feed.QuoteURL(c.sym)
		}
		return []binding{
			{keys: []string{"o"}, hint: "open website", run: func() { d.openURL(site()) }},
			{keys: []string{"up", "k"}, run: func() { c.scroll-- }},
			{keys: []string{"down", "j", "space"}, run: func() { c.scroll++ }},
			{keys: []string{"i", "q", "enter"}, run: c.close},
			closeB,
		}
	case cardHelp:
		return []binding{
			{keys: []string{"up", "k"}, run: func() { c.scroll-- }},
			{keys: []string{"down", "j", "space"}, run: func() { c.scroll++ }},
			{keys: []string{"?", "q", "enter"}, run: c.close},
			closeB,
		}
	case cardPosition:
		save := "save"
		if _, held := d.st.Positions[c.sym]; !held && strings.TrimSpace(c.shares.String()) == "" {
			save = "done"
			if c.added {
				save = "just watch it"
			}
		}
		esc := closeB
		if c.added {
			esc.hint = "skip"
		}
		return []binding{
			{keys: []string{"enter"}, hint: save, run: c.savePosition},
			{keys: []string{"tab", "down", "up", "shift+tab"}, show: "tab", hint: "next field", run: func() { c.focus = 1 - c.focus }},
			esc,
		}
	case cardAlert:
		return []binding{
			{keys: []string{"enter"}, hint: "set", run: c.saveAlert},
			{keys: []string{"x"}, hint: "clear all", run: c.clearAlerts, ok: func() bool { return len(c.alertsFor()) > 0 }},
			closeB,
		}
	}
	return []binding{closeB}
}

// key handles a key while a card is open: its bindings first, then typing.
func (c *cardView) key(name string, k tv.KeyEvent) {
	d := c.d
	if name == "ctrl+c" {
		d.quit()
		return
	}
	var f *field
	switch c.kind {
	case cardSearch:
		f = &c.query
	case cardPosition:
		f = &c.shares
		if c.focus == 1 {
			f = &c.cost
		}
	case cardAlert:
		f = &c.level
	}
	// In a field, printable keys type; only the card's own keys bind.
	if f != nil && name != "esc" && name != "enter" && name != "tab" && name != "shift+tab" &&
		name != "up" && name != "down" && name != "ctrl+p" && name != "ctrl+n" && !(name == "x" && c.kind == cardAlert && f.String() == "") {
		if f.key(name, k) {
			c.problem = ""
			if c.kind == cardSearch {
				c.resultSel = 0
				c.search()
			}
		}
		return
	}
	d.dispatch(c.bindings(), name)
}

func (c *cardView) paste(s string) {
	switch c.kind {
	case cardSearch:
		c.query.Insert(s)
		c.search()
	case cardPosition:
		if c.focus == 0 {
			c.shares.Insert(s)
		} else {
			c.cost.Insert(s)
		}
	case cardAlert:
		c.level.Insert(s)
	}
}

func (c *cardView) savePosition() {
	d := c.d
	shares, err1 := parseNumber(c.shares.String())
	cost, err2 := parseNumber(c.cost.String())
	if err1 != nil || err2 != nil || math.IsNaN(shares) || math.IsNaN(cost) || cost < 0 {
		c.problem = "Those don't read as numbers."
		return
	}
	_, held := d.st.Positions[c.sym]
	switch {
	case shares == 0 && held:
		delete(d.st.Positions, c.sym)
		d.say("Forgot your " + c.sym + " position.")
	case shares == 0:
		// Nothing owned: watching is enough.
	default:
		d.st.Positions[c.sym] = store.Position{Shares: shares, Cost: cost}
		d.say("Noted " + trimFloat(shares) + " " + c.sym + ".")
	}
	if !d.watching(c.sym) {
		d.add(c.sym)
	}
	d.save()
	c.close()
}

func (c *cardView) saveAlert() {
	d := c.d
	level, err := parseNumber(c.level.String())
	if err != nil || level <= 0 {
		c.problem = "Type a price above zero."
		return
	}
	q, ok := d.quote(c.sym)
	if !ok {
		c.problem = "No price for " + c.sym + " yet to compare with."
		return
	}
	above := level > q.Price
	d.st.Alerts = slices.DeleteFunc(d.st.Alerts, func(a store.Alert) bool { return a.Symbol == c.sym && a.Above == above })
	d.st.Alerts = append(d.st.Alerts, store.Alert{Symbol: c.sym, Above: above, Level: level})
	d.save()
	dir := "falls to"
	if above {
		dir = "rises to"
	}
	d.say("I'll tell you when " + c.sym + " " + dir + " " + price(level) + ".")
	c.close()
}

func (c *cardView) clearAlerts() {
	d := c.d
	d.st.Alerts = slices.DeleteFunc(d.st.Alerts, func(a store.Alert) bool { return a.Symbol == c.sym })
	d.save()
	d.say("Cleared the alerts on " + c.sym + ".")
	c.close()
}

// HandleEvent: the wheel scrolls a long card; clicking a result picks it.
func (c *cardView) HandleEvent(ev tv.Event) bool {
	c.follow(ev)
	m, ok := tv.MouseEventData(ev)
	if !ok {
		return false
	}
	switch ev.Kind() {
	case tv.EvMouseWheel:
		if m.Wheel&tv.MwUp != 0 {
			c.scroll--
		} else if m.Wheel&tv.MwDown != 0 {
			c.scroll++
		}
		c.d.refresh()
		return true
	case tv.EvMouseDown:
		if c.kind == cardSearch && m.Where.Y >= 4 {
			i := (m.Where.Y - 4) / 2
			if i < len(c.results) {
				if i == c.resultSel {
					c.d.dispatch(c.bindings(), "enter")
				}
				c.resultSel = i
				c.d.refresh()
			}
		}
		return true
	}
	return true
}
