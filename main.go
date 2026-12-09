// cooked is a stock tracker for the terminal: your watchlist with live
// prices and sparklines, charts you can scrub, the market at a glance, and
// the news, all from free sources that need no account.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"git.toby.sh/toby/cooked/internal/feed"
	"git.toby.sh/toby/cooked/internal/store"
	"git.toby.sh/toby/cooked/internal/tui"
)

func main() {
	var (
		config = flag.String("config", "", "where to keep the watchlist (default "+store.DefaultPath()+")")
		mono   = flag.Bool("mono", os.Getenv("NO_COLOR") != "", "draw without colour (also NO_COLOR)")
		ascii  = flag.Bool("ascii", false, "draw with plain ASCII only")
		screen = flag.String("screen", "desk", "open on the desk, market or wire")
		theme  = flag.String("theme", "auto", "auto picks dark or light from the terminal's background")
	)
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: cooked [flags] [SYMBOL]\n\n")
		fmt.Fprintf(os.Stderr, "A stock tracker with news for your terminal. Give a symbol to open on\nit, adding it to your watchlist if it is new.\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	switch *theme {
	case "auto", "dark", "light":
	default:
		fmt.Fprintf(os.Stderr, "cooked: unknown theme %q (try auto, dark or light)\n", *theme)
		os.Exit(2)
	}
	switch *screen {
	case "desk", "market", "wire":
	default:
		fmt.Fprintf(os.Stderr, "cooked: unknown screen %q (try desk, market or wire)\n", *screen)
		os.Exit(2)
	}
	farewell, err := tui.Run(tui.Options{
		Store:  store.Open(*config),
		Feed:   feed.New(),
		Mono:   *mono,
		ASCII:  *ascii,
		Symbol: strings.ToUpper(strings.TrimSpace(flag.Arg(0))),
		Screen: *screen,
		Theme:  *theme,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "cooked:", err)
		os.Exit(1)
	}
	if farewell != "" {
		fmt.Println(farewell)
	}
}
