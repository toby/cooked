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
		n += text(v, 2+n, 0, sym+" ", th.Muted, w-4-n)
	}
	e, ok := d.news[sym]
	if ok && len(e.arts) > 0 {
		count := " " + plural(len(e.arts), "stories") + " "
		if len(e.arts) == 1 {
			count = " 1 story "
		}
		text(v, 2+n+1, 0, count, th.Faint, w-n-6)
	}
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
	d.newsSel = max(0, min(d.newsSel, len(e.arts)-1))
	o := storyOpts{focused: d.zone == zoneNews, dots: true}
	rows, first, last := d.layoutStories(e.arts, w-2, d.newsSel, o)
	sel := d.newsSel
	if !o.focused {
		sel = -1
	}
	v.hits = d.drawStoryRows(v, 1, 1, w-2, h-1, rows, first, last, sel, &v.top)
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

// wireView is the news to read, in two sections: every headline about
// everything on the watchlist, and the market's own news. The selected
// story's summary sits alongside when the screen is wide enough.
type wireView struct {
	*ui.BaseView
	hands
	d    *Desk
	top  [2]int // each section keeps its own scroll
	hits []tv.Rect
	tabs [2]tv.Rect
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
	v.hits, v.tabs = nil, [2]tv.Rect{}
	defer func() {
		v.forget()
		for _, r := range v.tabs {
			v.clickable(r)
		}
		for _, r := range v.hits {
			v.clickable(r)
		}
	}()
	if w <= 8 || h <= 2 {
		return
	}

	// The sections are named like the screens in the header, the one
	// showing in saffron, and the other dotted when it has stories that
	// came in since you last looked.
	yours, _, _ := d.wireStories()
	unseen := [2]int{d.freshIn(yours), d.freshIn(d.mkt.stories)}
	var tabs [2][]span
	tabsW := 1
	for i, name := range wireTabNames {
		attr := th.Muted
		if wireTab(i) == d.wireTab {
			attr = th.AccentStrong
		}
		tabs[i] = []span{{" " + name, attr}}
		if wireTab(i) != d.wireTab && unseen[i] > 0 {
			tabs[i] = append(tabs[i], span{" •", th.AccentStrong})
		}
		tabs[i] = append(tabs[i], span{" ", attr})
		tabsW += spansWidth(tabs[i]...)
	}
	x := 1
	if title := tracked("THE WIRE"); 2+tv.MeasureText(title)+2+tabsW <= w-1 {
		x = 2 + text(v, 2, 0, title, th.Label, w-4) + 2
	}
	for i, parts := range tabs {
		n := spansWidth(parts...)
		if x+n > w-1 {
			break // a section is named whole or not at all; tab still reaches it
		}
		spans(v, x, 0, n, parts...)
		v.tabs[i] = tv.NewRect(x, 0, n, 1)
		x += n + 1
	}

	arts, fetched, waiting := d.wireList()
	status := agoLong(fetched, d.now())
	if d.wireTab == wireYours && waiting > 0 {
		status = itoa(len(d.st.Watchlist)-waiting) + " of " + itoa(len(d.st.Watchlist)) + " in"
	}
	if sw := tv.MeasureText(status); status != "" && x+2+sw <= w-2 {
		textRight(v, 0, 0, status, th.Faint, w-2)
	}

	market := d.wireTab == wireMarket
	switch {
	case len(arts) == 0 && market && d.mkt.storiesErr != nil:
		text(v, 2, 2, "No market news right now. "+sentence(d.mkt.storiesErr), th.Down, w-4)
		return
	case len(arts) == 0 && market && waiting > 0:
		text(v, 2, 2, "Fetching the market's news.", th.Faint, w-4)
		return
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
		listW = min(w*60/100, storyGeometry(1000).headX+measure+3+22+1)
	}
	sel := &d.wireSel[d.wireTab]
	*sel = max(0, min(*sel, len(arts)-1))
	rows, first, last := d.layoutStories(arts, listW, *sel, storyOpts{focused: true, dots: true, roomy: true, tickers: true})
	v.hits = d.drawStoryRows(v, 1, 2, listW, h-2, rows, first, last, *sel, &v.top[d.wireTab])
	if preview {
		px := listW + 3
		vrule(v, px, 2, h-2, th.G.VRule, th.Rule)
		pw := min(w-px-5, measure)
		used := d.drawArticle(v, arts[*sel], px+3, 2, pw, h-3, false)
		if 2+used+1 < h {
			spans(v, px+3, 2+used+1, pw,
				span{"enter", th.Key}, span{" reads it   ", th.Faint},
				span{"o", th.Key}, span{" opens it in your browser", th.Faint})
		}
	}
}

// HandleEvent: click a section to show it; click a story to pick it, and
// again to read it.
func (v *wireView) HandleEvent(ev tv.Event) bool {
	d := v.d
	v.follow(ev)
	m, ok := tv.MouseEventData(ev)
	if !ok {
		return false
	}
	arts, _, _ := d.wireList()
	sel := &d.wireSel[d.wireTab]
	switch ev.Kind() {
	case tv.EvMouseWheel:
		if m.Wheel&tv.MwUp != 0 {
			*sel = max(*sel-1, 0)
		} else if m.Wheel&tv.MwDown != 0 {
			*sel = min(*sel+1, max(len(arts)-1, 0))
		}
		d.refresh()
		return true
	case tv.EvMouseDown:
		for i, r := range v.tabs {
			if r.Contains(m.Where) {
				d.setWireTab(wireTab(i))
				d.refresh()
				return true
			}
		}
		for i, r := range v.hits {
			if r.Contains(m.Where) && i < len(arts) {
				if *sel == i {
					d.openReader(arts[i])
				}
				*sel = i
				d.refresh()
				return true
			}
		}
	}
	return false
}

// drawArticle sets out one story in full: headline, byline, the tickers it
// touches and how they are doing, its summary, and its link, each line no
// longer than reads comfortably. onPaper draws it in a card's colours. It
// returns the rows it used.
func (d *Desk) drawArticle(w tv.TextCellWriter, a feed.Article, x, y, width, height int, onPaper bool) int {
	th := d.th
	width = min(width, measure)
	strong, body, muted, faint, link := th.Strong, th.Text, th.Muted, th.Faint, th.Link
	if onPaper {
		strong, body, muted, faint, link = th.CardStrong, th.Card, th.CardMuted, th.CardMuted, th.CardMuted.WithTextAttr(tv.AttrUnderline)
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
	var by []span
	if p := feed.Masthead(a.Publisher); p != "" {
		by = append(by, span{p, muted.WithTextAttr(tv.AttrBold)})
	}
	if !a.Time.IsZero() {
		if len(by) > 0 {
			by = append(by, span{"  " + th.G.Dot + "  ", muted})
		}
		by = append(by, span{a.Time.In(time.Local).Format("Mon Jan 2, 15:04"), muted},
			span{"  " + th.G.Dot + "  " + agoLong(a.Time, d.now()), muted})
	}
	put(flow(by, width))

	// Your tickers lead, with how they are doing; the rest are named
	// quietly after them.
	var yours, others []span
	var also []string
	for _, s := range a.Symbols {
		q, quoted := d.quotes[s]
		if !d.watching(s) && s != d.peek {
			also = append(also, s)
			continue
		}
		if len(yours) > 0 {
			yours = append(yours, span{"    ", muted})
		}
		label, attr := s, strong
		if quoted {
			label += "\u00a0" + th.Arrow(q.Change()) + "\u00a0" + pctAbs(q.ChangePct())
			attr = th.Move(q.Change())
			if onPaper {
				attr = th.CardMove(q.Change())
			}
		}
		yours = append(yours, span{label, attr})
	}
	if len(also) > 0 {
		lead := "Also "
		if len(yours) == 0 {
			lead = "About "
		}
		others = []span{{lead + strings.Join(also, ", "), faint}}
	}
	if len(yours) > 0 || len(others) > 0 {
		row++
		put(flow(yours, width))
		put(flow(others, width))
	}
	row++
	summary := a.Summary
	if summary == "" {
		summary = "No summary came with this story."
	}
	put(flow([]span{{summary, body}}, width))
	if a.Link != "" {
		row++
		put(flow([]span{{a.Link, link}}, width))
	}
	return row - y
}
