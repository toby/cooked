// Package tui is cooked's terminal interface, built on mosaic.
package tui

import (
	"math"

	tv "altscreen.io/mosaic"
	"altscreen.io/mosaic/style"
)

// The look: warm ink on the terminal's own background, the way a kitchen
// pass is lit. Flour for words, ash for what supports them, soot for rules.
// Gains are basil and losses chili, and every move also carries an arrow,
// so the colours never carry meaning alone. Saffron marks where you are and
// every key you can press. Only cards paint a background: butcher paper with
// a crust-brown frame, so a background always means "this is on top".

// rgb is a colour as three bytes, so tones can be mixed.
type rgb struct{ r, g, b uint8 }

func (c rgb) color() tv.Color { return tv.RGB(c.r, c.g, c.b) }

// mix moves a toward b by t (0 = a, 1 = b).
func mix(a, b rgb, t float64) rgb {
	t = math.Max(0, math.Min(1, t))
	f := func(x, y uint8) uint8 { return uint8(math.Round(float64(x) + (float64(y)-float64(x))*t)) }
	return rgb{f(a.r, b.r), f(a.g, b.g), f(a.b, b.b)}
}

// luma is perceived brightness, 0..1.
func (c rgb) luma() float64 {
	return (0.2126*float64(c.r) + 0.7152*float64(c.g) + 0.0722*float64(c.b)) / 255
}

// tones are the colours of one look.
type tones struct {
	flour, ash, smoke, soot rgb // text, muted, faint, rules
	basil, chili            rgb // up, down
	saffron, salt, plum     rgb // accent, information, after hours
	paper, ink, crust       rgb // cards: their ground, their text, their frame
	leaf, rust, amber       rgb // up, down and keys, legible on the card
	night                   rgb // the background gradients fade into, as guessed
}

// darkTones are for a dark terminal: warm ink on its background, and cream
// butcher paper on top.
var darkTones = tones{
	flour: rgb{0xec, 0xe5, 0xd5}, ash: rgb{0x8f, 0x88, 0x7c}, smoke: rgb{0x62, 0x5c, 0x53}, soot: rgb{0x38, 0x34, 0x2f},
	basil: rgb{0x7d, 0xd8, 0x8f}, chili: rgb{0xff, 0x6b, 0x57},
	saffron: rgb{0xff, 0xb8, 0x4d}, salt: rgb{0x8a, 0xc6, 0xe6}, plum: rgb{0xc4, 0x9c, 0xf2},
	paper: rgb{0xf4, 0xea, 0xd3}, ink: rgb{0x1e, 0x1b, 0x17}, crust: rgb{0x8c, 0x6c, 0x48},
	leaf: rgb{0x2a, 0x84, 0x47}, rust: rgb{0xc0, 0x3a, 0x22}, amber: rgb{0xa8, 0x62, 0x00},
	night: rgb{0x16, 0x14, 0x12},
}

// lightTones are for a light terminal: dark ink and deeper hues on its
// background, and the cards turned over, dark paper with light ink, so
// they still read as on top.
var lightTones = tones{
	flour: rgb{0x2b, 0x27, 0x22}, ash: rgb{0x74, 0x6c, 0x60}, smoke: rgb{0x9e, 0x96, 0x89}, soot: rgb{0xd6, 0xce, 0xc0},
	basil: rgb{0x1c, 0x84, 0x45}, chili: rgb{0xcc, 0x38, 0x26},
	saffron: rgb{0xb0, 0x62, 0x00}, salt: rgb{0x1d, 0x6b, 0x96}, plum: rgb{0x76, 0x48, 0xbd},
	paper: rgb{0x2a, 0x25, 0x20}, ink: rgb{0xf1, 0xe9, 0xd8}, crust: rgb{0xa0, 0x80, 0x5a},
	leaf: rgb{0x7d, 0xd8, 0x8f}, rust: rgb{0xff, 0x7a, 0x63}, amber: rgb{0xff, 0xb8, 0x4d},
	night: rgb{0xfa, 0xf7, 0xf0},
}

// Theme is every style cooked draws with.
type Theme struct {
	Mono   bool
	Light  bool // the terminal's background is light
	forced bool // --theme chose the look
	t      tones
	bg     rgb // the terminal's background, as best known

	Text, Strong, Muted, Faint, Rule, Label tv.StyleAttr
	Up, Down, Flat, UpStrong, DownStrong    tv.StyleAttr
	Accent, AccentStrong, Key, Select       tv.StyleAttr
	Link, Info, Plum, Wordmark              tv.StyleAttr
	Field, Placeholder, Caret               tv.StyleAttr

	Card, CardMuted, CardStrong, CardFrame, CardTitle tv.StyleAttr
	CardKey, CardUp, CardDown, CardSelect, CardRule   tv.StyleAttr
	CardField, CardCaret, CardPlaceholder             tv.StyleAttr

	G Glyphs
}

// Glyphs are the symbols cooked draws with.
type Glyphs struct {
	Up, Down, Flat       string // move arrows
	Bar                  string // the selection edge
	Rule, VRule, Dot     string
	Dash, Grid           string // previous-close line, chart gridlines
	Knob, Track          string // range bars
	Open, Shut           string // market state dots
	TL, TR, BL, BR, H, V string // card frame
	Left, Right          string
}

var unicodeGlyphs = Glyphs{
	Up: "▴", Down: "▾", Flat: "·",
	Bar: "▎", Rule: "─", VRule: "│", Dot: "·",
	Dash: "╌", Grid: "┈",
	Knob: "●", Track: "━",
	Open: "●", Shut: "○",
	TL: "╭", TR: "╮", BL: "╰", BR: "╯", H: "─", V: "│",
	Left: "◂", Right: "▸",
}

var asciiGlyphs = Glyphs{
	Up: "+", Down: "-", Flat: "=",
	Bar: "|", Rule: "-", VRule: "|", Dot: ".",
	Dash: "-", Grid: ".",
	Knob: "o", Track: "-",
	Open: "*", Shut: "o",
	TL: "+", TR: "+", BL: "+", BR: "+", H: "-", V: "|",
	Left: "<", Right: ">",
}

// NewTheme builds the look. mono drops colour for weight and reverse video;
// ascii keeps every glyph to plain ASCII.
func NewTheme(mono, ascii bool) *Theme {
	th := &Theme{Mono: mono, t: darkTones, bg: darkTones.night, G: unicodeGlyphs}
	if ascii {
		th.G = asciiGlyphs
	}
	th.build()
	return th
}

// Force picks the light or dark look whatever the terminal says.
func (th *Theme) Force(light bool) {
	th.forced = true
	th.Light = light
	th.t = darkTones
	if light {
		th.t = lightTones
	}
	th.bg = th.t.night
	th.build()
}

// SetBackground tells the theme what the terminal's background really is,
// so gradients fade into it rather than into a guess, and the look suits it.
func (th *Theme) SetBackground(c tv.Color) {
	if !c.IsRGB() {
		return
	}
	r, g, b := c.RGBComponents()
	th.bg = rgb{r, g, b}
	if th.forced {
		th.build()
		return
	}
	th.Light = th.bg.luma() > 0.55
	th.t = darkTones
	if th.Light {
		th.t = lightTones
	}
	th.build()
}

func (th *Theme) build() {
	fg := func(t rgb) tv.StyleAttr { return tv.MakeStyleAttr(t.color(), tv.CDefault) }
	on := func(f, b rgb) tv.StyleAttr { return tv.MakeStyleAttr(f.color(), b.color()) }
	bold := func(a tv.StyleAttr) tv.StyleAttr { return a.WithTextAttr(tv.AttrBold) }

	th.Text = fg(th.t.flour)
	th.Strong = bold(fg(th.t.flour))
	th.Muted = fg(th.t.ash)
	th.Faint = fg(th.t.smoke)
	th.Rule = fg(th.t.soot)
	th.Label = bold(fg(th.t.ash))
	th.Up = fg(th.t.basil)
	th.Down = fg(th.t.chili)
	th.Flat = fg(th.t.ash)
	th.UpStrong = bold(fg(th.t.basil))
	th.DownStrong = bold(fg(th.t.chili))
	th.Accent = fg(th.t.saffron)
	th.AccentStrong = bold(fg(th.t.saffron))
	th.Key = fg(th.t.saffron)
	th.Select = bold(fg(th.t.saffron))
	th.Link = fg(th.t.salt).WithTextAttr(tv.AttrUnderline)
	th.Info = fg(th.t.salt)
	th.Plum = fg(th.t.plum)
	th.Wordmark = bold(fg(th.t.saffron))
	th.Field = fg(th.t.flour)
	th.Placeholder = fg(th.t.smoke).WithTextAttr(tv.AttrItalic)
	th.Caret = on(th.t.ink, th.t.saffron)

	th.Card = on(th.t.ink, th.t.paper)
	th.CardMuted = on(th.t.crust, th.t.paper)
	th.CardStrong = bold(on(th.t.ink, th.t.paper))
	th.CardFrame = on(th.t.crust, th.t.paper)
	th.CardRule = on(mix(th.t.paper, th.t.crust, 0.45), th.t.paper)
	th.CardTitle = bold(on(th.t.rust, th.t.paper))
	th.CardKey = bold(on(th.t.amber, th.t.paper))
	th.CardUp = bold(on(th.t.leaf, th.t.paper))
	th.CardDown = bold(on(th.t.rust, th.t.paper))
	th.CardSelect = bold(on(th.t.paper, th.t.ink))
	th.CardField = on(th.t.ink, mix(th.t.paper, th.t.crust, 0.18))
	th.CardCaret = on(th.t.paper, th.t.rust)
	th.CardPlaceholder = on(th.t.crust, mix(th.t.paper, th.t.crust, 0.18)).WithTextAttr(tv.AttrItalic)

	if th.Mono {
		plain := tv.MakeStyleAttr(tv.CDefault, tv.CDefault)
		b := plain.WithTextAttr(tv.AttrBold)
		dim := plain.WithTextAttr(tv.AttrDim)
		rev := plain.WithTextAttr(tv.AttrReverse)
		th.Text, th.Field, th.Flat, th.Info, th.Plum = plain, plain, plain, plain, plain
		th.Strong, th.Label, th.Up, th.UpStrong, th.Accent, th.AccentStrong = b, b, b, b, b, b
		th.Key, th.Select, th.Wordmark = b, b, b
		th.Down, th.DownStrong = plain.WithTextAttr(tv.AttrUnderline), b.WithTextAttr(tv.AttrUnderline)
		th.Muted, th.Faint, th.Rule = dim, dim, dim
		th.Link = plain.WithTextAttr(tv.AttrUnderline)
		th.Placeholder = dim.WithTextAttr(tv.AttrItalic)
		th.Caret = rev
		for _, a := range []*tv.StyleAttr{&th.Card, &th.CardMuted, &th.CardFrame, &th.CardRule, &th.CardUp, &th.CardDown, &th.CardField, &th.CardPlaceholder} {
			*a = rev
		}
		for _, a := range []*tv.StyleAttr{&th.CardStrong, &th.CardTitle, &th.CardKey} {
			*a = rev.WithTextAttr(tv.AttrBold)
		}
		th.CardSelect, th.CardCaret = plain.WithTextAttr(tv.AttrBold), plain
	}
}

// Move is the style for a change: basil up, chili down, ash for none.
func (th *Theme) Move(delta float64) tv.StyleAttr {
	switch {
	case delta > 0:
		return th.Up
	case delta < 0:
		return th.Down
	}
	return th.Flat
}

// MoveStrong is Move in bold.
func (th *Theme) MoveStrong(delta float64) tv.StyleAttr {
	switch {
	case delta > 0:
		return th.UpStrong
	case delta < 0:
		return th.DownStrong
	}
	return th.Flat.WithTextAttr(tv.AttrBold)
}

// CardMove is Move on paper.
func (th *Theme) CardMove(delta float64) tv.StyleAttr {
	switch {
	case delta > 0:
		return th.CardUp
	case delta < 0:
		return th.CardDown
	}
	return th.CardMuted
}

// Arrow is the glyph for a move.
func (th *Theme) Arrow(delta float64) string {
	switch {
	case delta > 0:
		return th.G.Up
	case delta < 0:
		return th.G.Down
	}
	return th.G.Flat
}

// Pill is a change set in a soft tinted lozenge: the hue of the move,
// faint behind it, bright in front.
func (th *Theme) Pill(delta float64) tv.StyleAttr {
	if th.Mono {
		return th.MoveStrong(delta)
	}
	hue := th.t.ash
	switch {
	case delta > 0:
		hue = th.t.basil
	case delta < 0:
		hue = th.t.chili
	}
	return tv.MakeStyleAttr(hue.color(), mix(th.bg, hue, 0.16).color())
}

// Flash is a price that just ticked: the move's hue behind it, fading back
// to nothing as fade goes from 1 to 0.
func (th *Theme) Flash(delta float64, fade float64) tv.StyleAttr {
	if th.Mono {
		if fade > 0.5 {
			return th.Strong.WithTextAttr(tv.AttrReverse)
		}
		return th.Strong
	}
	hue := th.t.basil
	if delta < 0 {
		hue = th.t.chili
	}
	if fade <= 0 {
		return th.Strong
	}
	back := mix(th.bg, hue, 0.55*fade)
	front := darkTones.ink // whichever of ink or flour reads on the flash
	if back.luma() < 0.45 {
		front = darkTones.flour
	}
	return tv.MakeStyleAttr(front.color(), back.color()).WithTextAttr(tv.AttrBold)
}

// Heat is a tile's colours for a move of pct percent: chili through the
// background to basil, saturating at ±3%. The text picks whichever of
// flour or ink reads on it.
func (th *Theme) Heat(pct float64) (tile tv.StyleAttr, faint tv.StyleAttr) {
	if th.Mono {
		if pct >= 0 {
			return th.Strong.WithTextAttr(tv.AttrReverse), th.Text.WithTextAttr(tv.AttrReverse)
		}
		return th.Text, th.Muted
	}
	t := math.Min(math.Abs(pct)/3, 1)
	base := mix(th.bg, th.t.soot, 0.8)
	hue := th.t.basil
	if pct < 0 {
		hue = th.t.chili
	}
	back := mix(base, hue, 0.12+0.7*math.Sqrt(t))
	front := darkTones.flour
	if back.luma() > 0.5 {
		front = darkTones.ink
	}
	return tv.MakeStyleAttr(front.color(), back.color()).WithTextAttr(tv.AttrBold),
		tv.MakeStyleAttr(mix(back, front, 0.7).color(), back.color())
}

// Shade is hue faded toward the background by depth (0 = full, 1 = gone),
// for the area under a chart's line.
func (th *Theme) Shade(up bool, depth float64) tv.StyleAttr {
	if th.Mono {
		return th.Text
	}
	hue := th.t.basil
	if !up {
		hue = th.t.chili
	}
	return tv.MakeStyleAttr(mix(hue, th.bg, depth).color(), tv.CDefault)
}

// Tag is a label set on the move's own colour, like the latest price
// pinned to the chart's axis.
func (th *Theme) Tag(up bool) tv.StyleAttr {
	if th.Mono {
		return th.Strong.WithTextAttr(tv.AttrReverse)
	}
	hue := th.t.basil
	if !up {
		hue = th.t.chili
	}
	return tv.MakeStyleAttr(th.t.ink.color(), hue.color()).WithTextAttr(tv.AttrBold)
}

// Band is the soft ground behind a selected story: the text's own colour,
// barely there.
func (th *Theme) Band() tv.Color {
	return mix(th.bg, th.t.flour, 0.09).color()
}

// Wash is the faint tint under a chart's line: the move's hue mixed into
// the background at alpha.
func (th *Theme) Wash(up bool, alpha float64) tv.Color {
	hue := th.t.basil
	if !up {
		hue = th.t.chili
	}
	return mix(th.bg, hue, alpha).color()
}

// Line is the chart line's own colour.
func (th *Theme) Line(up bool) tv.StyleAttr {
	if up {
		return th.UpStrong
	}
	return th.DownStrong
}

// Volume is the colour of volume bars: quiet, a little warmer when the
// interval closed up.
func (th *Theme) Volume(up bool) tv.StyleAttr {
	if th.Mono {
		return th.Muted
	}
	hue := th.t.basil
	if !up {
		hue = th.t.chili
	}
	return tv.MakeStyleAttr(mix(th.t.soot, hue, 0.35).color(), tv.CDefault)
}

// Palette dresses mosaic's own widgets in butcher paper, should any appear.
func (th *Theme) Palette() *style.Palette {
	if th.Mono {
		return &style.HighContrastPalette
	}
	on := func(f, b rgb) tv.StyleAttr { return tv.MakeStyleAttr(f.color(), b.color()) }
	b := style.NewPaletteBuilder(&style.DefaultPalette)
	for role, attr := range map[style.PaletteRole]tv.StyleAttr{
		style.PalDefault:      on(th.t.ink, th.t.paper),
		style.PalText:         on(th.t.ink, th.t.paper),
		style.PalFrame:        on(th.t.crust, th.t.paper),
		style.PalTitle:        on(th.t.rust, th.t.paper),
		style.PalTitleFocused: on(th.t.rust, th.t.paper),
		style.PalListDefault:  on(th.t.ink, th.t.paper),
		style.PalListSelected: on(th.t.rust, th.t.paper).WithTextAttr(tv.AttrBold),
		style.PalListFocused:  on(th.t.rust, th.t.paper).WithTextAttr(tv.AttrBold),
	} {
		b = b.Attr(role, attr)
	}
	return b.Build()
}
