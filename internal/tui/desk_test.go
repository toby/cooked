package tui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	tv "altscreen.io/mosaic"

	"git.toby.sh/toby/cooked/internal/feed"
	"git.toby.sh/toby/cooked/internal/store"
)

// fakeFeed serves the recorded responses for every source.
func fakeFeed(t *testing.T) *feed.Client {
	t.Helper()
	read := func(name string) []byte {
		b, err := os.ReadFile(filepath.Join("..", "feed", "testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v7/finance/spark":
			if strings.Contains(r.URL.RawQuery, "GSPC") {
				w.Write(read("spark_indices.json"))
				return
			}
			w.Write(read("spark.json"))
		case strings.HasPrefix(r.URL.Path, "/v8/finance/chart/"):
			w.Write(read("chart_1d.json"))
		case r.URL.Path == "/rss/2.0/headline":
			w.Write(read("headline.xml"))
		case r.URL.Path == "/v1/finance/search":
			w.Write(read("search.json"))
		case strings.HasPrefix(r.URL.Path, "/api/quote/"):
			w.Write(read("nasdaq_summary.json"))
		case r.URL.Path == "/rs/search/combinedcms/view.xml":
			w.Write(read("cnbc_top.xml"))
		case r.URL.Path == "/public/rss/mw_topstories":
			w.Write(read("marketwatch.xml"))
		case r.URL.Path == "/public/rss/RSSMarketsMain":
			w.Write(read("wsj_markets.xml"))
		case r.URL.Path == "/feeds/press_monetary.xml":
			w.Write(read("fed_monetary.xml"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	c := feed.New()
	c.Yahoo, c.YahooFeeds, c.Nasdaq, c.DowJones, c.CNBC, c.Fed = srv.URL, srv.URL, srv.URL, srv.URL, srv.URL, srv.URL
	return c
}

// testDesk is a desk with no terminal: fetches run inline.
func testDesk(t *testing.T, watch ...string) (*Desk, *store.Store) {
	t.Helper()
	st := store.Open(filepath.Join(t.TempDir(), "cooked.json"))
	state := store.State{Watchlist: watch}
	now := time.Date(2026, 12, 9, 17, 30, 0, 0, time.UTC)
	d := NewDesk(nil, NewTheme(false, false), fakeFeed(t), st, state, func() time.Time { return now })
	d.ctx = context.Background()
	return d, st
}

func TestAddRemoveUndoMove(t *testing.T) {
	d, st := testDesk(t, "AAPL", "MSFT")
	d.add("nvda")
	if got := d.st.Watchlist; !reflect.DeepEqual(got, []string{"AAPL", "NVDA", "MSFT"}) {
		t.Fatalf("add after the selection: %v", got)
	}
	if d.symbol() != "NVDA" {
		t.Fatalf("selection %q", d.symbol())
	}
	d.st.Positions["NVDA"] = store.Position{Shares: 3, Cost: 100}
	d.remove()
	if d.watching("NVDA") || d.undo == nil {
		t.Fatal("remove did nothing")
	}
	if _, ok := d.st.Positions["NVDA"]; ok {
		t.Fatal("the position outlived its symbol")
	}
	d.restore()
	if d.st.Watchlist[1] != "NVDA" || d.st.Positions["NVDA"].Shares != 3 {
		t.Fatalf("undo: %v %v", d.st.Watchlist, d.st.Positions)
	}
	d.move(-1)
	if d.st.Watchlist[0] != "NVDA" || d.sel != 0 {
		t.Fatalf("move: %v sel %d", d.st.Watchlist, d.sel)
	}
	saved, err := st.Load()
	if err != nil || !reflect.DeepEqual(saved.Watchlist, d.st.Watchlist) {
		t.Fatalf("not saved: %v %v", saved.Watchlist, err)
	}
	d.add("NVDA")
	if len(d.st.Watchlist) != 3 {
		t.Fatal("a duplicate got in")
	}
}

func TestSortKeepsTheSelection(t *testing.T) {
	d, _ := testDesk(t, "AAA", "BBB", "CCC")
	d.quotes = map[string]feed.Quote{
		"AAA": {Symbol: "AAA", Price: 99, PrevClose: 100},
		"BBB": {Symbol: "BBB", Price: 110, PrevClose: 100},
		"CCC": {Symbol: "CCC", Price: 101, PrevClose: 100},
	}
	d.selectIndex(0) // AAA
	d.cycleSort()    // gainers first
	if got := d.list(); !reflect.DeepEqual(got, []string{"BBB", "CCC", "AAA"}) {
		t.Fatalf("gainers first: %v", got)
	}
	if d.symbol() != "AAA" {
		t.Fatalf("selection moved to %q", d.symbol())
	}
	// A tick that reorders the list keeps the selection on its symbol.
	d.applyQuotes(map[string]feed.Quote{"AAA": {Symbol: "AAA", Price: 120, PrevClose: 100}}, nil)
	if d.list()[0] != "AAA" || d.symbol() != "AAA" {
		t.Fatalf("after the tick: %v on %q", d.list(), d.symbol())
	}
	d.move(1)
	if !reflect.DeepEqual(d.st.Watchlist, []string{"AAA", "BBB", "CCC"}) {
		t.Fatal("moving rearranged a sorted view")
	}
	d.remove()
	if d.watching("AAA") {
		t.Fatal("remove took the wrong symbol")
	}
	d.restore()
	if d.st.Watchlist[0] != "AAA" || d.symbol() != "AAA" {
		t.Fatalf("restore: %v on %q", d.st.Watchlist, d.symbol())
	}
}

func TestPeekThenAdd(t *testing.T) {
	d, _ := testDesk(t, "AAPL")
	d.peekAt("msft")
	if d.symbol() != "MSFT" || d.watching("MSFT") {
		t.Fatalf("peek: %q watching %v", d.symbol(), d.watching("MSFT"))
	}
	d.dispatch(d.bindings(), "a")
	if !d.watching("MSFT") || d.peek != "" {
		t.Fatal("a did not add the peeked symbol")
	}
	d.peekAt("AAPL")
	if d.peek != "" || d.symbol() != "AAPL" {
		t.Fatal("peeking at a listed symbol should select it")
	}
}

func TestFetchesLandOnTheDesk(t *testing.T) {
	d, _ := testDesk(t, "AAPL")
	d.ensure(true)
	if len(d.quotes) == 0 {
		t.Fatal("no quotes")
	}
	if e, ok := d.currentSeries(); !ok || len(e.s.Bars) == 0 {
		t.Fatalf("no chart: %+v", e.err)
	}
	if e := d.news["AAPL"]; len(e.arts) == 0 {
		t.Fatalf("no news: %v", e.err)
	}
	if d.busy() {
		t.Fatalf("still busy: %v", d.inflight)
	}
	// A tick later nothing is due again.
	before := d.lastQuotes
	d.ensure(false)
	if d.lastQuotes != before {
		t.Fatal("quotes refetched before they were due")
	}
}

func TestFlashOnTick(t *testing.T) {
	d, _ := testDesk(t, "AAPL")
	d.applyQuotes(map[string]feed.Quote{"AAPL": {Symbol: "AAPL", Price: 100, PrevClose: 99}}, nil)
	if len(d.flashes) != 0 {
		t.Fatal("a first quote is not a tick")
	}
	d.applyQuotes(map[string]feed.Quote{"AAPL": {Symbol: "AAPL", Price: 101, PrevClose: 99}}, nil)
	fade, up := d.flashFade("AAPL")
	if fade <= 0 || !up {
		t.Fatalf("fade %v up %v", fade, up)
	}
}

func TestAlertsFireOnce(t *testing.T) {
	d, _ := testDesk(t, "AAPL")
	d.st.Alerts = []store.Alert{
		{Symbol: "AAPL", Above: true, Level: 110},
		{Symbol: "AAPL", Above: false, Level: 90},
	}
	d.applyQuotes(map[string]feed.Quote{"AAPL": {Symbol: "AAPL", Price: 100}}, nil)
	if len(d.st.Alerts) != 2 {
		t.Fatal("an alert fired early")
	}
	d.applyQuotes(map[string]feed.Quote{"AAPL": {Symbol: "AAPL", Price: 111}}, nil)
	if len(d.st.Alerts) != 1 || d.st.Alerts[0].Above {
		t.Fatalf("alerts left: %+v", d.st.Alerts)
	}
	if !strings.Contains(d.status, "AAPL rose to 111.00") {
		t.Fatalf("status %q", d.status)
	}
}

func TestAlertCard(t *testing.T) {
	d, _ := testDesk(t, "AAPL")
	d.quotes["AAPL"] = feed.Quote{Symbol: "AAPL", Price: 100}
	d.openAlert()
	for _, k := range []string{"ctrl+u", "9", "5", "enter"} {
		d.card.key(k, tv.KeyEvent{Rune: []rune(k)[0]})
	}
	if d.card.kind != cardNone || len(d.st.Alerts) != 1 || d.st.Alerts[0].Above || d.st.Alerts[0].Level != 95 {
		t.Fatalf("card %v alerts %+v", d.card.kind, d.st.Alerts)
	}
}

func TestPositionCard(t *testing.T) {
	d, _ := testDesk(t, "AAPL")
	d.quotes["AAPL"] = feed.Quote{Symbol: "AAPL", Price: 100, PrevClose: 98}
	d.openPosition()
	if d.card.cost.String() != "" {
		t.Fatalf("a new position's cost should start empty, not %q", d.card.cost.String())
	}
	d.card.paste("1,000")
	d.card.key("tab", tv.KeyEvent{})
	d.card.paste("100")
	d.card.key("enter", tv.KeyEvent{})
	p := d.st.Positions["AAPL"]
	if p.Shares != 1000 || p.Cost != 100 {
		t.Fatalf("position %+v", p)
	}
	h := d.holdings()
	if h.value != 100000 || h.day != 2000 {
		t.Fatalf("holdings %+v", h)
	}
	if !strings.Contains(d.farewell(), "Holdings $100,000.00") {
		t.Fatalf("farewell %q", d.farewell())
	}
}

func TestHoldingsDoNotMixCurrencies(t *testing.T) {
	d, _ := testDesk(t, "AAPL", "MSFT", "SHOP.TO")
	d.quotes = map[string]feed.Quote{
		"AAPL":    {Symbol: "AAPL", Price: 100, PrevClose: 100, Currency: "USD"},
		"MSFT":    {Symbol: "MSFT", Price: 200, PrevClose: 190, Currency: "USD"},
		"SHOP.TO": {Symbol: "SHOP.TO", Price: 50, PrevClose: 50, Currency: "CAD"},
	}
	d.st.Positions = map[string]store.Position{"AAPL": {Shares: 1}, "MSFT": {Shares: 1}, "SHOP.TO": {Shares: 10}}
	h := d.holdings()
	if h.currency != "USD" || h.value != 300 || h.day != 10 || h.others != 1 {
		t.Fatalf("holdings %+v", h)
	}
	if got := moneyIn(1234.5, "CAD"); got != "CAD 1,234.50" {
		t.Fatalf("CAD: %q", got)
	}
}

func TestSearchCardAddsAndPeeks(t *testing.T) {
	d, _ := testDesk(t, "MSFT")
	d.openSearch("")
	for _, r := range "aapl" {
		d.card.key(string(r), tv.KeyEvent{Rune: r})
	}
	if len(d.card.results) == 0 || d.card.results[0].Symbol != "AAPL" {
		t.Fatalf("results %+v", d.card.results)
	}
	d.card.key("enter", tv.KeyEvent{})
	if !d.watching("AAPL") || d.card.kind != cardPosition || !d.card.added || d.card.sym != "AAPL" {
		t.Fatalf("enter should add and then ask what you own: kind %v added %v", d.card.kind, d.card.added)
	}
	// Enter with nothing typed: just watch it.
	d.card.key("ctrl+u", tv.KeyEvent{})
	d.card.key("enter", tv.KeyEvent{})
	if d.card.kind != cardNone || len(d.st.Positions) != 0 {
		t.Fatalf("watching only: card %v positions %v", d.card.kind, d.st.Positions)
	}
	d.openSearch("aap")
	d.card.key("down", tv.KeyEvent{}) // AAPL is listed now; the next one is not
	d.card.key("tab", tv.KeyEvent{})
	if d.peek != "AAPU" || d.watching("AAPU") {
		t.Fatalf("tab peeked at %q", d.peek)
	}
}

func TestAddingAStockWithAPosition(t *testing.T) {
	d, _ := testDesk(t, "MSFT")
	// The way in is first in the footer, called what it is.
	hs := d.hints()
	if len(hs) < 2 || hs[0].hint != "add stock" || !hs[0].primary || hs[1].hint != "add position" {
		t.Fatalf("footer starts %q, %q", hs[0].hint, hs[1].hint)
	}
	d.dispatch(d.bindings(), "a")
	if d.card.kind != cardSearch {
		t.Fatal("a did not open the add card")
	}
	d.card.paste("aapl")
	d.card.key("enter", tv.KeyEvent{})
	d.card.paste("10")
	d.card.key("tab", tv.KeyEvent{})
	d.card.key("ctrl+u", tv.KeyEvent{})
	d.card.paste("150")
	d.card.key("enter", tv.KeyEvent{})
	if p := d.st.Positions["AAPL"]; p.Shares != 10 || p.Cost != 150 || !d.watching("AAPL") || d.symbol() != "AAPL" {
		t.Fatalf("position %+v watching %v showing %q", p, d.watching("AAPL"), d.symbol())
	}
	if hs := d.hints(); hs[1].hint != "edit position" {
		t.Fatalf("held stock should offer to edit, got %q", hs[1].hint)
	}
	// Adding what you are peeking at goes straight to the question.
	d.peekAt("NVDA")
	if hs := d.hints(); hs[0].hint != "add NVDA" {
		t.Fatalf("peek hint %q", hs[0].hint)
	}
	d.dispatch(d.bindings(), "a")
	if !d.watching("NVDA") || d.card.kind != cardPosition || d.card.sym != "NVDA" {
		t.Fatal("a while peeking should add it and ask what you own")
	}
	d.card.key("esc", tv.KeyEvent{})
	if d.card.kind != cardNone || !d.watching("NVDA") {
		t.Fatal("skipping the question keeps the stock")
	}
}

func TestFooterAlwaysKeepsHelp(t *testing.T) {
	d, _ := testDesk(t, "AAPL")
	d.root.SetBounds(tv.NewRect(0, 0, 60, 20))
	d.refresh()
	d.root.Layout()
	d.footer.Draw()
	row := ""
	for x := 0; x < 60; x++ {
		row += d.footer.ScreenBuffer()[x].Content
	}
	if !strings.Contains(row, "add stock") || !strings.Contains(row, "help") {
		t.Fatalf("a 60-column footer reads %q", row)
	}
}

func TestWireMergesAndTags(t *testing.T) {
	d, _ := testDesk(t, "AAPL", "MSFT")
	shared := feed.Article{ID: "x", Title: "Both", Time: time.Unix(200, 0)}
	d.news["AAPL"] = newsEntry{arts: []feed.Article{shared, {ID: "a", Title: "Apple", Time: time.Unix(100, 0)}}, fetched: d.now()}
	d.news["MSFT"] = newsEntry{arts: []feed.Article{shared, {ID: "m", Title: "Microsoft", Time: time.Unix(300, 0)}}, fetched: d.now()}
	arts, _, waiting := d.wireStories()
	if waiting != 0 || len(arts) != 3 {
		t.Fatalf("%d stories, %d waiting", len(arts), waiting)
	}
	if arts[0].ID != "m" || arts[1].ID != "x" {
		t.Fatalf("order %v %v", arts[0].ID, arts[1].ID)
	}
	if !reflect.DeepEqual(arts[1].Symbols, []string{"AAPL", "MSFT"}) {
		t.Fatalf("tags %v", arts[1].Symbols)
	}
}

func TestNewStoriesGetADotUntilLookedAt(t *testing.T) {
	d, _ := testDesk(t, "AAPL", "MSFT")
	d.fetchNews("AAPL")
	if d.freshFor("AAPL") != 0 {
		t.Fatal("stories there at the start are not new")
	}
	e := d.news["AAPL"]
	e.arts = append([]feed.Article{{ID: "new", Title: "Fresh"}}, e.arts...)
	d.news["AAPL"] = e
	if d.freshFor("AAPL") != 1 {
		t.Fatalf("fresh %d", d.freshFor("AAPL"))
	}
	d.selectIndex(1) // leave AAPL: its stories were on screen
	if d.freshFor("AAPL") != 0 {
		t.Fatal("leaving did not mark the stories seen")
	}
}

func TestKeyNames(t *testing.T) {
	cases := []struct {
		k    tv.KeyEvent
		want string
	}{
		{tv.KeyEvent{KeyCode: tv.KbUp}, "up"},
		{tv.KeyEvent{KeyCode: tv.KbUp, ControlKeyState: tv.KbShift}, "shift+up"},
		{tv.KeyEvent{KeyCode: 'q', Rune: 'q'}, "q"},
		{tv.KeyEvent{KeyCode: 'K', Rune: 'K', ControlKeyState: tv.KbShift}, "K"},
		{tv.KeyEvent{KeyCode: 3}, "ctrl+c"},
		{tv.KeyEvent{KeyCode: 'c', Rune: 'c', ControlKeyState: tv.KbCtrl}, "ctrl+c"},
		{tv.KeyEvent{KeyCode: tv.KbTab, ControlKeyState: tv.KbShift}, "shift+tab"},
		{tv.KeyEvent{KeyCode: '?', Rune: '?'}, "?"},
		{tv.KeyEvent{KeyCode: ' ', Rune: ' '}, "space"},
		{tv.KeyEvent{KeyCode: tv.KbRune, Rune: 'é'}, "é"},
	}
	for _, c := range cases {
		if got := keyName(c.k); got != c.want {
			t.Errorf("%+v -> %q, want %q", c.k, got, c.want)
		}
	}
}

func TestEveryAdvertisedKeyWorks(t *testing.T) {
	d, _ := testDesk(t, "AAPL", "MSFT")
	d.ensure(true)
	for _, s := range []screen{screenDesk, screenMarket, screenWire} {
		d.screen = s
		for _, b := range d.hints() {
			if b.run == nil || len(b.keys) == 0 {
				t.Errorf("screen %d: hint %q has no key or action", s, b.hint)
			}
		}
	}
}

func TestFormatting(t *testing.T) {
	cases := map[string]string{
		price(7239.634):                         "7,239.63",
		price(0.5):                              "0.5000",
		price(1234567.8):                        "1,234,567.80",
		pct(-0.712):                             "−0.71%",
		pct(0.0001):                             "0.00%",
		pct(58.6987):                            "+58.70%",
		compact(5.1118e12):                      "5.11T",
		compact(9_341_000):                      "9.34M",
		compact(812):                            "812",
		money(-1234.5):                          "−$1,234.50",
		signedMoney(12):                         "+$12.00",
		shortName("Apple Inc."):                 "Apple",
		shortName("Microsoft Corporation"):      "Microsoft",
		fitWords("Advanced Micro Devices", 15):  "Advanced Micro",
		countdown(3*time.Hour + 26*time.Minute): "3h 26m",
	}
	for got, want := range cases {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestFlowNeverCuts(t *testing.T) {
	th := NewTheme(false, false)
	parts := []span{{"A headline that is long enough to wrap twice over", th.Text}, {"  Publisher", th.Info}, {"   AAPL ▴1.2%", th.Up}}
	lines := flow(parts, 20)
	var got []string
	for _, l := range lines {
		s := ""
		for _, p := range l {
			s += p.s
		}
		if tv.MeasureText(s) > 20 {
			t.Fatalf("line too wide: %q", s)
		}
		got = append(got, s)
	}
	joined := strings.Join(got, " ")
	for _, w := range []string{"headline", "Publisher", "AAPL ▴1.2%"} {
		if !strings.Contains(joined, w) {
			t.Fatalf("lost %q in %q", w, got)
		}
	}
}

func TestDoneness(t *testing.T) {
	for _, c := range []struct {
		price float64
		word  string
	}{{100, "raw"}, {98, "rare"}, {95, "medium rare"}, {88, "medium"}, {80, "medium well"}, {60, "well done"}, {40, "cooked"}} {
		w, _, _ := donenessOf(feed.Quote{Price: c.price, High52: 100})
		if w != c.word {
			t.Errorf("%v off a 100 high: %q, want %q", c.price, w, c.word)
		}
	}
}

func TestDrawEveryScreenAtOddSizes(t *testing.T) {
	d, _ := testDesk(t, "AAPL", "MSFT", "BTC-USD")
	d.ensure(true)
	d.goTo(screenWire) // fetches the market's news too
	d.st.Positions["AAPL"] = store.Position{Shares: 2, Cost: 10}
	for _, size := range [][2]int{{150, 42}, {84, 30}, {60, 16}, {30, 8}, {200, 60}, {12, 4}} {
		for _, s := range []screen{screenDesk, screenMarket, screenWire, screenWire + 1} {
			d.screen, d.wireTab = s, wireYours
			if s > screenWire {
				d.screen, d.wireTab = screenWire, wireMarket
			}
			for _, card := range []func(){func() {}, func() { d.openHelp() }, func() { d.openSearch("ap") }, d.openPosition, d.openAlert, d.openAbout} {
				card()
				d.root.SetBounds(tv.NewRect(0, 0, size[0], size[1]))
				d.refresh()
				d.root.Layout()
				for _, v := range []interface{ Draw() }{d.header, d.watch, d.detail, d.newsPane, d.market, d.wire, d.footer, d.card} {
					v.Draw()
				}
				d.card.close()
			}
		}
	}
}

// Regressions found in review.

func TestNarrowFieldDoesNotPanic(t *testing.T) {
	f := field{}
	f.Set("351.22")
	for w := 0; w <= 4; w++ {
		f.draw(newGrid(10, 1), 0, 0, w, tv.StyleAttr{}, tv.StyleAttr{}, tv.StyleAttr{}, "")
	}
}

func TestSortedListSelectsByWhatIsShown(t *testing.T) {
	d, _ := testDesk(t, "AAPL", "MSFT", "NVDA")
	d.quotes = map[string]feed.Quote{
		"AAPL": {Symbol: "AAPL", Price: 101, PrevClose: 100},
		"MSFT": {Symbol: "MSFT", Price: 100.5, PrevClose: 100},
		"NVDA": {Symbol: "NVDA", Price: 110, PrevClose: 100},
	}
	d.cycleSort() // gainers first: NVDA, AAPL, MSFT
	d.peekAt("MSFT")
	if d.symbol() != "MSFT" {
		t.Fatalf("peek at a listed symbol showed %q", d.symbol())
	}
	d.selectIndex(0)
	d.add("MSFT")
	if d.symbol() != "MSFT" {
		t.Fatalf("adding a listed symbol showed %q", d.symbol())
	}
}

func TestChartQuoteKeepsTheSelection(t *testing.T) {
	d, _ := testDesk(t, "AAA", "AAPL")
	d.quotes = map[string]feed.Quote{"AAA": {Symbol: "AAA", Price: 95, PrevClose: 100}}
	d.cycleSort()    // gainers first; AAPL has no quote and sinks
	d.selectIndex(1) // AAPL
	d.fetchSeries("AAPL", feed.Ranges[0])
	if d.list()[0] != "AAPL" || d.symbol() != "AAPL" {
		t.Fatalf("list %v, showing %q", d.list(), d.symbol())
	}
}

func TestAlertedSymbolsAreQuoted(t *testing.T) {
	d, _ := testDesk(t, "AAPL")
	d.st.Alerts = []store.Alert{{Symbol: "NFLX", Above: true, Level: 1}}
	if !slices.Contains(d.quoteSymbols(), "NFLX") {
		t.Fatal("an alert's symbol is never fetched")
	}
}

func TestAllTimeCountsOnlyKnownCosts(t *testing.T) {
	d, _ := testDesk(t, "AAPL", "NVDA")
	d.quotes = map[string]feed.Quote{
		"AAPL": {Symbol: "AAPL", Price: 110, PrevClose: 110},
		"NVDA": {Symbol: "NVDA", Price: 200, PrevClose: 200},
	}
	d.st.Positions = map[string]store.Position{"AAPL": {Shares: 10, Cost: 100}, "NVDA": {Shares: 5}}
	h := d.holdings()
	if gain := h.costValue - h.cost; gain != 100 || h.cost != 1000 {
		t.Fatalf("all time %v on %v", gain, h.cost)
	}
}

func TestQuotesAskedForWhileOutGoAgain(t *testing.T) {
	d, _ := testDesk(t, "AAPL")
	d.lastQuotes = d.now()
	d.inflight["quotes"] = true
	d.fetchQuotes()
	if !d.quotesAgain || !d.lastQuotes.Equal(d.now()) {
		t.Fatalf("again %v, last %v", d.quotesAgain, d.lastQuotes)
	}
}

func TestClickingAddAStock(t *testing.T) {
	d, _ := testDesk(t, "AAPL", "MSFT")
	d.root.SetBounds(tv.NewRect(0, 0, 150, 42))
	d.refresh()
	d.root.Layout()
	d.watch.Draw()
	r := d.watch.addRow
	if r.Width() == 0 {
		t.Fatal("no add row drawn")
	}
	d.watch.HandleEvent(tv.MouseDownEvent{MouseEvent: tv.MouseEvent{Where: r.Origin, Buttons: tv.MbLeftButton}})
	if d.card.kind != cardSearch {
		t.Fatalf("clicking the add row opened %v", d.card.kind)
	}
}

func TestWireCarriesTheMarket(t *testing.T) {
	d, st := testDesk(t, "AAPL", "MSFT")
	d.goTo(screenWire)
	if d.wireTab != wireYours {
		t.Fatal("the wire should open on your stocks")
	}
	if len(d.mkt.stories) == 0 {
		t.Fatalf("going to the wire fetched no market news: %v", d.mkt.storiesErr)
	}
	if n := d.freshIn(d.mkt.stories); n != 0 {
		t.Fatalf("%d market stories there at the start got a dot", n)
	}

	// A story arriving while you read your own is flagged on the other
	// section's name.
	d.mkt.stories = append([]feed.Article{{ID: "breaking", Title: "Breaking", Time: d.now()}}, d.mkt.stories...)
	d.root.SetBounds(tv.NewRect(0, 0, 150, 42))
	d.refresh()
	d.root.Layout()
	d.wire.Draw()
	if row := screenRow(d.wire, 0, 150); !strings.Contains(row, "The market •") {
		t.Fatalf("no dot on the market's tab: %q", row)
	}

	d.wireSel[wireYours] = 3
	if !d.dispatch(d.bindings(), "tab") || d.wireTab != wireMarket {
		t.Fatal("tab did not switch to the market")
	}
	if arts, _, _ := d.wireList(); arts[0].ID != "breaking" {
		t.Fatalf("the market section shows %q first", arts[0].Title)
	}
	if saved, _ := st.Load(); saved.Wire != "market" {
		t.Fatalf("the section was not remembered: %q", saved.Wire)
	}
	d.dispatch(d.bindings(), "down")
	if d.freshIn(d.mkt.stories) != 0 {
		t.Fatal("moving past the new story did not mark it seen")
	}

	// Clicking your stocks' name goes back, to where you were.
	d.wire.Draw()
	d.wire.HandleEvent(tv.MouseDownEvent{MouseEvent: tv.MouseEvent{Where: d.wire.tabs[wireYours].Origin, Buttons: tv.MbLeftButton}})
	if d.wireTab != wireYours || d.wireSel[wireYours] != 3 {
		t.Fatalf("click: section %d, selection %d", d.wireTab, d.wireSel[wireYours])
	}

	// The next run opens on the section you left it on.
	saved, _ := st.Load()
	saved.Wire = "market"
	d2 := NewDesk(nil, NewTheme(false, false), d.feed, st, saved, d.now)
	if d2.wireTab != wireMarket {
		t.Fatal("a saved section was not restored")
	}
}

func TestMarketNewsUnreachable(t *testing.T) {
	d, _ := testDesk(t, "AAPL")
	d.feed.CNBC, d.feed.DowJones, d.feed.Fed, d.feed.YahooFeeds = "http://127.0.0.1:1", "http://127.0.0.1:1", "http://127.0.0.1:1", "http://127.0.0.1:1"
	d.wireTab = wireMarket
	d.goTo(screenWire)
	d.root.SetBounds(tv.NewRect(0, 0, 120, 30))
	d.refresh()
	d.root.Layout()
	d.wire.Draw()
	if row := screenRow(d.wire, 2, 120); !strings.Contains(row, "No market news right now. Can't reach") {
		t.Fatalf("offline, the market section reads %q", row)
	}
}

// screenRow is what a view shows on one row.
func screenRow(v interface{ ScreenBuffer() []tv.ScreenCell }, y, w int) string {
	var b strings.Builder
	buf := v.ScreenBuffer()
	for x := 0; x < w && y*w+x < len(buf); x++ {
		b.WriteString(buf[y*w+x].Content)
	}
	return b.String()
}
