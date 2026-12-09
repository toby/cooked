package tui

import (
	"strings"

	tv "altscreen.io/mosaic"
)

// field is a one-line text input: a cursor, the usual readline keys, and
// paste.
type field struct {
	text   []rune
	cursor int
	accept func(r rune) bool // nil takes anything printable
}

func (f *field) String() string { return string(f.text) }

func (f *field) Set(s string) {
	f.text = []rune(s)
	f.cursor = len(f.text)
}

// Insert types s at the cursor, keeping only what the field accepts.
func (f *field) Insert(s string) {
	for _, r := range strings.ReplaceAll(s, "\n", " ") {
		if r < 0x20 || (f.accept != nil && !f.accept(r)) {
			continue
		}
		f.text = append(f.text[:f.cursor], append([]rune{r}, f.text[f.cursor:]...)...)
		f.cursor++
	}
}

// key handles an editing key and reports whether it changed or moved
// anything.
func (f *field) key(name string, k tv.KeyEvent) bool {
	switch name {
	case "left", "ctrl+b":
		f.cursor = max(f.cursor-1, 0)
	case "right", "ctrl+f":
		f.cursor = min(f.cursor+1, len(f.text))
	case "home", "ctrl+a":
		f.cursor = 0
	case "end", "ctrl+e":
		f.cursor = len(f.text)
	case "backspace", "ctrl+h":
		if f.cursor > 0 {
			f.text = append(f.text[:f.cursor-1], f.text[f.cursor:]...)
			f.cursor--
		}
	case "delete", "ctrl+d":
		if f.cursor < len(f.text) {
			f.text = append(f.text[:f.cursor], f.text[f.cursor+1:]...)
		}
	case "ctrl+u":
		f.text = f.text[f.cursor:]
		f.cursor = 0
	case "ctrl+k":
		f.text = f.text[:f.cursor]
	case "ctrl+w", "alt+backspace", "ctrl+backspace":
		i := f.cursor
		for i > 0 && f.text[i-1] == ' ' {
			i--
		}
		for i > 0 && f.text[i-1] != ' ' {
			i--
		}
		f.text = append(f.text[:i], f.text[f.cursor:]...)
		f.cursor = i
	default:
		r := k.Rune
		if r == 0 && k.KeyCode >= 0x20 && k.KeyCode < 0x7f {
			r = rune(k.KeyCode)
		}
		if name == "space" {
			r = ' '
		}
		if r < 0x20 || r == 0x7f || k.ControlKeyState&(tv.KbCtrl|tv.KbAlt) != 0 {
			return false
		}
		before := len(f.text)
		f.Insert(string(r))
		return len(f.text) != before
	}
	return true
}

// draw draws the field in width cells, scrolled so the cursor shows.
func (f *field) draw(w tv.TextCellWriter, x, y, width int, attr, caret, placeholder tv.StyleAttr, hint string) {
	fill(w, x, y, width, 1, attr)
	if len(f.text) == 0 {
		w.SetCell(x+1, y, " ", caret)
		text(w, x+2, y, hint, placeholder, width-3)
		return
	}
	inner := width - 2
	if inner <= 0 {
		return
	}
	start := 0
	for start < f.cursor && tv.MeasureText(string(f.text[start:f.cursor])) >= inner {
		start++
	}
	cx := x + 1
	for i := start; i < len(f.text); i++ {
		s := string(f.text[i])
		cw := tv.MeasureText(s)
		if cx+cw > x+1+inner {
			break
		}
		a := attr
		if i == f.cursor {
			a = caret
		}
		w.SetCell(cx, y, s, a)
		cx += cw
	}
	if f.cursor == len(f.text) && cx < x+width {
		w.SetCell(cx, y, " ", caret)
	}
}
