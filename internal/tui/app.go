package tui

import (
	"context"
	"fmt"
	"time"

	tv "altscreen.io/mosaic"
	"altscreen.io/mosaic/backend"
	_ "altscreen.io/mosaic/backend/vision"
	"altscreen.io/mosaic/ui"

	"git.toby.sh/toby/cooked/internal/feed"
	"git.toby.sh/toby/cooked/internal/store"
)

// Options are how cooked was asked to start.
type Options struct {
	Store  *store.Store
	Feed   *feed.Client
	Mono   bool   // no colour
	ASCII  bool   // no box drawing or symbols beyond ASCII
	Symbol string // a symbol to open on, added if new
	Screen string // "desk", "market" or "wire"
	Theme  string // "auto", "dark" or "light"
}

// Run runs cooked until you quit, and returns a line worth printing after.
func Run(opt Options) (string, error) {
	state, err := opt.Store.Load()
	if err != nil {
		return "", fmt.Errorf("couldn't read %s: %w", opt.Store.Path, err)
	}
	th := NewTheme(opt.Mono, opt.ASCII)
	switch opt.Theme {
	case "dark":
		th.Force(false)
	case "light":
		th.Force(true)
	}
	app := ui.NewApplication(
		ui.WithTitle("cooked"),
		ui.WithAltScreen(true),
		ui.WithAnimations(false),
		ui.WithPalette(th.Palette()),
	)
	if err := app.Init(); err != nil {
		return "", fmt.Errorf("couldn't start the terminal: %w", err)
	}
	_ = app.EnableMouse(true)
	_ = app.EnableBracketedPaste(true)

	// Gradients fade into the terminal's own background when it says what
	// that is.
	if colors, err := (backend.Query{
		Backend: app.Backend(),
		Kind:    backend.QueryDefaultColors,
		Timeout: 150 * time.Millisecond,
	}).Execute[tv.DefaultColorsEvent](); err == nil {
		th.SetBackground(colors.Background)
		app.SetTheme(th.Palette())
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	d := NewDesk(app, th, opt.Feed, opt.Store, state, time.Now)
	d.ctx = ctx
	switch opt.Screen {
	case "market":
		d.screen = screenMarket
	case "wire":
		d.screen = screenWire
	}
	if opt.Symbol != "" {
		d.add(opt.Symbol)
	}
	app.SetMainView(d.Root())
	app.SetOnEvent(d.onEvent)
	d.ensure(true)

	// A quick beat keeps fetches prompt after the selection settles and the
	// spinner turning; the clocks and lists repaint once a second.
	go func() {
		t := time.NewTicker(250 * time.Millisecond)
		defer t.Stop()
		n := 0
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				n++
				full := n%4 == 0
				app.Queue(func() {
					if full {
						d.tick()
						return
					}
					d.ensure(false)
					if d.busy() {
						d.footer.MarkDirty()
						app.RequestPaint()
					}
				})
			}
		}
	}()

	err = app.Run()
	cancel()
	app.Shutdown()
	return d.farewell(), err
}
