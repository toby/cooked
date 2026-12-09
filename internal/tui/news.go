package tui

import (
	"strings"
	"time"

	tv "altscreen.io/mosaic"
	"altscreen.io/mosaic/ui"

	"git.toby.sh/toby/cooked/internal/feed"
)

// flow wraps styled runs into lines no wider than width, breaking between
// words and keeping each word's style. Runs of spaces between words are
// kept, so separators keep their width; at a break they are dropped.
// Nothing is cut: a line too long simply continues on the next.
func flow(parts []span, width int) [][]span {
	width = max(width, 1)
	var lines [][]span
	var line []span
	used := 0
	push := func(s string, a tv.StyleAttr) {
		if n := len(line); n > 0 && line[n-1].a == a {
			line[n-1].s += s
		} else {
			line = append(line, span{s, a})
		}
		used += tv.MeasureText(s)
	}
	gap, gapAttr := 0, tv.StyleAttr{}
	for _, p := range parts {
		rest := p.s
		for rest != "" {
			if c := rest[0]; c == ' ' || c == '\t' || c == '\n' {
				gap++
				gapAttr = p.a
				rest = rest[1:]
				continue
			}
			end := strings.IndexAny(rest, " \t\n")
			if end < 0 {
				end = len(rest)
			}
			word := rest[:end]
			rest = rest[end:]
			ww := tv.MeasureText(word)
			if used > 0 && used+gap+ww > width {
				lines = append(lines, line)
				line, used = nil, 0
			}
			if used > 0 && gap > 0 {
				push(strings.Repeat(" ", gap), gapAttr)
			}
			gap = 0
			for ww > width-used { // a word longer than a line breaks where it must
				head := tv.FitText(word, width-used, "")
				if head == "" {
					if used == 0 {
						head = tv.FirstGraphemeCluster(word)
					} else {
						lines = append(lines, line)
						line, used = nil, 0
						continue
					}
				}
				push(head, p.a)
				lines = append(lines, line)
				line, used = nil, 0
				word = word[len(head):]
				ww = tv.MeasureText(word)
			}
			if word != "" {
				push(word, p.a)
			}
		}
	}
	if len(line) > 0 {
		lines = append(lines, line)
	}
	return lines
}

// story is one article laid out for a list.
type story struct {
	index int
	lines [][]span
}

// layoutStories lays out headlines: when it was, the title, who wrote it,
// and the tickers it is about, wrapped under the title.
func (d *Desk) layoutStories(arts []feed.Article, width int, tickers bool) []story {
	th := d.th
	out := make([]story, 0, len(arts))
	for i, a := range arts {
		parts := []span{{a.Title, th.Text}}
		if a.Publisher != "" {
			parts = append(parts, span{"  " + a.Publisher, th.Info})
		}
		if tickers {
			for j, s := range a.Symbols {
				if j >= 4 {
					break
				}
				attr := th.Faint
				label := s
				if q, ok := d.quotes[s]; ok {
					attr = th.Move(q.Change())
					label = s + " " + th.Arrow(q.Change()) + pctAbs(q.ChangePct())
				}
				sep := "  "
				if j > 0 {
					sep = "   "
				}
				parts = append(parts, span{sep + strings.ReplaceAll(label, " ", " "), attr})
			}
		}
		out = append(out, story{index: i, lines: flow(parts, width)})
	}
	return out
}

// drawStories draws a list of laid-out stories from the one at *top, keeping
// sel in view, and returns where each visible story landed.
func (d *Desk) drawStories(w tv.TextCellWriter, x, y, width, height int, arts []feed.Article, stories []story, sel int, top *int, focused, dots bool) []tv.Rect {
	th := d.th
	if len(stories) == 0 || height <= 0 {
		return nil
	}
	sel = max(0, min(sel, len(stories)-1))
	// Scroll so the selection is wholly in view.
	if sel < *top {
		*top = sel
	}
	for {
		rows := 0
		for i := *top; i <= sel; i++ {
			rows += len(stories[i].lines)
		}
		if rows <= height || *top >= sel {
			break
		}
		*top++
	}
	*top = max(0, min(*top, len(stories)-1))

	hits := make([]tv.Rect, len(stories))
	row := y
	now := d.now()
	for i := *top; i < len(stories) && row < y+height; i++ {
		s := stories[i]
		a := arts[s.index]
		on := i == sel && focused
		for j, line := range s.lines {
			if row >= y+height {
				break
			}
			if on {
				w.SetCell(x, row, th.G.Bar, th.Accent)
			}
			if j == 0 {
				when := ago(a.Time, now)
				textRight(w, x+1, row, when, th.Faint, 4)
				if dots && d.fresh(a) {
					// New since you looked: a dot ahead of the time.
					dx := x + 4 - tv.MeasureText(when)
					if dx <= x {
						dx = x + 5
					}
					w.SetCell(dx, row, "•", th.AccentStrong)
				}
			}
			if on {
				for k := range line {
					if line[k].a == th.Text {
						line[k].a = th.Strong
					}
				}
			}
			spans(w, x+6, row, width-6, line...)
			row++
		}
		hits[i] = tv.NewRect(x, row-len(s.lines), width, len(s.lines))
	}
	return hits
}

// newsView is the desk's headlines for the selected symbol.
type newsView struct {
	*ui.BaseView
	hands
	d    *Desk
	top  int
	hits []tv.Rect
	sym  string
}

func newNewsView(d *Desk) *newsView {
	v := &newsView{BaseView: ui.NewBaseView(), d: d}
	v.bind(v)
	return v
}

func (v *newsView) Draw() {
	d, th := v.d, v.d.th
	w, h := v.Size().X, v.Size().Y
	blank(v, 0, 0, w, h)
	if w <= 4 || h <= 1 {
		return
	}
	sym := d.symbol()
	if sym != v.sym {
		v.top, v.sym = 0, sym
	}
	hrule(v, 0, 0, w, th.G.Rule, th.Rule)
	label := th.Label
	if d.zone == zoneNews {
		label = th.AccentStrong
	}
	n := text(v, 2, 0, " "+tracked("NEWS")+" ", label, w-4)
	if sym != "" {
		text(v, 2+n, 0, sym+" ", th.Muted, w-4-n)
	}
	e, ok := d.news[sym]
	switch {
	case sym == "":
		return
	case !ok && d.inflight["news:"+sym]:
		text(v, 2, 2, "Fetching headlines.", th.Faint, w-4)
		return
	case ok && e.err != nil && len(e.arts) == 0:
		text(v, 2, 2, "No news right now: "+e.err.Error()+".", th.Down, w-4)
		return
	case ok && len(e.arts) == 0:
		text(v, 2, 2, "Nothing new about "+sym+".", th.Muted, w-4)
		return
	case !ok:
		return
	}
	if !e.fetched.IsZero() {
		textRight(v, 0, 0, " "+agoLong(e.fetched, d.now())+" ", th.Faint, w-2)
	}
	stories := d.layoutStories(e.arts, w-8, false)
	d.newsSel = max(0, min(d.newsSel, len(stories)-1))
	v.hits = d.drawStories(v, 1, 1, w-2, h-1, e.arts, stories, d.newsSel, &v.top, d.zone == zoneNews, true)
	v.forget()
	for _, r := range v.hits {
		v.clickable(r)
	}
}

// HandleEvent: click a story to pick it, click it again to read it.
func (v *newsView) HandleEvent(ev tv.Event) bool {
	d := v.d
	v.follow(ev)
	m, ok := tv.MouseEventData(ev)
	if !ok {
		return false
	}
	arts := d.news[d.symbol()].arts
	switch ev.Kind() {
	case tv.EvMouseWheel:
		d.zone = zoneNews
		if m.Wheel&tv.MwUp != 0 {
			d.newsSel = max(d.newsSel-1, 0)
		} else if m.Wheel&tv.MwDown != 0 {
			d.newsSel = min(d.newsSel+1, max(len(arts)-1, 0))
		}
		d.refresh()
		return true
	case tv.EvMouseDown:
		for i, r := range v.hits {
			if r.Contains(m.Where) && i < len(arts) {
				if d.zone == zoneNews && d.newsSel == i {
					d.openReader(arts[i])
				}
				d.zone, d.newsSel = zoneNews, i
				d.refresh()
				return true
			}
		}
		d.zone = zoneNews
		d.refresh()
		return true
	}
	return false
}

// wireView is every headline about everything on the watchlist, with the
// selected story's summary alongside when the screen is wide enough.
type wireView struct {
	*ui.BaseView
	hands
	d    *Desk
	top  int
	hits []tv.Rect
}

func newWireView(d *Desk) *wireView {
	v := &wireView{BaseView: ui.NewBaseView(), d: d}
	v.bind(v)
	return v
}

func (v *wireView) Draw() {
	d, th := v.d, v.d.th
	w, h := v.Size().X, v.Size().Y
	blank(v, 0, 0, w, h)
	if w <= 8 || h <= 2 {
		return
	}
	text(v, 2, 0, tracked("THE WIRE"), th.AccentStrong, w-4)
	arts, fetched, waiting := d.wireStories()
	sub := "headlines on everything you watch"
	if waiting > 0 {
		sub += ", " + itoa(len(d.st.Watchlist)-waiting) + " of " + itoa(len(d.st.Watchlist)) + " in"
	} else if !fetched.IsZero() {
		sub += ", " + agoLong(fetched, d.now())
	}
	text(v, 2+tv.MeasureText(tracked("THE WIRE"))+3, 0, sub, th.Faint, w-20)
	switch {
	case len(arts) == 0 && waiting > 0:
		text(v, 2, 2, "Listening to the wire.", th.Faint, w-4)
		return
	case len(arts) == 0:
		text(v, 2, 2, "Nothing on the wire yet.", th.Muted, w-4)
		return
	}
	listW := w - 2
	preview := w >= 110
	if preview {
		listW = w * 58 / 100
	}
	stories := d.layoutStories(arts, listW-8, true)
	d.wireSel = max(0, min(d.wireSel, len(arts)-1))
	v.hits = d.drawStories(v, 1, 2, listW, h-2, arts, stories, d.wireSel, &v.top, true, true)
	v.forget()
	for _, r := range v.hits {
		v.clickable(r)
	}
	if preview {
		px := listW + 2
		vrule(v, px, 2, h-2, th.G.VRule, th.Rule)
		d.drawArticle(v, arts[d.wireSel], px+3, 2, w-px-5, h-2, false)
	}
}

// HandleEvent: click picks, click again reads.
func (v *wireView) HandleEvent(ev tv.Event) bool {
	d := v.d
	v.follow(ev)
	m, ok := tv.MouseEventData(ev)
	if !ok {
		return false
	}
	arts, _, _ := d.wireStories()
	switch ev.Kind() {
	case tv.EvMouseWheel:
		if m.Wheel&tv.MwUp != 0 {
			d.wireSel = max(d.wireSel-1, 0)
		} else if m.Wheel&tv.MwDown != 0 {
			d.wireSel = min(d.wireSel+1, max(len(arts)-1, 0))
		}
		d.refresh()
		return true
	case tv.EvMouseDown:
		for i, r := range v.hits {
			if r.Contains(m.Where) && i < len(arts) {
				if d.wireSel == i {
					d.openReader(arts[i])
				}
				d.wireSel = i
				d.refresh()
				return true
			}
		}
	}
	return false
}

// drawArticle sets out one story in full: headline, byline, the tickers it
// touches and how they are doing, its summary, and its link. onPaper draws
// it in a card's colours.
func (d *Desk) drawArticle(w tv.TextCellWriter, a feed.Article, x, y, width, height int, onPaper bool) int {
	th := d.th
	strong, text_, muted, info, link := th.Strong, th.Text, th.Muted, th.Info, th.Link
	if onPaper {
		strong, text_, muted, info, link = th.CardStrong, th.Card, th.CardMuted, th.CardMuted, th.CardMuted.WithTextAttr(tv.AttrUnderline)
	}
	row := y
	put := func(lines [][]span) {
		for _, l := range lines {
			if row >= y+height {
				return
			}
			spans(w, x, row, width, l...)
			row++
		}
	}
	put(flow([]span{{a.Title, strong}}, width))
	row++
	by := []span{}
	if a.Publisher != "" {
		by = append(by, span{a.Publisher, info.WithTextAttr(tv.AttrBold)})
	}
	if !a.Time.IsZero() {
		if len(by) > 0 {
			by = append(by, span{"  " + th.G.Dot + "  ", muted})
		}
		by = append(by, span{a.Time.In(time.Local).Format("Mon Jan 2, 15:04") + " (" + agoLong(a.Time, d.now()) + ")", muted})
	}
	put(flow(by, width))
	if len(a.Symbols) > 0 {
		var ts []span
		for i, s := range a.Symbols {
			if i > 0 {
				ts = append(ts, span{"   ", muted})
			}
			attr := strong
			label := s
			if q, ok := d.quotes[s]; ok {
				label += " " + th.Arrow(q.Change()) + pctAbs(q.ChangePct())
				attr = th.Move(q.Change())
				if onPaper {
					attr = th.CardMove(q.Change())
				}
			}
			ts = append(ts, span{strings.ReplaceAll(label, " ", " "), attr})
		}
		put(flow(ts, width))
	}
	row++
	summary := a.Summary
	if summary == "" {
		summary = "No summary came with this story. o opens it in your browser."
	}
	put(flow([]span{{summary, text_}}, width))
	row++
	if a.Link != "" {
		put(flow([]span{{a.Link, link}}, width))
	}
	return row - y
}
