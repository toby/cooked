package tui

import (
	tv "altscreen.io/mosaic"
	"altscreen.io/mosaic/backend"
	"altscreen.io/mosaic/ui"
)

// hands is a view's share of the mouse pointer: a hand over anything that
// does something when clicked, an I-beam over text you can type into, and
// the terminal's own arrow everywhere else. A view records its hot areas
// as it draws and follows the mouse in HandleEvent. Terminals that cannot
// change the pointer ignore all of it.
type hands struct {
	fb    ui.PointerFeedback
	hot   []tv.Rect
	typed []tv.Rect
}

func (h *hands) bind(v ui.View) {
	h.fb.App = func() *ui.Application { return ui.AppOf(v) }
}

// forget clears the hot areas; a view calls it as it starts to draw.
func (h *hands) forget() { h.hot, h.typed = h.hot[:0], h.typed[:0] }

// clickable marks an area that does something when clicked.
func (h *hands) clickable(r tv.Rect) {
	if r.Width() > 0 && r.Height() > 0 {
		h.hot = append(h.hot, r)
	}
}

// typeable marks an area that takes typing.
func (h *hands) typeable(r tv.Rect) { h.typed = append(h.typed, r) }

// follow sets the pointer for a mouse event. It never consumes the event.
func (h *hands) follow(ev tv.Event) {
	switch ev.Kind() {
	case tv.EvMouseLeave:
		h.fb.Reset()
	case tv.EvMouseMove:
		m, ok := tv.MouseEventData(ev)
		if !ok {
			return
		}
		for _, r := range h.typed {
			if r.Contains(m.Where) {
				h.fb.Set(backend.PointerText)
				return
			}
		}
		for _, r := range h.hot {
			if r.Contains(m.Where) {
				h.fb.Set(backend.PointerPointer)
				return
			}
		}
		h.fb.Reset()
	}
}
