package tui

import (
	"os/exec"
	"runtime"
	"strings"
	"unicode"

	tv "altscreen.io/mosaic"

	"git.toby.sh/toby/cooked/internal/feed"
)

// Keys are declared once, as bindings, and everything that talks about
// keys reads the same declarations: the dispatcher, the footer's hints and
// the help card. Nothing on screen can advertise a key that does nothing.

type binding struct {
	primary bool     // the action this place is for: first and brightest in the footer
	keys    []string // key names, as keyName spells them; the first is shown
	show    string   // how the footer spells the keys, when not the first
	hint    string   // footer text; empty keeps it out of the footer
	title   string   // the help card's line
	run     func()
	ok      func() bool
}

func (b binding) available() bool { return b.run != nil && (b.ok == nil || b.ok()) }

// keyName spells a key event: "up", "shift+up", "ctrl+c", "enter", "a",
// "K", "?". Shift is folded into the character for printable keys.
func keyName(k tv.KeyEvent) string {
	ctrl := k.ControlKeyState&tv.KbCtrl != 0
	alt := k.ControlKeyState&tv.KbAlt != 0
	shift := k.ControlKeyState&tv.KbShift != 0
	mods := func(base string) string {
		if alt {
			base = "alt+" + base
		}
		if shift {
			base = "shift+" + base
		}
		if ctrl {
			base = "ctrl+" + base
		}
		return base
	}
	named := map[uint16]string{
		tv.KbUp: "up", tv.KbDown: "down", tv.KbLeft: "left", tv.KbRight: "right",
		tv.KbHome: "home", tv.KbEnd: "end", tv.KbPgUp: "pgup", tv.KbPgDn: "pgdn",
		tv.KbEnter: "enter", tv.KbEsc: "esc", tv.KbTab: "tab", tv.KbBack: "backspace",
		tv.KbDel: "delete", tv.KbIns: "insert",
		tv.KbF1: "f1", tv.KbF2: "f2", tv.KbF3: "f3", tv.KbF4: "f4", tv.KbF5: "f5",
	}
	if n, ok := named[k.KeyCode]; ok {
		return mods(n)
	}
	r := k.Rune
	if r == 0 && k.KeyCode != tv.KbRune {
		r = rune(k.KeyCode)
	}
	switch {
	case r == 0x7f:
		return mods("backspace")
	case r > 0 && r < 0x20:
		// Legacy Ctrl+letter arrives as its control code.
		return "ctrl+" + string(rune('a'+r-1))
	case r == ' ':
		return mods("space")
	}
	if ctrl {
		return "ctrl+" + string(unicode.ToLower(r))
	}
	if alt {
		return "alt+" + string(r)
	}
	return string(r)
}

// dispatch runs the first available binding the key matches.
func (d *Desk) dispatch(bs []binding, name string) bool {
	for _, b := range bs {
		for _, k := range b.keys {
			if k == name && b.available() {
				b.run()
				return true
			}
		}
	}
	return false
}

// keyLabel spells a binding's keys for the footer.
func (d *Desk) keyLabel(b binding) string {
	if b.show != "" {
		return b.show
	}
	return d.prettyKey(b.keys[0])
}

func (d *Desk) prettyKey(k string) string {
	ascii := d.th.G.Bar == "|"
	arrows := map[string]string{"up": "↑", "down": "↓", "left": "←", "right": "→"}
	parts := strings.Split(k, "+")
	last := parts[len(parts)-1]
	if a, ok := arrows[last]; ok && !ascii {
		last = a
	}
	pre := ""
	for _, m := range parts[:len(parts)-1] {
		switch m {
		case "ctrl":
			pre += "^"
		case "shift":
			pre += "shift+" // ⇧ is missing from many coding fonts
		case "alt":
			pre += "alt+"
		}
	}
	return pre + last
}

// hints are the bindings the footer advertises right now.
func (d *Desk) hints() []binding {
	var out []binding
	for _, b := range d.bindings() {
		if b.hint != "" && b.available() {
			out = append(out, b)
		}
	}
	return out
}

// bindings are the keys that work right now, most specific first.
func (d *Desk) bindings() []binding {
	if d.card.kind != cardNone {
		return d.card.bindings()
	}
	var bs []binding
	switch d.screen {
	case screenMarket:
		bs = append(bs, d.marketBindings()...)
	case screenWire:
		bs = append(bs, d.wireBindings()...)
	default:
		switch d.zone {
		case zoneChart:
			bs = append(bs, d.chartBindings()...)
		case zoneNews:
			bs = append(bs, d.newsBindings()...)
		}
		bs = append(bs, d.watchBindings()...)
	}
	return append(bs, d.globalBindings()...)
}

func (d *Desk) globalBindings() []binding {
	onDesk := func() bool { return d.screen == screenDesk }
	bs := []binding{
		{keys: []string{"/"}, title: "Add a stock (from anywhere)", run: func() { d.openSearch("") }},
		{keys: []string{"m"}, hint: "market", title: "The market: heat, movers, news", run: func() { d.toggle(screenMarket) }},
		{keys: []string{"n"}, hint: "wire", title: "The wire: news on your stocks and on the market", run: func() { d.toggle(screenWire) }},
		{keys: []string{"c"}, hint: "chart", title: "Cycle the chart: area, line, bars, candles", run: d.cycleStyle, ok: onDesk},
		{keys: []string{"]"}, show: "[ ]", hint: "range", title: "Next or previous chart range (or 1-8)", run: func() { d.setRange(d.rangeIdx + 1) }, ok: onDesk},
		{keys: []string{"["}, run: func() { d.setRange(d.rangeIdx - 1) }, ok: onDesk},
		{keys: []string{"r", "f5"}, title: "Refresh everything now", run: d.refreshAll},
		{keys: []string{"?", "f1"}, hint: "help", title: "This card", run: d.openHelp},
		{keys: []string{"q", "ctrl+c"}, hint: "quit", title: "Quit", run: d.quit},
	}
	for i := range feed.Ranges {
		bs = append(bs, binding{keys: []string{string(rune('1' + i))}, run: func() { d.setRange(i) }, ok: onDesk})
	}
	return bs
}

func (d *Desk) watchBindings() []binding {
	listed := func() bool { return d.peek == "" && len(d.st.Watchlist) > 0 }
	hasSym := func() bool { return d.symbol() != "" }
	inWatch := func() bool { return d.zone == zoneWatch }
	_, held := d.st.Positions[d.symbol()]
	position := "add position"
	if held {
		position = "edit position"
	}
	addHint := "add stock"
	if d.peek != "" {
		addHint = "add " + d.peek
	}
	return []binding{
		{primary: true, keys: []string{"a", "+", "/"}, hint: addHint, title: "Add a stock to your watchlist, and what you own of it", run: d.startAdd},
		{primary: true, keys: []string{"p"}, hint: position, title: "Record or change what you own of it: shares and price paid", run: d.openPosition, ok: hasSym},
		{keys: []string{"up", "k"}, show: "↑↓", hint: "pick", title: "Move through the watchlist", run: func() { d.selectIndex(d.sel - 1); d.followPeekOff() }},
		{keys: []string{"down", "j"}, run: func() { d.selectIndex(d.sel + 1); d.followPeekOff() }},
		{keys: []string{"home", "g"}, run: func() { d.selectIndex(0) }},
		{keys: []string{"end", "G"}, run: func() { d.selectIndex(len(d.st.Watchlist) - 1) }},
		{keys: []string{"pgup"}, run: func() { d.selectIndex(d.sel - d.watch.page()) }},
		{keys: []string{"pgdn"}, run: func() { d.selectIndex(d.sel + d.watch.page()) }},
		{keys: []string{"shift+up", "K"}, title: "Move the selection up the list (shift+↓ or J: down)", run: func() { d.move(-1) }, ok: listed},
		{keys: []string{"shift+down", "J"}, run: func() { d.move(1) }, ok: listed},
		{keys: []string{"x", "delete"}, hint: "remove", title: "Take it off the list (u puts it back)", run: d.remove, ok: func() bool { return listed() && inWatch() }},
		{keys: []string{"u"}, title: "Undo the last removal", run: d.restore, ok: func() bool { return d.undo != nil }},
		{keys: []string{"!"}, hint: "alert", title: "Set a price alert", run: d.openAlert, ok: hasSym},
		{keys: []string{"i"}, hint: "about", title: "About the company", run: d.openAbout, ok: hasSym},
		{keys: []string{"s"}, hint: "sort", title: "Sort the list: yours, gainers, losers, A to Z", run: d.cycleSort, ok: func() bool { return len(d.st.Watchlist) > 1 }},
		{keys: []string{"left", "h"}, run: func() { d.setRange(d.rangeIdx - 1) }, ok: inWatch},
		{keys: []string{"right", "l"}, run: func() { d.setRange(d.rangeIdx + 1) }, ok: inWatch},
		{keys: []string{"o"}, title: "Open the quote page in a browser", run: func() { d.openURL(feed.QuoteURL(d.symbol())) }, ok: func() bool { return hasSym() && d.zone != zoneNews }},
		{keys: []string{"enter"}, title: "Read its news", run: func() {
			if d.narrow && !d.showDetail {
				d.showDetail = true
				return
			}
			d.zone = zoneNews
		}, ok: func() bool { return hasSym() && inWatch() }},
		{keys: []string{"tab"}, show: "tab", hint: "focus", title: "Move between the list, chart and news", run: d.nextZone},
		{keys: []string{"shift+tab"}, run: d.prevZone},
		{keys: []string{"esc"}, run: d.back, ok: func() bool { return d.peek != "" || (d.narrow && d.showDetail) || d.zone != zoneWatch }},
	}
}

func (d *Desk) followPeekOff() { d.zone = zoneWatch }

// startAdd begins adding a stock: what you are peeking at goes straight
// on the list, otherwise the search card opens. Either way the next step
// asks whether you own any.
func (d *Desk) startAdd() {
	if d.peek != "" {
		sym := d.peek
		d.add(sym)
		d.askPosition(sym, true)
		return
	}
	d.openSearch("")
}

func (d *Desk) chartBindings() []binding {
	geomOK := func() bool { return d.detail.geom.ok }
	return []binding{
		{keys: []string{"left", "h"}, show: "←→", hint: "scrub", title: "Scrub along the chart (with shift, ten at a time)", run: func() { d.scrub(-1) }, ok: geomOK},
		{keys: []string{"right", "l"}, run: func() { d.scrub(1) }, ok: geomOK},
		{keys: []string{"shift+left", "H"}, run: func() { d.scrub(-10) }, ok: geomOK},
		{keys: []string{"shift+right", "L"}, run: func() { d.scrub(10) }, ok: geomOK},
		{keys: []string{"home"}, run: func() { d.cursor = 0 }, ok: geomOK},
		{keys: []string{"end"}, run: func() { d.cursor = max(d.detail.geom.lastCol(), 0) }, ok: geomOK},
		{keys: []string{"esc"}, run: func() {
			if d.cursor >= 0 {
				d.cursor = -1
				return
			}
			d.zone = zoneWatch
		}},
	}
}

// scrub moves the chart's crosshair, starting from the latest point.
func (d *Desk) scrub(by int) {
	g := d.detail.geom
	last := g.lastCol()
	if last < 0 {
		return
	}
	if d.cursor < 0 {
		d.cursor = last
		if by > 0 {
			return
		}
	}
	d.cursor = max(0, min(d.cursor+by, last))
}

func (d *Desk) newsBindings() []binding {
	arts := func() []feed.Article { return d.news[d.symbol()].arts }
	has := func() bool { return len(arts()) > 0 }
	cur := func() feed.Article { a := arts(); return a[min(d.newsSel, len(a)-1)] }
	return []binding{
		{keys: []string{"up", "k"}, show: "↑↓", hint: "story", title: "Move through the headlines", run: func() { d.newsSel = max(d.newsSel-1, 0) }, ok: has},
		{keys: []string{"down", "j"}, run: func() { d.newsSel = min(d.newsSel+1, len(arts())-1) }, ok: has},
		{keys: []string{"home", "g"}, run: func() { d.newsSel = 0 }, ok: has},
		{keys: []string{"end", "G"}, run: func() { d.newsSel = len(arts()) - 1 }, ok: has},
		{keys: []string{"enter"}, hint: "read", title: "Read the story's summary", run: func() { d.openReader(cur()) }, ok: has},
		{keys: []string{"o"}, hint: "open", title: "Open the story in a browser", run: func() { d.openStory(cur()) }, ok: has},
		{keys: []string{"y"}, title: "Copy the story's link", run: func() { d.copy(cur().Link, "Copied the link.") }, ok: has},
		{keys: []string{"esc"}, run: func() { d.zone = zoneWatch }},
	}
}

func (d *Desk) marketBindings() []binding {
	m := &d.mkt
	return []binding{
		{keys: []string{"up", "k"}, show: "↑↓←→", hint: "move", title: "Move through the movers and stories", run: func() { m.row = max(m.row-1, 0) }},
		{keys: []string{"down", "j"}, run: func() { m.row++; d.market.clamp() }},
		{keys: []string{"left", "h", "shift+tab"}, run: func() { m.col = (m.col + 3) % 4; d.market.clamp() }},
		{keys: []string{"right", "l", "tab"}, run: func() { m.col = (m.col + 1) % 4; d.market.clamp() }},
		{keys: []string{"enter"}, hint: "look", title: "Look closer at a mover, or read a story", run: d.market.activate, ok: d.market.hasSelection},
		{keys: []string{"a"}, hint: "add", title: "Add the mover to your watchlist", run: func() {
			if mv, ok := d.market.selectedMover(); ok {
				d.add(mv.Symbol)
			}
		}, ok: func() bool { _, ok := d.market.selectedMover(); return ok }},
		{keys: []string{"o"}, title: "Open it in a browser", run: d.market.open, ok: d.market.hasSelection},
		{keys: []string{"esc"}, run: func() { d.goTo(screenDesk) }},
	}
}

func (d *Desk) wireBindings() []binding {
	arts := func() []feed.Article { a, _, _ := d.wireList(); return a }
	has := func() bool { return len(arts()) > 0 }
	sel := &d.wireSel[d.wireTab]
	cur := func() feed.Article { a := arts(); return a[max(min(*sel, len(a)-1), 0)] }
	other := wireMarket
	if d.wireTab == wireMarket {
		other = wireYours
	}
	return []binding{
		{primary: true, keys: []string{"tab"}, hint: strings.ToLower(wireTabNames[other]), title: "Switch the wire between your stocks and the market", run: func() { d.setWireTab(other) }},
		{keys: []string{"shift+tab", "left", "right", "h", "l"}, run: func() { d.setWireTab(other) }},
		{keys: []string{"up", "k"}, show: "↑↓", hint: "story", title: "Move through the wire", run: func() { d.markSeen([]feed.Article{cur()}); *sel = max(*sel-1, 0) }, ok: has},
		{keys: []string{"down", "j"}, run: func() { d.markSeen([]feed.Article{cur()}); *sel = min(*sel+1, len(arts())-1) }, ok: has},
		{keys: []string{"pgup"}, run: func() { *sel = max(*sel-10, 0) }, ok: has},
		{keys: []string{"pgdn"}, run: func() { *sel = min(*sel+10, len(arts())-1) }, ok: has},
		{keys: []string{"home", "g"}, run: func() { *sel = 0 }, ok: has},
		{keys: []string{"end", "G"}, run: func() { *sel = len(arts()) - 1 }, ok: has},
		{keys: []string{"enter"}, hint: "read", title: "Read the story's summary", run: func() { d.openReader(cur()) }, ok: has},
		{keys: []string{"o"}, hint: "open", title: "Open the story in a browser", run: func() { d.openStory(cur()) }, ok: has},
		{keys: []string{"y"}, title: "Copy the story's link", run: func() { d.copy(cur().Link, "Copied the link.") }, ok: has},
		{keys: []string{"t"}, hint: "ticker", title: "Look at the story's first ticker", run: func() {
			if a := cur(); len(a.Symbols) > 0 {
				d.peekAt(a.Symbols[0])
			}
		}, ok: func() bool { return has() && len(cur().Symbols) > 0 }},
		{keys: []string{"esc"}, run: func() { d.goTo(screenDesk) }},
	}
}

// goTo switches screens.
func (d *Desk) goTo(s screen) {
	d.screen = s
	d.ensure(true)
}

// toggle goes to a screen, or back to the desk from it.
func (d *Desk) toggle(s screen) {
	if d.screen == s {
		d.goTo(screenDesk)
		return
	}
	d.goTo(s)
}

func (d *Desk) nextZone() {
	if d.narrow && !d.showDetail {
		d.showDetail = true
		d.zone = zoneChart
		return
	}
	d.zone = (d.zone + 1) % 3
	if d.narrow && d.zone == zoneWatch {
		d.showDetail = false
	}
}

func (d *Desk) prevZone() {
	d.zone = (d.zone + 2) % 3
	if d.narrow {
		d.showDetail = d.zone != zoneWatch
	}
}

// back steps out: from a zone to the list, from a peek to the list, from
// the narrow detail to the list.
func (d *Desk) back() {
	switch {
	case d.zone != zoneWatch:
		d.zone = zoneWatch
		d.cursor = -1
	case d.peek != "":
		d.peek = ""
		d.selAt = d.now()
	case d.narrow && d.showDetail:
		d.showDetail = false
	}
}

func (d *Desk) quit() {
	d.quitting = true
	if d.app != nil {
		d.app.Quit()
	}
}

// openURL hands a link to the system's browser.
func (d *Desk) openURL(u string) {
	if u == "" {
		return
	}
	name, args := "xdg-open", []string{u}
	switch runtime.GOOS {
	case "darwin":
		name = "open"
	case "windows":
		name, args = "rundll32", []string{"url.dll,FileProtocolHandler", u}
	}
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		d.warn("Couldn't open a browser: " + err.Error())
		return
	}
	go cmd.Wait() // reap it, so no process lingers per link
	d.say("Opened in your browser.")
}

// openStory opens a story in the browser and counts it as read.
func (d *Desk) openStory(a feed.Article) {
	d.markSeen([]feed.Article{a})
	d.read[storyKey(a)] = true
	d.openURL(a.Link)
}

// copy puts s on the clipboard.
func (d *Desk) copy(s, said string) {
	if d.app == nil || d.app.Clipboard() == nil {
		d.warn("No clipboard here.")
		return
	}
	if err := d.app.Clipboard().Write(s); err != nil {
		d.warn("Couldn't copy: " + err.Error())
		return
	}
	d.say(said)
}

// onEvent is the application's first look at every event.
func (d *Desk) onEvent(ev tv.Event) bool {
	switch e := ev.(type) {
	case tv.PasteEvent:
		if d.card.kind != cardNone {
			d.card.paste(e.Paste)
			d.refresh()
		}
		return true
	case tv.DefaultColorsEvent:
		d.th.SetBackground(e.Background)
		d.refresh()
		return true
	}
	// A click outside an open card puts it away.
	if ev.Kind() == tv.EvMouseDown && d.card.kind != cardNone {
		if m, ok := tv.MouseEventData(ev); ok && !d.card.Bounds().Contains(m.Where) {
			d.card.close()
			d.refresh()
			return true
		}
	}
	if ev.Kind() != tv.EvKeyDown && ev.Kind() != tv.EvKeyRepeat {
		return false
	}
	k, _ := tv.KeyEventData(ev)
	name := keyName(k)
	if d.card.kind != cardNone {
		d.card.key(name, k)
		d.refresh()
		return true
	}
	if d.dispatch(d.bindings(), name) {
		d.refresh()
		return true
	}
	return true
}
