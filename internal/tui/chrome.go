package tui

import (
	"errors"
	"strings"
	"time"

	tv "altscreen.io/mosaic"
	"altscreen.io/mosaic/ui"

	"git.toby.sh/toby/cooked/internal/feed"
)

// headerView is the top two rows: the wordmark, a tape of the markets and
// the market clock; then a rule naming the screens.
type headerView struct {
	*ui.BaseView
	hands
	d    *Desk
	tabs []tv.Rect // where each screen's name sits, for clicks
}

func newHeaderView(d *Desk) *headerView {
	v := &headerView{BaseView: ui.NewBaseView(), d: d}
	v.bind(v)
	return v
}

func (v *headerView) Draw() {
	d, th := v.d, v.d.th
	w := v.Size().X
	v.forget()
	blank(v, 0, 0, w, v.Size().Y)
	if w <= 0 {
		return
	}

	x := 1
	x += text(v, x, 0, "cooked", th.Wordmark, w-x)
	x += 2

	clock := v.clock()
	room := w - x - spansWidth(clock...) - 2
	for _, t := range tape {
		q, ok := d.quotes[t.symbol]
		if !ok {
			continue
		}
		item := v.tapeItem(t.label, q)
		iw := spansWidth(item...)
		if iw > room {
			break
		}
		spans(v, x, 0, iw, item...)
		x += iw + 3
		room -= iw + 3
	}
	spansRight(v, 0, 0, w-1, clock...)

	if v.Size().Y < 2 {
		return
	}
	hrule(v, 0, 1, w, th.G.Rule, th.Rule)
	if d.screen == screenDesk && !d.narrow {
		if bw := d.watch.Size().X; bw > 0 && th.G.Rule == "─" {
			v.SetCell(bw-1, 1, "┬", th.Rule)
		}
	}
	v.tabs = v.tabs[:0]
	tx := 2
	for i, name := range screenNames {
		label := " " + name + " "
		attr := th.Muted
		if screen(i) == d.screen {
			attr = th.AccentStrong
		}
		n := text(v, tx, 1, label, attr, w-tx)
		v.tabs = append(v.tabs, tv.NewRect(tx, 1, n, 1))
		v.clickable(tv.NewRect(tx, 1, n, 1))
		tx += n + 1
	}
}

func (v *headerView) tapeItem(label string, q feed.Quote) []span {
	th := v.d.th
	val := price(q.Price)
	if q.Symbol == "^TNX" {
		val = priceAt(q.Price, 2) + "%"
	}
	valAttr := th.Text
	if fade, up := v.d.flashFade(q.Symbol); fade > 0 {
		valAttr = th.Flash(map[bool]float64{true: 1, false: -1}[up], fade)
	}
	return []span{
		{label + " ", th.Muted},
		{val, valAttr},
		{" " + th.Arrow(q.Change()) + pctAbs(q.ChangePct()), th.Move(q.Change())},
	}
}

// pctAbs is a percentage without its sign, for use after an arrow.
func pctAbs(p float64) string {
	if p < 0 {
		p = -p
	}
	s := pct(p)
	if s[0] == '+' {
		s = s[1:]
	}
	return s
}

// clock says where the market is and when that changes.
func (v *headerView) clock() []span {
	d, th := v.d, v.d.th
	var u *feed.Unreachable
	if errors.As(d.quoteErr, &u) {
		return []span{{th.G.Shut + " ", th.Down}, {"offline", th.Down.WithTextAttr(tv.AttrBold)}}
	}
	h, ok := d.marketHours()
	if !ok {
		if d.busy() {
			return []span{{"tuning in", th.Muted}}
		}
		return nil
	}
	now := d.now()
	loc := h.Location
	if loc == nil {
		loc = newYork
	}
	local := now.In(loc).Format("15:04 MST")
	dot, word, attr, next := th.G.Open, "", th.Up, ""
	switch h.SessionAt(now) {
	case feed.SessionRegular:
		word, next = "open", "closes in "+countdown(h.Regular.End.Sub(now))
	case feed.SessionPre:
		word, attr, next = "pre-market", th.Accent, "opens in "+countdown(h.Regular.Start.Sub(now))
	case feed.SessionPost:
		word, attr, next = "after hours", th.Plum, "ends in "+countdown(h.Post.End.Sub(now))
	default:
		dot, word, attr = th.G.Shut, "closed", th.Muted
		next = "opens in " + countdown(nextOpen(h, now).Sub(now))
	}
	out := []span{{dot + " ", attr}, {word, attr.WithTextAttr(tv.AttrBold)}}
	if p, ok := sessionPeriod(h, now); ok && th.G.Track == "━" {
		// How far through the session we are, as a short rule.
		const n = 12
		done := int(float64(n) * float64(now.Sub(p.Start)) / float64(p.End.Sub(p.Start)))
		done = max(0, min(done, n))
		out = append(out, span{"  ", th.Muted},
			span{strings.Repeat("━", done), attr},
			span{strings.Repeat("─", n-done), th.Rule})
	}
	return append(out, span{"  " + next + "  ", th.Muted}, span{local, th.Text})
}

// sessionPeriod is the trading period under way, if any.
func sessionPeriod(h feed.Hours, t time.Time) (feed.Period, bool) {
	for _, p := range []feed.Period{h.Pre, h.Regular, h.Post} {
		if p.Contains(t) {
			return p, true
		}
	}
	return feed.Period{}, false
}

// nextOpen is the next regular open after t, skipping weekends. Holidays
// are not known; Yahoo's own hours put that right on the day.
func nextOpen(h feed.Hours, t time.Time) time.Time {
	loc := h.Location
	if loc == nil {
		loc = newYork
	}
	// Step in the exchange's own zone, so a day is a day across a clock
	// change wherever this machine is.
	open := h.Regular.Start.In(loc)
	for !open.After(t) || open.In(loc).Weekday() == time.Saturday || open.In(loc).Weekday() == time.Sunday {
		open = open.AddDate(0, 0, 1)
	}
	return open
}

// HandleEvent: clicking a screen's name goes there.
func (v *headerView) HandleEvent(ev tv.Event) bool {
	v.follow(ev)
	if ev.Kind() != tv.EvMouseDown {
		return false
	}
	m, _ := tv.MouseEventData(ev)
	for i, r := range v.tabs {
		if r.Contains(m.Where) {
			v.d.goTo(screen(i))
			v.d.refresh()
			return true
		}
	}
	return false
}

// footerView is the bottom row: what the keys do here, and on the right
// what just happened or how fresh things are.
type footerView struct {
	*ui.BaseView
	d *Desk
}

func newFooterView(d *Desk) *footerView {
	return &footerView{BaseView: ui.NewBaseView(), d: d}
}

var spinner = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

func (v *footerView) Draw() {
	d, th := v.d, v.d.th
	w := v.Size().X
	blank(v, 0, 0, w, 1)
	if w <= 0 {
		return
	}
	var right []span
	switch {
	case d.status != "":
		attr := th.Info
		if d.statusWarn {
			attr = th.Down
		}
		right = []span{{d.status, attr}}
	case d.busy():
		i := int(d.now().UnixMilli()/120) % len(spinner)
		if th.G.Bar == "|" {
			right = []span{{"fetching", th.Muted}}
		} else {
			right = []span{{spinner[i] + " fetching", th.Muted}}
		}
	case d.quoteErr != nil:
		right = []span{{sentence(d.quoteErr) + " Trying again shortly.", th.Down}}
	case !d.lastQuotes.IsZero():
		right = []span{{"updated " + agoLong(d.lastQuotes, d.now()), th.Faint}}
	}
	rw := spansWidth(right...)
	if rw > w-2 {
		// A long message wins the whole row; the keys can wait.
		text(v, 1, 0, right[0].s, right[0].a, w-2)
		return
	}
	spansRight(v, 0, 0, w-1, right...)

	// The place's primary actions come first and brightest; help is kept
	// at the end whatever else has to give way, so the rest stays findable.
	room := w - rw - 4
	var help *binding
	var hs []binding
	for _, b := range d.hints() {
		if b.hint == "help" {
			help = &b
			continue
		}
		hs = append(hs, b)
	}
	pairOf := func(b binding) []span {
		if b.primary {
			return []span{{d.keyLabel(b), th.AccentStrong}, {" " + b.hint, th.Text}}
		}
		return []span{{d.keyLabel(b), th.Key}, {" " + b.hint, th.Muted}}
	}
	if help != nil {
		room -= spansWidth(pairOf(*help)...) + 3
	}
	x := 1
	for _, b := range hs {
		pair := pairOf(b)
		pw := spansWidth(pair...)
		if x+pw > room {
			break
		}
		spans(v, x, 0, pw, pair...)
		x += pw + 3
	}
	if help != nil {
		pair := pairOf(*help)
		spans(v, x, 0, spansWidth(pair...), pair...)
	}
}
