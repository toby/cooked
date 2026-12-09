package feed

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"
)

// SparkLimit is how many symbols Yahoo's spark endpoint takes at once.
const SparkLimit = 20

// yMeta is the meta block every chart and spark response carries.
type yMeta struct {
	Currency             string  `json:"currency"`
	Symbol               string  `json:"symbol"`
	FullExchangeName     string  `json:"fullExchangeName"`
	ExchangeName         string  `json:"exchangeName"`
	InstrumentType       string  `json:"instrumentType"`
	RegularMarketTime    int64   `json:"regularMarketTime"`
	RegularMarketPrice   float64 `json:"regularMarketPrice"`
	RegularMarketDayHigh float64 `json:"regularMarketDayHigh"`
	RegularMarketDayLow  float64 `json:"regularMarketDayLow"`
	RegularMarketVolume  int64   `json:"regularMarketVolume"`
	FiftyTwoWeekHigh     float64 `json:"fiftyTwoWeekHigh"`
	FiftyTwoWeekLow      float64 `json:"fiftyTwoWeekLow"`
	LongName             string  `json:"longName"`
	ShortName            string  `json:"shortName"`
	ChartPreviousClose   float64 `json:"chartPreviousClose"`
	PreviousClose        float64 `json:"previousClose"`
	ExchangeTimezoneName string  `json:"exchangeTimezoneName"`
	CurrentTradingPeriod struct {
		Pre     yPeriod `json:"pre"`
		Regular yPeriod `json:"regular"`
		Post    yPeriod `json:"post"`
	} `json:"currentTradingPeriod"`
	// TradingPeriods are the sessions the chart's bars belong to. With
	// includePrePost it is an object of pre, regular and post lists;
	// without, a bare list of regular periods.
	TradingPeriods json.RawMessage `json:"tradingPeriods"`
}

// barHours are the sessions of the day the chart's bars come from, which
// overnight and over a weekend is not the day currentTradingPeriod has
// already moved on to.
func (m yMeta) barHours(bars []Bar) Hours {
	h := m.hours()
	var tp struct {
		Pre     [][]yPeriod `json:"pre"`
		Regular [][]yPeriod `json:"regular"`
		Post    [][]yPeriod `json:"post"`
	}
	last := func(ps [][]yPeriod) (Period, bool) {
		for i := len(ps) - 1; i >= 0; i-- {
			for j := len(ps[i]) - 1; j >= 0; j-- {
				if ps[i][j].Start > 0 {
					return ps[i][j].period(), true
				}
			}
		}
		return Period{}, false
	}
	if json.Unmarshal(m.TradingPeriods, &tp) == nil {
		if p, ok := last(tp.Regular); ok {
			h.Regular = p
			h.Pre, _ = last(tp.Pre)
			h.Post, _ = last(tp.Post)
			return h
		}
	}
	if len(bars) == 0 || h.Regular.Start.IsZero() || h.Location == nil {
		return h
	}
	// No periods with the bars: move today's hours onto the bars' own day.
	day := bars[len(bars)-1].Time.In(h.Location)
	onDay := func(p Period) Period {
		if p.Start.IsZero() {
			return p
		}
		at := func(t time.Time) time.Time {
			t = t.In(h.Location)
			return time.Date(day.Year(), day.Month(), day.Day(), t.Hour(), t.Minute(), t.Second(), 0, h.Location)
		}
		return Period{Start: at(p.Start), End: at(p.End)}
	}
	h.Pre, h.Regular, h.Post = onDay(h.Pre), onDay(h.Regular), onDay(h.Post)
	return h
}

type yPeriod struct {
	Start int64 `json:"start"`
	End   int64 `json:"end"`
}

func (p yPeriod) period() Period {
	if p.Start == 0 {
		return Period{}
	}
	return Period{Start: time.Unix(p.Start, 0), End: time.Unix(p.End, 0)}
}

type yChartResult struct {
	Meta       yMeta   `json:"meta"`
	Timestamp  []int64 `json:"timestamp"`
	Indicators struct {
		Quote []struct {
			Open   []*float64 `json:"open"`
			High   []*float64 `json:"high"`
			Low    []*float64 `json:"low"`
			Close  []*float64 `json:"close"`
			Volume []*float64 `json:"volume"`
		} `json:"quote"`
	} `json:"indicators"`
}

type yError struct {
	Code        string `json:"code"`
	Description string `json:"description"`
}

func (e *yError) err() error {
	if e == nil || (e.Code == "" && e.Description == "") {
		return nil
	}
	return fmt.Errorf("yahoo: %s", strings.TrimSpace(e.Code+" "+e.Description))
}

// quote turns meta into a Quote. prevClose decides which previous close is
// meant: for a one-day request chartPreviousClose is yesterday's close; for
// longer ranges it is the close before the range, so only previousClose
// will do.
func (m yMeta) quote(oneDay bool) Quote {
	q := Quote{
		Symbol:   m.Symbol,
		Name:     m.LongName,
		Short:    m.ShortName,
		Exchange: m.FullExchangeName,
		Currency: m.Currency,
		Type:     m.InstrumentType,
		Price:    m.RegularMarketPrice,
		DayHigh:  m.RegularMarketDayHigh,
		DayLow:   m.RegularMarketDayLow,
		Volume:   m.RegularMarketVolume,
		High52:   m.FiftyTwoWeekHigh,
		Low52:    m.FiftyTwoWeekLow,
		Hours:    m.hours(),
	}
	if q.Exchange == "" {
		q.Exchange = m.ExchangeName
	}
	if m.RegularMarketTime > 0 {
		q.Time = time.Unix(m.RegularMarketTime, 0)
	}
	q.PrevClose = m.PreviousClose
	if q.PrevClose == 0 && oneDay {
		q.PrevClose = m.ChartPreviousClose
	}
	return q
}

func (m yMeta) hours() Hours {
	h := Hours{
		Pre:     m.CurrentTradingPeriod.Pre.period(),
		Regular: m.CurrentTradingPeriod.Regular.period(),
		Post:    m.CurrentTradingPeriod.Post.period(),
	}
	if loc, err := time.LoadLocation(m.ExchangeTimezoneName); err == nil && m.ExchangeTimezoneName != "" {
		h.Location = loc
	}
	return h
}

func (r yChartResult) bars() []Bar {
	if len(r.Indicators.Quote) == 0 {
		return nil
	}
	q := r.Indicators.Quote[0]
	at := func(xs []*float64, i int) (float64, bool) {
		if i >= len(xs) || xs[i] == nil {
			return 0, false
		}
		return *xs[i], true
	}
	bars := make([]Bar, 0, len(r.Timestamp))
	for i, ts := range r.Timestamp {
		c, ok := at(q.Close, i)
		if !ok {
			continue // a gap: Yahoo sends nulls for intervals with no trade
		}
		b := Bar{Time: time.Unix(ts, 0), Close: c, Open: c, High: c, Low: c}
		if v, ok := at(q.Open, i); ok {
			b.Open = v
		}
		if v, ok := at(q.High, i); ok {
			b.High = v
		}
		if v, ok := at(q.Low, i); ok {
			b.Low = v
		}
		if v, ok := at(q.Volume, i); ok {
			b.Volume = int64(v)
		}
		bars = append(bars, b)
	}
	return bars
}

// Spark fetches quotes with intraday sparklines, up to SparkLimit symbols a
// call; more are split across calls. Symbols Yahoo does not know are left
// out of the result.
func (c *Client) Spark(ctx context.Context, symbols []string) (map[string]Quote, error) {
	out := make(map[string]Quote, len(symbols))
	var firstErr error
	for start := 0; start < len(symbols); start += SparkLimit {
		end := min(start+SparkLimit, len(symbols))
		u := c.Yahoo + "/v7/finance/spark?range=1d&interval=5m&symbols=" + symbolsParam(symbols[start:end])
		body, err := c.get(ctx, u)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		quotes, err := parseSpark(body)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		for _, q := range quotes {
			out[q.Symbol] = q
		}
	}
	if len(out) == 0 && firstErr != nil {
		return nil, firstErr
	}
	return out, nil
}

func parseSpark(body []byte) ([]Quote, error) {
	var doc struct {
		Spark struct {
			Result []struct {
				Symbol   string         `json:"symbol"`
				Response []yChartResult `json:"response"`
			} `json:"result"`
			Error *yError `json:"error"`
		} `json:"spark"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, fmt.Errorf("yahoo spark: %w", err)
	}
	if err := doc.Spark.Error.err(); err != nil {
		return nil, err
	}
	out := make([]Quote, 0, len(doc.Spark.Result))
	for _, r := range doc.Spark.Result {
		if len(r.Response) == 0 {
			continue
		}
		res := r.Response[0]
		q := res.Meta.quote(true)
		if q.Symbol == "" {
			q.Symbol = r.Symbol
		}
		for _, b := range res.bars() {
			q.Spark = append(q.Spark, b.Close)
			q.SparkTime = append(q.SparkTime, b.Time)
		}
		out = append(out, q)
	}
	return out, nil
}

// Chart fetches one symbol's bars over a range.
func (c *Client) Chart(ctx context.Context, symbol string, r Range) (Series, error) {
	u := fmt.Sprintf("%s/v8/finance/chart/%s?range=%s&interval=%s",
		c.Yahoo, url.PathEscape(symbol), r.Span, r.Interval)
	if r.Span == "1d" {
		u += "&includePrePost=true"
	}
	body, err := c.get(ctx, u)
	if err != nil {
		return Series{}, err
	}
	s, err := parseChart(body, r)
	if err != nil {
		return Series{}, err
	}
	s.Fetched = time.Now()
	return s, nil
}

func parseChart(body []byte, r Range) (Series, error) {
	var doc struct {
		Chart struct {
			Result []yChartResult `json:"result"`
			Error  *yError        `json:"error"`
		} `json:"chart"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return Series{}, fmt.Errorf("yahoo chart: %w", err)
	}
	if err := doc.Chart.Error.err(); err != nil {
		return Series{}, err
	}
	if len(doc.Chart.Result) == 0 {
		return Series{}, fmt.Errorf("yahoo chart: no data")
	}
	res := doc.Chart.Result[0]
	oneDay := r.Span == "1d"
	s := Series{
		Symbol: res.Meta.Symbol,
		Range:  r,
		Bars:   res.bars(),
		Hours:  res.Meta.hours(),
		Quote:  res.Meta.quote(oneDay),
	}
	if oneDay {
		s.PrevClose = s.Quote.PrevClose
		switch s.Quote.Type {
		case "EQUITY", "ETF", "MUTUALFUND":
			s.Hours = res.Meta.barHours(s.Bars)
			s.Bars, s.Extended = splitSession(s.Bars, s.Hours)
		}
	}
	return s, nil
}

// splitSession separates a day's regular-session bars from its pre-market
// and after-hours ones. Without a regular period (crypto, currencies)
// every bar is regular.
func splitSession(bars []Bar, h Hours) (regular, extended []Bar) {
	p := h.Regular
	if p.Start.IsZero() {
		return bars, nil
	}
	for _, b := range bars {
		if p.Contains(b.Time) {
			regular = append(regular, b)
		} else {
			extended = append(extended, b)
		}
	}
	return regular, extended
}

// Search looks up symbols and headlines for a query.
func (c *Client) Search(ctx context.Context, query string, quotes, news int) ([]Match, []Article, error) {
	u := fmt.Sprintf("%s/v1/finance/search?q=%s&quotesCount=%d&newsCount=%d&enableFuzzyQuery=false",
		c.Yahoo, url.QueryEscape(query), quotes, news)
	body, err := c.get(ctx, u)
	if err != nil {
		return nil, nil, err
	}
	return parseSearch(body)
}

func parseSearch(body []byte) ([]Match, []Article, error) {
	var doc struct {
		Quotes []struct {
			Symbol    string `json:"symbol"`
			ShortName string `json:"shortname"`
			LongName  string `json:"longname"`
			ExchDisp  string `json:"exchDisp"`
			TypeDisp  string `json:"typeDisp"`
			QuoteType string `json:"quoteType"`
		} `json:"quotes"`
		News []struct {
			UUID      string   `json:"uuid"`
			Title     string   `json:"title"`
			Publisher string   `json:"publisher"`
			Link      string   `json:"link"`
			Time      int64    `json:"providerPublishTime"`
			Related   []string `json:"relatedTickers"`
		} `json:"news"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, nil, fmt.Errorf("yahoo search: %w", err)
	}
	var matches []Match
	for _, q := range doc.Quotes {
		if q.Symbol == "" {
			continue
		}
		name := q.LongName
		if name == "" {
			name = q.ShortName
		}
		typ := q.TypeDisp
		if typ == "" {
			typ = q.QuoteType
		}
		matches = append(matches, Match{Symbol: q.Symbol, Name: name, Exchange: q.ExchDisp, Type: typ})
	}
	var news []Article
	for _, n := range doc.News {
		if n.Title == "" {
			continue
		}
		news = append(news, Article{
			ID: n.UUID, Title: n.Title, Publisher: n.Publisher, Link: n.Link,
			Time: time.Unix(n.Time, 0), Symbols: n.Related,
		})
	}
	return matches, news, nil
}

// Headlines fetches recent stories about symbols from Yahoo's headline
// feed, which carries a summary for each, and fills in publishers from
// search where the two agree on a story.
func (c *Client) Headlines(ctx context.Context, symbols []string) ([]Article, error) {
	if len(symbols) == 0 {
		return nil, nil
	}
	u := c.YahooFeeds + "/rss/2.0/headline?region=US&lang=en-US&s=" + symbolsParam(symbols)
	body, err := c.get(ctx, u)
	if err != nil {
		return nil, err
	}
	arts, err := parseRSS(body)
	if err != nil {
		return nil, err
	}
	if len(symbols) == 1 {
		for i := range arts {
			arts[i].Symbols = []string{symbols[0]}
		}
		// Search knows who published what; the feed does not say.
		if _, news, err := c.Search(ctx, symbols[0], 0, 20); err == nil {
			arts = mergePublishers(arts, news)
		}
	}
	sortArticles(arts)
	return arts, nil
}

// mergePublishers copies publishers and tickers from search results onto
// feed items with the same id, and adds search stories the feed lacked.
func mergePublishers(feed, search []Article) []Article {
	byID := make(map[string]Article, len(search))
	for _, a := range search {
		byID[a.ID] = a
	}
	seen := map[string]bool{}
	for i, a := range feed {
		if s, ok := byID[a.ID]; ok {
			feed[i].Publisher = s.Publisher
			if len(s.Symbols) > 0 {
				feed[i].Symbols = s.Symbols
			}
		}
		seen[a.ID] = true
	}
	for _, s := range search {
		if !seen[s.ID] {
			feed = append(feed, s)
		}
	}
	return feed
}

func sortArticles(arts []Article) {
	sort.SliceStable(arts, func(i, j int) bool { return arts[i].Time.After(arts[j].Time) })
}

// Screener names Yahoo's predefined screens.
type Screener string

// The screens the market page shows.
const (
	DayGainers  Screener = "day_gainers"
	DayLosers   Screener = "day_losers"
	MostActives Screener = "most_actives"
)

// Screen fetches one of Yahoo's predefined screens.
func (c *Client) Screen(ctx context.Context, id Screener, count int) ([]Mover, error) {
	u := fmt.Sprintf("%s/v1/finance/screener/predefined/saved?scrIds=%s&count=%d", c.Yahoo, id, count)
	body, err := c.get(ctx, u)
	if err != nil {
		return nil, err
	}
	return parseScreener(body)
}

func parseScreener(body []byte) ([]Mover, error) {
	var doc struct {
		Finance struct {
			Result []struct {
				Quotes []struct {
					Symbol        string  `json:"symbol"`
					ShortName     string  `json:"shortName"`
					LongName      string  `json:"longName"`
					DisplayName   string  `json:"displayName"`
					Exchange      string  `json:"fullExchangeName"`
					Currency      string  `json:"currency"`
					QuoteType     string  `json:"quoteType"`
					Price         float64 `json:"regularMarketPrice"`
					PrevClose     float64 `json:"regularMarketPreviousClose"`
					DayHigh       float64 `json:"regularMarketDayHigh"`
					DayLow        float64 `json:"regularMarketDayLow"`
					Volume        int64   `json:"regularMarketVolume"`
					High52        float64 `json:"fiftyTwoWeekHigh"`
					Low52         float64 `json:"fiftyTwoWeekLow"`
					MarketCap     float64 `json:"marketCap"`
					AvgVolume     int64   `json:"averageDailyVolume3Month"`
					RegularMarket int64   `json:"regularMarketTime"`
				} `json:"quotes"`
			} `json:"result"`
			Error *yError `json:"error"`
		} `json:"finance"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, fmt.Errorf("yahoo screener: %w", err)
	}
	if err := doc.Finance.Error.err(); err != nil {
		return nil, err
	}
	if len(doc.Finance.Result) == 0 {
		return nil, nil
	}
	var out []Mover
	for _, q := range doc.Finance.Result[0].Quotes {
		name := q.LongName
		if name == "" {
			name = q.DisplayName
		}
		m := Mover{
			Quote: Quote{
				Symbol: q.Symbol, Name: name, Short: q.ShortName, Exchange: q.Exchange,
				Currency: q.Currency, Type: q.QuoteType, Price: q.Price, PrevClose: q.PrevClose,
				DayHigh: q.DayHigh, DayLow: q.DayLow, Volume: q.Volume, High52: q.High52, Low52: q.Low52,
			},
			MarketCap: q.MarketCap,
			AvgVolume: q.AvgVolume,
		}
		if q.RegularMarket > 0 {
			m.Time = time.Unix(q.RegularMarket, 0)
		}
		out = append(out, m)
	}
	return out, nil
}

// Trending fetches the symbols most looked up in a region right now.
func (c *Client) Trending(ctx context.Context, region string, count int) ([]string, error) {
	u := fmt.Sprintf("%s/v1/finance/trending/%s?count=%d", c.Yahoo, url.PathEscape(region), count)
	body, err := c.get(ctx, u)
	if err != nil {
		return nil, err
	}
	return parseTrending(body)
}

func parseTrending(body []byte) ([]string, error) {
	var doc struct {
		Finance struct {
			Result []struct {
				Quotes []struct {
					Symbol string `json:"symbol"`
				} `json:"quotes"`
			} `json:"result"`
			Error *yError `json:"error"`
		} `json:"finance"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, fmt.Errorf("yahoo trending: %w", err)
	}
	if err := doc.Finance.Error.err(); err != nil {
		return nil, err
	}
	var out []string
	for _, r := range doc.Finance.Result {
		for _, q := range r.Quotes {
			if q.Symbol != "" {
				out = append(out, q.Symbol)
			}
		}
	}
	return out, nil
}

// QuoteURL is the page a browser should open for a symbol.
func QuoteURL(symbol string) string {
	return "https://finance.yahoo.com/quote/" + url.PathEscape(symbol)
}
