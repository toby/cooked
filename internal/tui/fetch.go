package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"git.toby.sh/toby/cooked/internal/feed"
	"git.toby.sh/toby/cooked/internal/store"
)

// How fresh each thing is kept. Quotes move fastest and cost least: one
// call covers twenty symbols.
const (
	quotesOpen    = 15 * time.Second
	quotesClosed  = 60 * time.Second
	chartLive     = 60 * time.Second
	chartDaily    = 15 * time.Minute
	chartLong     = time.Hour
	newsEvery     = 5 * time.Minute
	profileEvery  = 12 * time.Hour
	moversEvery   = 90 * time.Second
	trendingEvery = 5 * time.Minute
	earningsEvery = 30 * time.Minute
	storiesEvery  = 3 * time.Minute
	retryAfter    = 30 * time.Second
	settle        = 220 * time.Millisecond // a selection must rest this long before it fetches
)

type marketState struct {
	gainers, losers, actives []feed.Mover
	trending                 []string
	earnings                 []feed.Earning
	earningsDay              time.Time
	stories                  []feed.Article // the market's own news
	storiesIn                time.Time      // when the last of it arrived

	moversAt, trendingAt, earningsAt, storiesAt time.Time
	moversErr, storiesErr                       error

	col, row int // selection: columns 0-2 are movers, 3 the stories
}

// post runs f on the UI thread.
func (d *Desk) post(f func()) {
	if d.app == nil {
		f()
		return
	}
	d.app.Queue(f)
}

// job runs fetch off the UI thread, unless one by the same name is already
// out, and applies what it returns on the UI thread.
func (d *Desk) job(name string, fetch func(ctx context.Context) func()) {
	if d.inflight[name] {
		return
	}
	d.inflight[name] = true
	d.footer.MarkDirty()
	run := func() {
		ctx, cancel := context.WithTimeout(d.ctx, 25*time.Second)
		defer cancel()
		apply := fetch(ctx)
		d.post(func() {
			delete(d.inflight, name)
			if apply != nil && d.ctx.Err() == nil {
				apply()
			}
			d.refresh()
		})
	}
	if d.app == nil {
		run()
		return
	}
	go run()
}

// busy reports whether anything is being fetched.
func (d *Desk) busy() bool { return len(d.inflight) > 0 }

// active reports whether quotes are moving somewhere worth watching closely:
// the main market is trading, or the list holds something that never shuts.
func (d *Desk) active() bool {
	switch d.session() {
	case feed.SessionPre, feed.SessionRegular, feed.SessionPost:
		return true
	}
	for _, s := range d.st.Watchlist {
		if q, ok := d.quotes[s]; ok && q.Type == "CRYPTOCURRENCY" {
			return true
		}
	}
	return false
}

// ensure starts whatever fetches are due. force skips the wait for a
// moving selection to settle.
func (d *Desk) ensure(force bool) {
	now := d.now()
	every := quotesClosed
	if d.active() {
		every = quotesOpen
	}
	if now.Sub(d.lastQuotes) >= every {
		d.fetchQuotes()
	}
	sym := d.symbol()
	if sym != "" && (force || now.Sub(d.selAt) >= settle) {
		// The day's series is always wanted: it carries the open and the
		// extended-hours price whatever range the chart shows.
		for _, r := range []feed.Range{d.rng(), feed.Ranges[0]} {
			if e, ok := d.series[seriesKey(sym, r)]; !ok || now.Sub(e.fetched) >= d.seriesTTL(r, e) {
				d.fetchSeries(sym, r)
			}
		}
		if e, ok := d.news[sym]; !ok || now.Sub(e.fetched) >= ttlOr(newsEvery, e.err) {
			d.fetchNews(sym)
		}
		if q, ok := d.quote(sym); ok && q.Type == "EQUITY" {
			if e, ok := d.profiles[sym]; !ok || now.Sub(e.fetched) >= ttlOr(profileEvery, e.err) {
				d.fetchProfile(sym)
			}
		}
	}
	switch d.screen {
	case screenMarket:
		d.fetchMarket()
		d.fetchMarketNews()
	case screenWire:
		d.fetchWire()
		d.fetchMarketNews()
	}
}

func ttlOr(ttl time.Duration, err error) time.Duration {
	if err != nil {
		return retryAfter
	}
	return ttl
}

func (d *Desk) seriesTTL(r feed.Range, e seriesEntry) time.Duration {
	if e.err != nil {
		return retryAfter
	}
	switch {
	case r.Intraday() && d.active():
		return chartLive
	case r.Interval == "1d":
		return chartDaily
	case r.Intraday():
		return chartDaily
	}
	return chartLong
}

// quoteSymbols is everything one quotes call covers: the list, the tape,
// the stove, and whatever is being peeked at.
func (d *Desk) quoteSymbols() []string {
	syms := append([]string(nil), d.st.Watchlist...)
	if d.peek != "" {
		syms = append(syms, d.peek)
	}
	for _, t := range tape {
		syms = append(syms, t.symbol)
	}
	for _, s := range sectors {
		syms = append(syms, s.symbol)
	}
	if d.screen == screenMarket {
		syms = append(syms, d.mkt.trending...)
	}
	// An alert watches its symbol whether or not the list does.
	for _, a := range d.st.Alerts {
		syms = append(syms, a.Symbol)
	}
	return store.Normalize(syms)
}

func (d *Desk) fetchQuotes() {
	if d.inflight["quotes"] {
		// One is already out, perhaps without what was just added: ask
		// again as soon as it lands.
		d.quotesAgain = true
		return
	}
	syms := d.quoteSymbols()
	d.lastQuotes = d.now() // even on failure: the next try waits its turn
	d.job("quotes", func(ctx context.Context) func() {
		got, err := d.feed.Spark(ctx, syms)
		return func() {
			d.applyQuotes(got, err)
			if d.quotesAgain {
				d.quotesAgain = false
				d.lastQuotes = time.Time{}
			}
		}
	})
}

func (d *Desk) applyQuotes(got map[string]feed.Quote, err error) {
	now := d.now()
	d.quoteErr = err
	if err != nil && len(got) == 0 {
		if errors.Is(err, feed.ErrRateLimited) {
			d.warn("Yahoo asked us to slow down; trying again shortly.")
		}
		return
	}
	selected := d.symbol()
	defer func() {
		if d.peek == "" {
			d.resel(selected) // a sorted list may have reordered under it
		}
	}()
	for sym, q := range got {
		if old, ok := d.quotes[sym]; ok && old.Price != 0 && q.Price != old.Price {
			d.flashes[sym] = flash{up: q.Price > old.Price, at: now}
		}
		d.quotes[sym] = q
	}
	d.checkAlerts()
	if len(d.flashes) > 0 {
		d.animate()
	}
}

func (d *Desk) fetchSeries(sym string, r feed.Range) {
	key := seriesKey(sym, r)
	d.job("chart:"+key, func(ctx context.Context) func() {
		s, err := d.feed.Chart(ctx, sym, r)
		return func() {
			e := d.series[key]
			e.fetched = d.now()
			e.err = err
			if err == nil {
				e.s = s
				// A chart's meta is a fresher quote than nothing at all,
				// and is all there is for a symbol the spark has not seen.
				if _, ok := d.quotes[sym]; !ok && r.Span == "1d" {
					selected := d.symbol()
					d.quotes[sym] = s.Quote
					if d.peek == "" {
						d.resel(selected) // a sorted list may have reordered
					}
				}
			}
			d.series[key] = e
		}
	})
}

func (d *Desk) fetchNews(sym string) {
	d.job("news:"+sym, func(ctx context.Context) func() {
		arts, err := d.feed.Headlines(ctx, []string{sym})
		return func() {
			e, before := d.news[sym]
			e.fetched, e.err = d.now(), err
			if err == nil {
				e.arts = arts
				if !before {
					// What was there when cooked started is not news to
					// anyone; only what arrives while it runs gets a dot.
					d.markSeen(arts)
				}
			}
			d.news[sym] = e
		}
	})
}

func (d *Desk) fetchProfile(sym string) {
	d.job("profile:"+sym, func(ctx context.Context) func() {
		p, err := d.feed.Profile(ctx, sym)
		return func() {
			e := profileEntry{p: p, fetched: d.now(), err: err}
			if err != nil {
				// Nasdaq simply not knowing a symbol is not worth asking
				// again soon.
				var se *feed.StatusError
				if errors.As(err, &se) || strings.Contains(err.Error(), "no summary") {
					e.err = nil
				}
			}
			d.profiles[sym] = e
		}
	})
}

// fetchWire keeps every watched symbol's headlines fresh, a few at a time
// so a long watchlist does not fire off dozens of requests at once.
func (d *Desk) fetchWire() {
	now := d.now()
	out := 0
	for name := range d.inflight {
		if strings.HasPrefix(name, "news:") {
			out++
		}
	}
	for _, sym := range d.st.Watchlist {
		if out >= 3 {
			return
		}
		if e, ok := d.news[sym]; ok && now.Sub(e.fetched) < ttlOr(newsEvery, e.err) {
			continue
		}
		if d.inflight["news:"+sym] {
			continue
		}
		d.fetchNews(sym)
		out++
	}
}

// storyKey identifies a story across sources.
func storyKey(a feed.Article) string {
	if a.ID != "" {
		return a.ID
	}
	return strings.ToLower(a.Title)
}

// markSeen notes stories as looked at.
func (d *Desk) markSeen(arts []feed.Article) {
	for _, a := range arts {
		d.seen[storyKey(a)] = true
	}
}

// fresh reports whether a story arrived since cooked started and has not
// been looked at.
func (d *Desk) fresh(a feed.Article) bool { return !d.seen[storyKey(a)] }

// freshFor counts sym's stories not looked at yet.
func (d *Desk) freshFor(sym string) int { return d.freshIn(d.news[sym].arts) }

// leave marks the stories of the symbol being left as seen: they were on
// screen while it was selected.
func (d *Desk) leave(sym string) {
	if sym != "" {
		d.markSeen(d.news[sym].arts)
	}
}

// wireStories is every watched symbol's headlines in one list, newest first, each
// story once, tagged with every symbol it came up under.
func (d *Desk) wireStories() (arts []feed.Article, fetched time.Time, waiting int) {
	at := map[string]int{}
	for _, sym := range d.st.Watchlist {
		e, ok := d.news[sym]
		if !ok {
			waiting++
			continue
		}
		if e.fetched.After(fetched) {
			fetched = e.fetched
		}
		for _, a := range e.arts {
			key := a.ID
			if key == "" {
				key = strings.ToLower(a.Title)
			}
			if i, seen := at[key]; seen {
				for _, s := range append(a.Symbols, sym) {
					if !slices.Contains(arts[i].Symbols, s) {
						arts[i].Symbols = append(arts[i].Symbols, s)
					}
				}
				continue
			}
			a.Symbols = append([]string(nil), a.Symbols...)
			if !slices.Contains(a.Symbols, sym) {
				a.Symbols = append([]string{sym}, a.Symbols...)
			}
			at[key] = len(arts)
			arts = append(arts, a)
		}
	}
	rank := func(s string) int {
		if i := slices.Index(d.st.Watchlist, s); i >= 0 {
			return i
		}
		return len(d.st.Watchlist)
	}
	for i := range arts {
		slices.SortStableFunc(arts[i].Symbols, func(a, b string) int { return rank(a) - rank(b) })
	}
	slices.SortStableFunc(arts, func(a, b feed.Article) int { return b.Time.Compare(a.Time) })
	return arts, fetched, waiting
}

func (d *Desk) fetchMarket() {
	now := d.now()
	m := &d.mkt
	if now.Sub(m.moversAt) >= ttlOr(moversEvery, m.moversErr) {
		m.moversAt = now
		d.job("movers", func(ctx context.Context) func() {
			g, err1 := d.feed.Screen(ctx, feed.DayGainers, 12)
			l, err2 := d.feed.Screen(ctx, feed.DayLosers, 12)
			a, err3 := d.feed.Screen(ctx, feed.MostActives, 12)
			return func() {
				m.moversErr = errors.Join(err1, err2, err3)
				if err1 == nil {
					m.gainers = g
				}
				if err2 == nil {
					m.losers = l
				}
				if err3 == nil {
					m.actives = a
				}
			}
		})
	}
	if now.Sub(m.trendingAt) >= trendingEvery {
		m.trendingAt = now
		d.job("trending", func(ctx context.Context) func() {
			t, err := d.feed.Trending(ctx, "US", 12)
			return func() {
				if err == nil {
					m.trending = t
					d.lastQuotes = time.Time{} // quote them on the next beat
				} else {
					m.trendingAt = now.Add(-trendingEvery + retryAfter)
				}
			}
		})
	}
	if now.Sub(m.earningsAt) >= earningsEvery {
		m.earningsAt = now
		day := nextTradingDay(now)
		d.job("earnings", func(ctx context.Context) func() {
			es, err := d.feed.Earnings(ctx, day)
			return func() {
				if err == nil {
					m.earnings, m.earningsDay = es, day
				} else {
					m.earningsAt = now.Add(-earningsEvery + retryAfter)
				}
			}
		})
	}
}

// fetchMarketNews keeps the market's own news fresh, for the market screen
// and the wire.
func (d *Desk) fetchMarketNews() {
	now := d.now()
	m := &d.mkt
	if now.Sub(m.storiesAt) < ttlOr(storiesEvery, m.storiesErr) {
		return
	}
	m.storiesAt = now
	d.job("stories", func(ctx context.Context) func() {
		arts, err := d.feed.MarketNews(ctx)
		return func() {
			m.storiesErr = err
			if err != nil {
				return
			}
			if m.storiesIn.IsZero() {
				// As with a symbol's news: what was there when cooked
				// started is not news to anyone.
				d.markSeen(arts)
			}
			m.stories, m.storiesIn = arts, d.now()
		}
	})
}

// wireList is the stories in the wire's current section, when they last
// came in, and how many sources have yet to answer.
func (d *Desk) wireList() (arts []feed.Article, fetched time.Time, waiting int) {
	if d.wireTab == wireMarket {
		m := d.mkt
		if m.storiesIn.IsZero() && m.storiesErr == nil {
			waiting = 1
		}
		return m.stories, m.storiesIn, waiting
	}
	return d.wireStories()
}

// setWireTab shows one of the wire's sections, and remembers it.
func (d *Desk) setWireTab(t wireTab) {
	if t == d.wireTab {
		return
	}
	d.wireTab = t
	d.st.Wire = ""
	if t == wireMarket {
		d.st.Wire = "market"
	}
	d.save()
}

// freshIn counts the stories in arts not looked at yet.
func (d *Desk) freshIn(arts []feed.Article) int {
	n := 0
	for _, a := range arts {
		if d.fresh(a) {
			n++
		}
	}
	return n
}

// newYork is where the US market keeps its hours.
var newYork = func() *time.Location {
	if loc, err := time.LoadLocation("America/New_York"); err == nil {
		return loc
	}
	return time.UTC
}()

// nextTradingDay is today in New York, or the Monday after a weekend.
func nextTradingDay(t time.Time) time.Time {
	t = t.In(newYork)
	for t.Weekday() == time.Saturday || t.Weekday() == time.Sunday {
		t = t.AddDate(0, 0, 1)
	}
	return t
}

// refreshAll forgets every timestamp so the next tick fetches everything.
func (d *Desk) refreshAll() {
	d.lastQuotes = time.Time{}
	for k, e := range d.series {
		e.fetched = time.Time{}
		d.series[k] = e
	}
	for k, e := range d.news {
		e.fetched = time.Time{}
		d.news[k] = e
	}
	d.mkt.moversAt, d.mkt.storiesAt, d.mkt.trendingAt = time.Time{}, time.Time{}, time.Time{}
	d.ensure(true)
	d.say("Refreshing.")
}

// tick is the steady heartbeat: fetch what is due, keep clocks honest.
func (d *Desk) tick() {
	d.ensure(false)
	if d.status != "" && d.now().Sub(d.statusAt) > 6*time.Second {
		d.status = ""
	}
	d.header.MarkDirty()
	d.footer.MarkDirty()
	d.watch.MarkDirty()
	d.newsPane.MarkDirty()
	d.wire.MarkDirty()
	if d.app != nil {
		d.app.RequestPaint()
	}
}

// animate runs frames while any price is still flashing.
func (d *Desk) animate() {
	if d.animating || d.app == nil {
		return
	}
	d.animating = true
	go func() {
		t := time.NewTicker(40 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-d.ctx.Done():
				return
			case <-t.C:
			}
			more := make(chan bool, 1)
			d.app.Queue(func() { more <- d.frame() })
			select {
			case m := <-more:
				if !m {
					return
				}
			case <-d.ctx.Done():
				return
			}
		}
	}()
}

// frame repaints what flashes, and says whether to keep going.
func (d *Desk) frame() bool {
	now := d.now()
	for s, f := range d.flashes {
		if now.Sub(f.at) > flashFor {
			delete(d.flashes, s)
		}
	}
	d.watch.MarkDirty()
	d.detail.MarkDirty()
	d.header.MarkDirty()
	d.market.MarkDirty()
	d.app.RequestPaint()
	if len(d.flashes) == 0 {
		d.animating = false
		return false
	}
	return true
}

// checkAlerts fires any alert the latest prices crossed. Each fires once.
func (d *Desk) checkAlerts() {
	if len(d.st.Alerts) == 0 {
		return
	}
	var kept []store.Alert
	var fired []string
	for _, a := range d.st.Alerts {
		q, ok := d.quotes[a.Symbol]
		if ok && q.Price > 0 && ((a.Above && q.Price >= a.Level) || (!a.Above && q.Price <= a.Level)) {
			dir := "fell to"
			if a.Above {
				dir = "rose to"
			}
			fired = append(fired, fmt.Sprintf("%s %s %s", a.Symbol, dir, price(q.Price)))
			continue
		}
		kept = append(kept, a)
	}
	if len(fired) == 0 {
		return
	}
	d.st.Alerts = kept
	d.save()
	msg := strings.Join(fired, " · ")
	d.say("Alert: " + msg)
	if d.app != nil {
		_ = d.app.Bell()
		fmt.Fprint(os.Stdout, notify("cooked: "+msg))
	}
}

// notify is an OSC 9 desktop notification, for terminals that show them.
func notify(text string) string {
	clean := strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, text)
	if strings.HasPrefix(clean, "4;") {
		clean = " " + clean
	}
	return "\x1b]9;" + clean + "\x07"
}
