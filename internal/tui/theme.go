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

var (
	toneFlour   = rgb{0xec, 0xe5, 0xd5}
	toneAsh     = rgb{0x8f, 0x88, 0x7c}
	toneSmoke   = rgb{0x62, 0x5c, 0x53}
	toneSoot    = rgb{0x38, 0x34, 0x2f}
	toneBasil   = rgb{0x7d, 0xd8, 0x8f}
	toneChili   = rgb{0xff, 0x6b, 0x57}
	toneSaffron = rgb{0xff, 0xb8, 0x4d}
	toneSalt    = rgb{0x8a, 0xc6, 0xe6}
	tonePlum    = rgb{0xc4, 0x9c, 0xf2}
	tonePaper   = rgb{0xf4, 0xea, 0xd3}
	toneInk     = rgb{0x1e, 0x1b, 0x17}
	toneCrust   = rgb{0x8c, 0x6c, 0x48}
	// Darker siblings that stay legible on paper.
	toneLeaf  = rgb{0x2a, 0x84, 0x47}
	toneRust  = rgb{0xc0, 0x3a, 0x22}
	toneAmber = rgb{0xa8, 0x62, 0x00}
	// The background gradients fade into when the terminal does not say.
	toneNight = rgb{0x16, 0x14, 0x12}
)

// Theme is every style cooked draws with.
type Theme struct {
	Mono bool
	bg   rgb // the terminal's background, as best known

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
	th := &Theme{Mono: mono, bg: toneNight, G: unicodeGlyphs}
	if ascii {
		th.G = asciiGlyphs
	}
	th.build()
	return th
}

// SetBackground tells the theme what the terminal's background really is,
// so gradients fade into it rather than into a guess.
func (th *Theme) SetBackground(c tv.Color) {
	if !c.IsRGB() {
		return
	}
	r, g, b := c.RGBComponents()
	th.bg = rgb{r, g, b}
}

func (th *Theme) build() {
	fg := func(t rgb) tv.StyleAttr { return tv.MakeStyleAttr(t.color(), tv.CDefault) }
	on := func(f, b rgb) tv.StyleAttr { return tv.MakeStyleAttr(f.color(), b.color()) }
	bold := func(a tv.StyleAttr) tv.StyleAttr { return a.WithTextAttr(tv.AttrBold) }

	th.Text = fg(toneFlour)
	th.Strong = bold(fg(toneFlour))
	th.Muted = fg(toneAsh)
	th.Faint = fg(toneSmoke)
	th.Rule = fg(toneSoot)
	th.Label = bold(fg(toneAsh))
	th.Up = fg(toneBasil)
	th.Down = fg(toneChili)
	th.Flat = fg(toneAsh)
	th.UpStrong = bold(fg(toneBasil))
	th.DownStrong = bold(fg(toneChili))
	th.Accent = fg(toneSaffron)
	th.AccentStrong = bold(fg(toneSaffron))
	th.Key = fg(toneSaffron)
	th.Select = bold(fg(toneSaffron))
	th.Link = fg(toneSalt).WithTextAttr(tv.AttrUnderline)
	th.Info = fg(toneSalt)
	th.Plum = fg(tonePlum)
	th.Wordmark = bold(fg(toneSaffron))
	th.Field = fg(toneFlour)
	th.Placeholder = fg(toneSmoke).WithTextAttr(tv.AttrItalic)
	th.Caret = on(toneInk, toneSaffron)

	th.Card = on(toneInk, tonePaper)
	th.CardMuted = on(toneCrust, tonePaper)
	th.CardStrong = bold(on(toneInk, tonePaper))
	th.CardFrame = on(toneCrust, tonePaper)
	th.CardRule = on(mix(tonePaper, toneCrust, 0.45), tonePaper)
	th.CardTitle = bold(on(toneRust, tonePaper))
	th.CardKey = bold(on(toneAmber, tonePaper))
	th.CardUp = bold(on(toneLeaf, tonePaper))
	th.CardDown = bold(on(toneRust, tonePaper))
	th.CardSelect = bold(on(tonePaper, toneInk))
	th.CardField = on(toneInk, mix(tonePaper, toneCrust, 0.18))
	th.CardCaret = on(tonePaper, toneRust)
	th.CardPlaceholder = on(toneCrust, mix(tonePaper, toneCrust, 0.18)).WithTextAttr(tv.AttrItalic)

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
	hue := toneAsh
	switch {
	case delta > 0:
		hue = toneBasil
	case delta < 0:
		hue = toneChili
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
	hue := toneBasil
	if delta < 0 {
		hue = toneChili
	}
	if fade <= 0 {
		return th.Strong
	}
	back := mix(th.bg, hue, 0.55*fade)
	front := mix(toneFlour, toneInk, fade*0.9)
	if back.luma() < 0.45 {
		front = toneFlour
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
	base := mix(th.bg, toneSoot, 0.8)
	hue := toneBasil
	if pct < 0 {
		hue = toneChili
	}
	back := mix(base, hue, 0.12+0.7*math.Sqrt(t))
	front := toneFlour
	if back.luma() > 0.5 {
		front = toneInk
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
	hue := toneBasil
	if !up {
		hue = toneChili
	}
	return tv.MakeStyleAttr(mix(hue, th.bg, depth).color(), tv.CDefault)
}

// Tag is a label set on the move's own colour, like the latest price
// pinned to the chart's axis.
func (th *Theme) Tag(up bool) tv.StyleAttr {
	if th.Mono {
		return th.Strong.WithTextAttr(tv.AttrReverse)
	}
	hue := toneBasil
	if !up {
		hue = toneChili
	}
	return tv.MakeStyleAttr(toneInk.color(), hue.color()).WithTextAttr(tv.AttrBold)
}

// Wash is the faint tint under a chart's line: the move's hue mixed into
// the background at alpha.
func (th *Theme) Wash(up bool, alpha float64) tv.Color {
	hue := toneBasil
	if !up {
		hue = toneChili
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
	hue := toneBasil
	if !up {
		hue = toneChili
	}
	return tv.MakeStyleAttr(mix(toneSoot, hue, 0.35).color(), tv.CDefault)
}

// Palette dresses mosaic's own widgets in butcher paper, should any appear.
func (th *Theme) Palette() *style.Palette {
	if th.Mono {
		return &style.HighContrastPalette
	}
	on := func(f, b rgb) tv.StyleAttr { return tv.MakeStyleAttr(f.color(), b.color()) }
	b := style.NewPaletteBuilder(&style.DefaultPalette)
	for role, attr := range map[style.PaletteRole]tv.StyleAttr{
		style.PalDefault:      on(toneInk, tonePaper),
		style.PalText:         on(toneInk, tonePaper),
		style.PalFrame:        on(toneCrust, tonePaper),
		style.PalTitle:        on(toneRust, tonePaper),
		style.PalTitleFocused: on(toneRust, tonePaper),
		style.PalListDefault:  on(toneInk, tonePaper),
		style.PalListSelected: on(toneRust, tonePaper).WithTextAttr(tv.AttrBold),
		style.PalListFocused:  on(toneRust, tonePaper).WithTextAttr(tv.AttrBold),
	} {
		b = b.Attr(role, attr)
	}
	return b.Build()
}
