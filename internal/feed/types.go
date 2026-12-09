// Package feed fetches what cooked shows: quotes, charts, news, movers and
// company facts, from public endpoints that need no account or key.
//
// Yahoo Finance carries most of it (spark for many quotes in one call,
// chart for one symbol's history, search for symbols and headlines, the
// headline RSS for summaries, and the predefined screeners for movers).
// Nasdaq fills in company facts and the earnings calendar. The market's
// own news comes from the business desks' public feeds: CNBC, MarketWatch,
// the Wall Street Journal and the Federal Reserve. Every source is
// unofficial, so each parser is lenient: a missing field is a zero value,
// never an error.
package feed

import "time"

// Session is where the market is in its day.
type Session int

const (
	// SessionUnknown means no trading periods came back.
	SessionUnknown Session = iota
	// SessionPre is pre-market trading.
	SessionPre
	// SessionRegular is the regular session.
	SessionRegular
	// SessionPost is after-hours trading.
	SessionPost
	// SessionClosed is outside every period.
	SessionClosed
)

func (s Session) String() string {
	switch s {
	case SessionPre:
		return "pre-market"
	case SessionRegular:
		return "open"
	case SessionPost:
		return "after hours"
	case SessionClosed:
		return "closed"
	}
	return "unknown"
}

// Period is one trading window.
type Period struct {
	Start, End time.Time
}

// Contains reports whether t falls inside the period.
func (p Period) Contains(t time.Time) bool {
	return !p.Start.IsZero() && !t.Before(p.Start) && t.Before(p.End)
}

// Hours are an exchange's trading windows for the current day.
type Hours struct {
	Pre, Regular, Post Period
	Location           *time.Location
}

// SessionAt says where the market is at t.
func (h Hours) SessionAt(t time.Time) Session {
	switch {
	case h.Regular.Start.IsZero():
		return SessionUnknown
	case h.Pre.Contains(t):
		return SessionPre
	case h.Regular.Contains(t):
		return SessionRegular
	case h.Post.Contains(t):
		return SessionPost
	}
	return SessionClosed
}

// Quote is the latest price of one symbol, with its day so far.
type Quote struct {
	Symbol   string
	Name     string // the long name where there is one
	Short    string // the short name
	Exchange string
	Currency string
	Type     string // EQUITY, ETF, INDEX, CRYPTOCURRENCY, FUTURE, CURRENCY…

	Price     float64
	PrevClose float64
	DayHigh   float64
	DayLow    float64
	Volume    int64
	High52    float64
	Low52     float64
	Time      time.Time // when Price traded

	Hours Hours

	// Intraday closes for a sparkline, oldest first; gaps are dropped.
	Spark     []float64
	SparkTime []time.Time
}

// Change is the move since the previous close.
func (q Quote) Change() float64 {
	if q.PrevClose == 0 {
		return 0
	}
	return q.Price - q.PrevClose
}

// ChangePct is Change as a percentage of the previous close.
func (q Quote) ChangePct() float64 {
	if q.PrevClose == 0 {
		return 0
	}
	return (q.Price - q.PrevClose) / q.PrevClose * 100
}

// Label is the friendliest name there is.
func (q Quote) Label() string {
	if q.Name != "" {
		return q.Name
	}
	if q.Short != "" {
		return q.Short
	}
	return q.Symbol
}

// Bar is one interval of a chart.
type Bar struct {
	Time                   time.Time
	Open, High, Low, Close float64
	Volume                 int64
}

// Series is a symbol's history over one range.
type Series struct {
	Symbol string
	Range  Range
	Bars   []Bar
	// Extended holds a day's pre-market and after-hours bars, kept apart
	// from the regular session's.
	Extended  []Bar
	PrevClose float64 // the close before the first bar, for 1D only
	Hours     Hours
	Quote     Quote // what the chart's meta says about the latest price
	Fetched   time.Time
}

// Range is a chart's span and the interval of its bars.
type Range struct {
	Label    string // what the tabs show
	Span     string // Yahoo's range parameter
	Interval string // Yahoo's interval parameter
}

// Ranges are the spans a chart can show, shortest first.
var Ranges = []Range{
	{"1D", "1d", "5m"},
	{"5D", "5d", "15m"},
	{"1M", "1mo", "60m"},
	{"6M", "6mo", "1d"},
	{"YTD", "ytd", "1d"},
	{"1Y", "1y", "1d"},
	{"5Y", "5y", "1wk"},
	{"MAX", "max", "1mo"},
}

// LastExtended is the latest bar outside the regular session, if the
// market is past its close or not yet open; ok is false during the session
// or when there is none.
func (s Series) LastExtended() (Bar, bool) {
	if len(s.Extended) == 0 {
		return Bar{}, false
	}
	b := s.Extended[len(s.Extended)-1]
	if len(s.Bars) > 0 && !b.Time.After(s.Bars[len(s.Bars)-1].Time) {
		return Bar{}, false
	}
	return b, true
}

// Intraday reports whether the range's bars are shorter than a day.
func (r Range) Intraday() bool {
	switch r.Interval {
	case "1d", "5d", "1wk", "1mo", "3mo":
		return false
	}
	return true
}

// Article is a headline and what it is about.
type Article struct {
	ID        string
	Title     string
	Publisher string
	Link      string
	Summary   string
	Time      time.Time
	Symbols   []string // tickers the story is tagged with
}

// Match is a symbol search result.
type Match struct {
	Symbol   string
	Name     string
	Exchange string
	Type     string // Equity, ETF, Index, Cryptocurrency…
}

// Mover is a row of a screener: a quote with the size of the company.
type Mover struct {
	Quote
	MarketCap float64
	AvgVolume int64
}

// Profile is what Nasdaq knows about a US-listed company.
type Profile struct {
	Symbol      string
	Sector      string
	Industry    string
	MarketCap   float64
	Target      float64 // one-year analyst target
	Dividend    float64 // annualised
	Yield       float64 // percent
	ExDividend  string
	PayDate     string
	Exchange    string
	Name        string
	Description string
	Website     string
	Region      string
}

// Earning is one company reporting on a day.
type Earning struct {
	Symbol    string
	Name      string
	When      string // "before open", "after close" or ""
	MarketCap float64
	Forecast  string // consensus EPS, as Nasdaq writes it
	Quarter   string
}
