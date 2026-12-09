package tui

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"

	tv "altscreen.io/mosaic"
)

// text draws s at (x, y) inside width cells and returns the cells used.
// Anything past width is clipped, never ended with an ellipsis: callers
// that might not fit wrap or drop a field instead, and clipping is only the
// floor under a terminal too narrow for either.
func text(w tv.TextCellWriter, x, y int, s string, attr tv.StyleAttr, width int) int {
	if width <= 0 || s == "" {
		return 0
	}
	return tv.DrawText(w, x, y, s, attr, tv.DrawTextOptions{MaxWidth: width})
}

// textRight draws s so it ends at x+width.
func textRight(w tv.TextCellWriter, x, y int, s string, attr tv.StyleAttr, width int) int {
	if width <= 0 || s == "" {
		return 0
	}
	n := tv.MeasureText(s)
	if n > width {
		return text(w, x, y, s, attr, width)
	}
	return tv.DrawText(w, x+width-n, y, s, attr, tv.DrawTextOptions{MaxWidth: n})
}

// textCenter draws s centred in width cells.
func textCenter(w tv.TextCellWriter, x, y int, s string, attr tv.StyleAttr, width int) int {
	n := tv.MeasureText(s)
	if n >= width {
		return text(w, x, y, s, attr, width)
	}
	return text(w, x+(width-n)/2, y, s, attr, n)
}

// span is a run of styled text.
type span struct {
	s string
	a tv.StyleAttr
}

// spans draws runs left to right from x within width, returning cells used.
func spans(w tv.TextCellWriter, x, y, width int, parts ...span) int {
	used := 0
	for _, p := range parts {
		if used >= width {
			break
		}
		used += text(w, x+used, y, p.s, p.a, width-used)
	}
	return used
}

// spansRight draws runs so the last ends at x+width.
func spansRight(w tv.TextCellWriter, x, y, width int, parts ...span) int {
	n := spansWidth(parts...)
	if n > width {
		return spans(w, x, y, width, parts...)
	}
	return spans(w, x+width-n, y, n, parts...)
}

func spansWidth(parts ...span) int {
	n := 0
	for _, p := range parts {
		n += tv.MeasureText(p.s)
	}
	return n
}

// fill paints a rectangle with attr.
func fill(w tv.TextCellWriter, x, y, width, height int, attr tv.StyleAttr) {
	for row := y; row < y+height; row++ {
		for col := x; col < x+width; col++ {
			w.SetCell(col, row, " ", attr)
		}
	}
}

// blank clears a rectangle to the terminal's own background.
func blank(w tv.TextCellWriter, x, y, width, height int) {
	fill(w, x, y, width, height, tv.MakeStyleAttr(tv.CDefault, tv.CDefault))
}

// hrule draws a horizontal rule.
func hrule(w tv.TextCellWriter, x, y, width int, glyph string, attr tv.StyleAttr) {
	for i := 0; i < width; i++ {
		w.SetCell(x+i, y, glyph, attr)
	}
}

// vrule draws a vertical rule.
func vrule(w tv.TextCellWriter, x, y, height int, glyph string, attr tv.StyleAttr) {
	for j := 0; j < height; j++ {
		w.SetCell(x, y+j, glyph, attr)
	}
}

// wrap breaks s into lines at most width cells wide, at spaces where it
// can. Words longer than a line are split; paragraphs survive as blank
// lines.
func wrap(s string, width int) []string {
	width = max(width, 1)
	var out []string
	for _, para := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		words := strings.Fields(para)
		if len(words) == 0 {
			out = append(out, "")
			continue
		}
		line := ""
		for _, word := range words {
			for tv.MeasureText(word) > width {
				if line != "" {
					out = append(out, line)
					line = ""
				}
				head := tv.FitText(word, width, "")
				if head == "" {
					head = tv.FirstGraphemeCluster(word)
				}
				out = append(out, head)
				word = word[len(head):]
			}
			switch {
			case word == "":
			case line == "":
				line = word
			case tv.MeasureText(line)+1+tv.MeasureText(word) <= width:
				line += " " + word
			default:
				out = append(out, line)
				line = word
			}
		}
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

// tracked letter-spaces a label: "NEWS" as "N E W S".
func tracked(s string) string {
	var b strings.Builder
	for i, r := range []rune(s) {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteRune(r)
	}
	return b.String()
}

const minus = "−" // U+2212: a minus as wide as the plus it stands against

// decimals is how many places a price deserves: pennies for most things,
// more for anything that trades below a couple of dollars.
func decimals(p float64) int {
	a := math.Abs(p)
	switch {
	case a == 0:
		return 2
	case a < 0.01:
		return 6
	case a < 2:
		return 4
	}
	return 2
}

// price formats a price with thousands separators.
func price(p float64) string {
	return group(strconv.FormatFloat(math.Abs(p), 'f', decimals(p), 64), p < 0)
}

// priceAt formats p with a given number of places.
func priceAt(p float64, places int) string {
	return group(strconv.FormatFloat(math.Abs(p), 'f', places, 64), p < 0)
}

// group puts commas into the integer part of a formatted number.
func group(s string, negative bool) string {
	intPart, frac := s, ""
	if i := strings.IndexByte(s, '.'); i >= 0 {
		intPart, frac = s[:i], s[i:]
	}
	var b strings.Builder
	if negative {
		b.WriteString(minus)
	}
	for i, c := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	b.WriteString(frac)
	return b.String()
}

// pct formats a percentage change with its sign.
func pct(p float64) string {
	a := math.Abs(p)
	var s string
	switch {
	case a >= 1000:
		s = group(strconv.FormatFloat(a, 'f', 0, 64), false)
	case a >= 100:
		s = strconv.FormatFloat(a, 'f', 1, 64)
	default:
		s = strconv.FormatFloat(a, 'f', 2, 64)
	}
	switch {
	case p > 0 && s != "0.00":
		return "+" + s + "%"
	case p < 0 && s != "0.00":
		return minus + s + "%"
	}
	return "0.00%"
}

// compact formats a big number: 5.11T, 802.3B, 8.80M, 12.3K.
func compact(v float64) string {
	a := math.Abs(v)
	sign := ""
	if v < 0 {
		sign = minus
	}
	unit := ""
	switch {
	case a >= 1e12:
		a, unit = a/1e12, "T"
	case a >= 1e9:
		a, unit = a/1e9, "B"
	case a >= 1e6:
		a, unit = a/1e6, "M"
	case a >= 1e4:
		a, unit = a/1e3, "K"
	default:
		return sign + group(strconv.FormatFloat(a, 'f', 0, 64), false)
	}
	places := 2
	if a >= 100 {
		places = 1
	}
	return sign + strconv.FormatFloat(a, 'f', places, 64) + unit
}

// money formats a sum of dollars: $3,515.40, or compact past a million.
func money(v float64) string { return moneyIn(v, "USD") }

// signedMoney is money with an explicit plus.
func signedMoney(v float64) string { return signedMoneyIn(v, "USD") }

// currencySigns are the currencies with a sign of their own; the rest are
// written with their code.
var currencySigns = map[string]string{"USD": "$", "EUR": "€", "GBP": "£", "JPY": "¥", "": "$"}

// moneyIn formats a sum in a currency: $3,515.40, €12.00, CAD 80.10.
func moneyIn(v float64, cur string) string {
	sign := ""
	if v < 0 {
		sign = minus
	}
	mark, ok := currencySigns[cur]
	if !ok {
		mark = cur + " "
	}
	a := math.Abs(v)
	if a >= 1e6 {
		return sign + mark + compact(a)
	}
	return sign + mark + priceAt(a, 2)
}

// signedMoneyIn is moneyIn with an explicit plus.
func signedMoneyIn(v float64, cur string) string {
	if v > 0 {
		return "+" + moneyIn(v, cur)
	}
	return moneyIn(v, cur)
}

// ago says how long ago t was, briefly: now, 4m, 2h, 3d, 5w.
func ago(t, now time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d/time.Minute))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d/time.Hour))
	case d < 14*24*time.Hour:
		return fmt.Sprintf("%dd", int(d/(24*time.Hour)))
	case d < 60*24*time.Hour:
		return fmt.Sprintf("%dw", int(d/(7*24*time.Hour)))
	}
	return t.Format("Jan 2")
}

// agoLong says it in words: "just now", "4 minutes ago".
func agoLong(t, now time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := now.Sub(t)
	plural := func(n int, unit string) string {
		if n == 1 {
			return "1 " + unit + " ago"
		}
		return fmt.Sprintf("%d %ss ago", n, unit)
	}
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return plural(int(d/time.Minute), "minute")
	case d < 24*time.Hour:
		return plural(int(d/time.Hour), "hour")
	case d < 14*24*time.Hour:
		return plural(int(d/(24*time.Hour)), "day")
	}
	return t.Format("Jan 2, 2006")
}

// countdown formats a wait: 3h 26m, 12m, 45s.
func countdown(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	switch {
	case d >= 24*time.Hour:
		days := int(d / (24 * time.Hour))
		h := int(d % (24 * time.Hour) / time.Hour)
		return fmt.Sprintf("%dd %dh", days, h)
	case d >= time.Hour:
		return fmt.Sprintf("%dh %02dm", int(d/time.Hour), int(d%time.Hour/time.Minute))
	case d >= time.Minute:
		return fmt.Sprintf("%dm", int((d+30*time.Second)/time.Minute))
	}
	return fmt.Sprintf("%ds", int(d/time.Second))
}

// shortName trims the legal tail off a company name, so "Apple Inc." reads
// as "Apple" where room is short.
func shortName(name string) string {
	tails := []string{
		", Inc.", " Inc.", " Inc", ", Inc", " Corporation", " Corp.", " Corp", " Incorporated",
		" Holdings", " Ltd.", " Ltd", " plc", " PLC", " N.V.", " S.A.", " SE", " AG",
		" Co.", " Company", " Class A", " Class B", " Class C", " Common Stock", " Limited",
		", Inc.", " Group",
	}
	for changed := true; changed; {
		changed = false
		for _, t := range tails {
			if strings.HasSuffix(name, t) && len(name) > len(t)+1 {
				name = strings.TrimSpace(strings.TrimSuffix(name, t))
				name = strings.TrimSuffix(name, ",")
				changed = true
			}
		}
	}
	return name
}

func itoa(n int) string { return strconv.Itoa(n) }

// sentence turns an error into a sentence: capitalised, with a full stop.
func sentence(err error) string {
	s := strings.TrimSpace(err.Error())
	if s == "" {
		return ""
	}
	r := []rune(s)
	r[0] = unicode.ToUpper(r[0])
	s = string(r)
	if !strings.HasSuffix(s, ".") {
		s += "."
	}
	return s
}
