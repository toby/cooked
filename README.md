# Cooked

A stock tracker with news, for the terminal. Your watchlist with live prices
and sparklines, charts you can scrub, the whole market at a glance, the
headlines on everything you watch, and the market's own news. No account,
no API key.

```
go build -o cooked .
cooked            # open on your watchlist
cooked NFLX       # open on Netflix, adding it if it is new
cooked --screen market
```

## Getting started

cooked opens on a starter watchlist. To make it yours:

- **Add a stock:** press `a` (or click **+ Add a stock** under the list),
  type a ticker or a company name, and press `enter`.
- **Add what you own:** right after adding, cooked asks *Do you own any?*
  Enter your shares and, if you like, the price you paid; leave it blank to
  just watch. For a stock already on the list, select it and press `p`.
  Your holdings total at the foot of the list, with today's gain and, where
  you gave a price, your gain since you bought.
- **Take one off:** select it and press `x` (`u` puts it back).

## The screens

**The desk** is home. The watchlist runs down the left: price, the day's move
and the day so far as a sparkline, with your holdings totalled at the foot
and the major markets under a short list. A ◆ marks what you hold, and a
saffron dot a symbol with stories that arrived since you last looked. On the right is the selected
symbol up close: its price in big numerals, a chart over 1D, 5D, 1M, 6M,
YTD, 1Y, 5Y or MAX, the day's and the year's range, market cap, target and
yield, and its *doneness*. Its headlines run underneath.

The chart comes in four styles (`c` cycles them):

- **area**, a braille line over a faint wash of its colour. On a day the wash
  fills toward yesterday's close: green above it, red below.
- **line**, the braille line alone, green above the previous close and red
  below.
- **bars**, eighth blocks, a bright crest over a fading body.
- **candles**, open, high, low and close at half-row resolution.

A day's chart spans the whole session, so you can see how much of it is
left. `tab` to the chart and `←`/`→` (or just hover with the mouse) to scrub
a crosshair through it and read any bar.

**Doneness** is how far a stock sits below its 52-week high, told the way a
steak is: *raw* at the high, then *rare*, *medium rare*, *medium*, *medium
well*, *well done*, and past half off, *cooked*.

**The market** (`m`) heats the eleven sector funds into a stove of tiles,
hottest first, and lists the indices, rates, oil, gold, bitcoin and the
euro; the day's gainers, losers and most active; what people are looking up;
who reports earnings; and the market's news.

**The wire** (`n`) is the news to read, in two sections; `tab` (or a click
on its name) switches between them, and cooked remembers which you left it
on. **Your stocks** is every headline about everything you watch, each
tagged with which of your tickers it touches. **The market** is the news
that moves everything at once: the Fed, rates, the economy, the indices,
from CNBC, MarketWatch, the Wall Street Journal, the Federal Reserve and
Yahoo Finance, reaching back four days. Both run newest first, grouped by
day, with the selected story's summary alongside. A dot by a section's name
means stories have arrived there since you last looked.

Headlines everywhere are set to be scanned: the time in a quiet gutter, the
headline in a column no wider than reads comfortably (about seventy
characters, wrapped lines hanging under the first), and the source and
your tickers at one fixed place beside it. A story you have opened dims, so
what is left to read stands out.

## Keys

| Key | Does |
| --- | --- |
| `↑` `↓` / `j` `k` | move through the list, the headlines or the movers |
| `tab` | move between the list, the chart and the news; on the wire, between your stocks and the market |
| `a` (or `+`, `/`) | add a stock: `enter` adds it and asks what you own, `tab` just looks |
| `p` | add or edit your position: shares and price paid |
| `x` / `u` | take the selection off the list / put it back |
| `s` | sort the list: your order, gainers first, losers first, A to Z |
| `shift+↑` `shift+↓` / `K` `J` | move the selection up or down the list |
| `1`–`8`, `[` `]`, `←` `→` | chart range |
| `c` | chart style |
| `!` | set a price alert; it fires once, with a bell and a desktop notice |
| `i` | about the company: what it does, its sector, dividend and target |
| `enter` | read a story's summary |
| `o` / `y` | open in the browser / copy the link |
| `m` / `n` | the market / the wire (again, or `esc`, to come back) |
| `r` | refresh everything now |
| `?` | every key, by where it works |
| `q` | quit, with a word on how your watchlist did |

The mouse works too: click a row, a range, a tile, a story or a section of
the wire, hover the chart, scroll lists.

## Where the numbers come from

Everything comes from public endpoints that need no account or key:

- **Yahoo Finance**: quotes and intraday sparklines (`v7/finance/spark`,
  twenty symbols a call), charts (`v8/finance/chart`), symbol search and
  headlines (`v1/finance/search`), story summaries (the headline RSS feed),
  the day's movers (predefined screeners) and what is trending.
- **Nasdaq**: company facts (sector, market cap, analyst target, dividend)
  and the earnings calendar.
- **The market's news**: the public feeds of CNBC (top news, economy),
  MarketWatch (top stories, bulletins), the Wall Street Journal (markets,
  economy) and the Federal Reserve (monetary policy), with Yahoo's S&P 500
  headlines. A feed that fails is left out until it answers again.

These are unofficial and can change or slow down without notice. Quotes may
be delayed, and nothing here is advice. When a source asks cooked to slow
down it backs off for half a minute; quotes refresh every 15 seconds while a
market you watch is trading and every minute otherwise.

## Settings

The watchlist, positions, alerts, chart range and style are kept in
`$XDG_CONFIG_HOME/cooked/cooked.json` (`--config` to use another file). It is
plain JSON, written atomically, so editing it by hand is fine while cooked
is not running.

cooked asks the terminal for its background and picks a dark or light look
to suit; `--theme dark` or `--theme light` overrides it. `--mono` (or
`NO_COLOR`) draws without colour, `--ascii` with plain ASCII only.

## Building

Needs Go 1.27 and access to the `altscreen.io` modules (`GOPRIVATE` should
include `altscreen.io`). `go test ./...` runs offline against recorded
responses; `COOKED_LIVE=1 go test ./internal/feed -run Live -v` checks the
real endpoints.
