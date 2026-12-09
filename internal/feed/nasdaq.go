package feed

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Profile fetches a US-listed company's facts from Nasdaq. Anything Nasdaq
// does not list (indices, crypto, most funds) comes back as an error.
func (c *Client) Profile(ctx context.Context, symbol string) (Profile, error) {
	class := "stocks"
	u := fmt.Sprintf("%s/api/quote/%s/summary?assetclass=%s", c.Nasdaq, url.PathEscape(strings.ToUpper(symbol)), class)
	body, err := c.get(ctx, u)
	if err != nil {
		return Profile{}, err
	}
	p, err := parseNasdaqSummary(body)
	if err != nil {
		return Profile{}, err
	}
	if p.Symbol == "" {
		p.Symbol = strings.ToUpper(symbol)
	}
	// The description lives elsewhere; without it the facts still stand.
	u = fmt.Sprintf("%s/api/company/%s/company-profile", c.Nasdaq, url.PathEscape(strings.ToUpper(symbol)))
	if body, err := c.get(ctx, u); err == nil {
		parseNasdaqProfile(body, &p)
	}
	return p, nil
}

func parseNasdaqProfile(body []byte, p *Profile) {
	var doc struct {
		Data map[string]struct {
			Value any `json:"value"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &doc) != nil {
		return
	}
	val := func(k string) string {
		v, ok := doc.Data[k]
		if !ok || v.Value == nil {
			return ""
		}
		return strings.TrimSpace(fmt.Sprint(v.Value))
	}
	p.Name = val("CompanyName")
	p.Description = val("CompanyDescription")
	p.Website = val("CompanyUrl")
	p.Region = val("Region")
	if p.Sector == "" {
		p.Sector = val("Sector")
	}
	if p.Industry == "" {
		p.Industry = val("Industry")
	}
}

func parseNasdaqSummary(body []byte) (Profile, error) {
	var doc struct {
		Data *struct {
			Symbol      string `json:"symbol"`
			SummaryData map[string]struct {
				Label string `json:"label"`
				Value any    `json:"value"`
			} `json:"summaryData"`
		} `json:"data"`
		Status struct {
			RCode int `json:"rCode"`
		} `json:"status"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return Profile{}, fmt.Errorf("nasdaq: %w", err)
	}
	if doc.Data == nil || len(doc.Data.SummaryData) == 0 {
		return Profile{}, fmt.Errorf("nasdaq: no summary")
	}
	val := func(key string) string {
		v, ok := doc.Data.SummaryData[key]
		if !ok || v.Value == nil {
			return ""
		}
		s := strings.TrimSpace(fmt.Sprint(v.Value))
		if s == "N/A" || s == "--" {
			return ""
		}
		return s
	}
	p := Profile{
		Symbol:     doc.Data.Symbol,
		Sector:     val("Sector"),
		Industry:   val("Industry"),
		Exchange:   val("Exchange"),
		MarketCap:  number(val("MarketCap")),
		Target:     number(val("OneYrTarget")),
		Dividend:   number(val("AnnualizedDividend")),
		Yield:      number(val("Yield")),
		ExDividend: val("ExDividendDate"),
		PayDate:    val("DividendPaymentDate"),
	}
	return p, nil
}

// number reads "$5,111,840,340,320", "0.31%" or "1.08" as a float; anything
// else is zero.
func number(s string) float64 {
	s = strings.NewReplacer("$", "", ",", "", "%", "", " ", "").Replace(s)
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return f
}

// Earnings fetches who reports on a day, biggest companies first.
func (c *Client) Earnings(ctx context.Context, day time.Time) ([]Earning, error) {
	u := fmt.Sprintf("%s/api/calendar/earnings?date=%s", c.Nasdaq, day.Format("2006-01-02"))
	body, err := c.get(ctx, u)
	if err != nil {
		return nil, err
	}
	return parseEarnings(body)
}

func parseEarnings(body []byte) ([]Earning, error) {
	var doc struct {
		Data *struct {
			Rows []struct {
				Symbol    string `json:"symbol"`
				Name      string `json:"name"`
				Time      string `json:"time"`
				MarketCap string `json:"marketCap"`
				Forecast  string `json:"epsForecast"`
				Quarter   string `json:"fiscalQuarterEnding"`
			} `json:"rows"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, fmt.Errorf("nasdaq earnings: %w", err)
	}
	if doc.Data == nil {
		return nil, nil
	}
	out := make([]Earning, 0, len(doc.Data.Rows))
	for _, r := range doc.Data.Rows {
		when := ""
		switch r.Time {
		case "time-pre-market":
			when = "before open"
		case "time-after-hours":
			when = "after close"
		}
		out = append(out, Earning{
			Symbol: r.Symbol, Name: r.Name, When: when,
			MarketCap: number(r.MarketCap), Forecast: strings.TrimSpace(r.Forecast), Quarter: r.Quarter,
		})
	}
	sortEarnings(out)
	return out, nil
}

func sortEarnings(es []Earning) {
	// Insertion sort keeps equal caps in Nasdaq's order; lists are short.
	for i := 1; i < len(es); i++ {
		for j := i; j > 0 && es[j].MarketCap > es[j-1].MarketCap; j-- {
			es[j], es[j-1] = es[j-1], es[j]
		}
	}
}
