package tui

import (
	tv "altscreen.io/mosaic"
)

// Big numerals for the price, three rows tall, drawn from heavy box
// lines: terminals draw those themselves, edge to edge, so the strokes
// join cleanly at any font size.
var bigGlyphs = map[rune][3]string{
	'0': {"┏━┓", "┃ ┃", "┗━┛"},
	'1': {"╺┓ ", " ┃ ", "╺┻╸"},
	'2': {"╺━┓", "┏━┛", "┗━╸"},
	'3': {"╺━┓", " ━┫", "╺━┛"},
	'4': {"╻ ╻", "┗━┫", "  ╹"},
	'5': {"┏━╸", "┗━┓", "╺━┛"},
	'6': {"┏━╸", "┣━┓", "┗━┛"},
	'7': {"╺━┓", "  ┃", "  ╹"},
	'8': {"┏━┓", "┣━┫", "┗━┛"},
	'9': {"┏━┓", "┗━┫", "╺━┛"},
	'.': {" ", " ", "▖"},
	',': {" ", " ", "▖"},
	'−': {"   ", "╺━╸", "   "},
	'-': {"   ", "╺━╸", "   "},
	'+': {"   ", "╺╋╸", "   "},
}

// asciiBig is the same numerals for terminals without box drawing.
var asciiBig = map[rune][3]string{
	'0': {" _ ", "| |", "|_|"},
	'1': {"   ", "  |", "  |"},
	'2': {" _ ", " _|", "|_ "},
	'3': {" _ ", " _|", " _|"},
	'4': {"   ", "|_|", "  |"},
	'5': {" _ ", "|_ ", " _|"},
	'6': {" _ ", "|_ ", "|_|"},
	'7': {" _ ", "  |", "  |"},
	'8': {" _ ", "|_|", "|_|"},
	'9': {" _ ", "|_|", " _|"},
	'.': {" ", " ", "."},
	',': {" ", " ", ","},
	'−': {"   ", " _ ", "   "},
	'-': {"   ", " _ ", "   "},
	'+': {"   ", "_|_", "   "},
}

// bigWidth is how many cells s takes in big numerals.
func bigWidth(s string) int {
	n := 0
	for i, r := range []rune(s) {
		g, ok := bigGlyphs[r]
		if !ok {
			continue
		}
		if i > 0 {
			n++
		}
		n += tv.MeasureText(g[0])
	}
	return n
}

// drawBig draws s in big numerals at (x, y) and returns the width used.
// Characters it has no numeral for are skipped.
func drawBig(w tv.TextCellWriter, th *Theme, x, y int, s string, attr tv.StyleAttr) int {
	font := bigGlyphs
	if th.G.Bar == "|" {
		font = asciiBig
	}
	cx := x
	for i, r := range []rune(s) {
		g, ok := font[r]
		if !ok {
			continue
		}
		if i > 0 {
			cx++
		}
		for row := 0; row < 3; row++ {
			col := cx
			for _, cell := range []rune(g[row]) {
				if cell != ' ' {
					w.SetCell(col, y+row, string(cell), attr)
				}
				col++
			}
		}
		cx += tv.MeasureText(g[0])
	}
	return cx - x
}
