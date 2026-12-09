#!/usr/bin/env python3
"""Build the cooked demo: a vhs tape and the captions timed to it.

Each scene is a caption (the keys in saffron, then what they do) and the
vhs steps that play under it. Every step's length is known, so the
captions can be timed from the script; render.py then stretches them to
the length vhs really took.

usage: build.py OUTDIR   (record.sh runs it)
"""
import json
import sys

out = sys.argv[1]
S = out  # where record.sh wrote setup.sh

TYPE = 90  # ms per typed character, unless a step says otherwise

# A step is (vhs line, milliseconds it takes).
def sleep(ms): return (f"Sleep {ms}ms", ms)
def typ(s, speed=TYPE): return (f'Type@{speed}ms "{s}"', len(s) * speed)
def key(name, n=1, every=100): return (f"{name}@{every}ms {n}", n * every)
def press(c, then=0):
    """A single-character command key, then a pause to see what it did."""
    return [typ(c, 40), sleep(then)] if then else [typ(c, 40)]

scenes = [
    ("cooked", "Your stocks, the market and its news, in the terminal. No account, no API key.", [
        sleep(600), typ("cooked", 110), sleep(500), ("Enter", 0), sleep(4200),
    ]),
    ("", "Your portfolio, live. Prices tick in place, each day draws itself, and what you hold totals at the foot.", [
        sleep(5200),
    ]),
    ("↑ ↓", "Move through the list. The price, chart, facts and headlines follow.", [
        key("Down", 3, 1300), sleep(1400),
    ]),
    ("", "Doneness is how far a stock sits below its 52-week high, told the way a steak is.", [
        sleep(3800),
    ]),
    ("1–8   c", "Eight ranges, from today to all time, drawn four ways.", [
        *press("6", 1900), *press("8", 1600), *press("c", 1100), *press("c", 1100),
        *press("3", 600), *press("c", 1700), *press("c", 500), *press("1", 700),
    ]),
    ("tab   ← →", "Put the chart in focus and scrub through the day, bar by bar.", [
        key("Tab"), sleep(400), key("Left", 28, 70), sleep(500), key("Right", 12, 60), sleep(1300),
        key("Tab"), sleep(500), key("Down", 2, 600), sleep(700), key("Tab"), sleep(500),
    ]),
    ("s", "Sort by today's gainers or losers, or A to Z. Your own order is one more press away.", [
        *press("s", 1700), *press("s", 1700), *press("s", 1300), *press("s", 900),
    ]),
    ("a", "Add a stock by name or ticker, and say what you own of it in the same breath.", [
        *press("a", 500), typ("netflix", 110), sleep(1600), ("Enter", 0), sleep(1100),
        typ("100", 130), sleep(300), key("Tab"), typ("54.20", 130), sleep(1000), ("Enter", 0), sleep(2600),
    ]),
    ("i", "What the company does, its sector, dividend and analysts' target.", [
        *press("i", 3600), key("Escape"), sleep(400),
    ]),
    ("!", "Set a price alert. It fires once, with a bell and a desktop notice.", [
        *press("!", 700), ("Ctrl+U", 0), sleep(100), typ("65", 140), sleep(900), ("Enter", 0), sleep(1500),
    ]),
    ("m", "The whole market at a glance: sectors by heat, the indices, the day's movers, what's trending, who reports.", [
        *press("m", 4200), key("Right", 2, 700), key("Down", 3, 450), sleep(1600),
    ]),
    ("n", "The wire: every headline on everything you hold or watch, tagged with your tickers.", [
        *press("n", 2400), key("Down", 3, 650), sleep(900),
    ]),
    ("tab", "And the market's own news, from CNBC, MarketWatch, the Wall Street Journal and the Fed.", [
        key("Tab"), sleep(2200), key("Down", 2, 650), sleep(1300),
    ]),
    ("enter", "Read a story without leaving. o opens it in your browser.", [
        ("Enter", 0), sleep(3400), key("Escape"), sleep(500),
    ]),
    ("?", "Every key, listed by where it works.", [
        *press("?", 3200), key("Escape"), sleep(300), *press("n", 900),
    ]),
    ("q", "Quit, with a word on how your watchlist did.", [
        *press("q", 3800),
    ]),
]

tape = [
    "Output raw.mp4",
    "Set Shell bash",
    'Set FontFamily "SauceCodePro Nerd Font Mono"',
    "Set FontSize 18",
    "Set Width 1920",
    "Set Height 1000",
    "Set Padding 24",
    "Set Framerate 30",
    "Set TypingSpeed 90ms",
    'Set Theme { "name": "cooked", "background": "#161412", "foreground": "#ece5d5", "cursor": "#e0a43a", '
    '"selection": "#38342f", "black": "#161412", "red": "#d9604a", "green": "#7fae6a", "yellow": "#e0a43a", '
    '"blue": "#8fa8c8", "magenta": "#b48ead", "cyan": "#88b8b0", "white": "#ece5d5", "brightBlack": "#625c53", '
    '"brightRed": "#e8806a", "brightGreen": "#9cc888", "brightYellow": "#f0c060", "brightBlue": "#a8c0dc", '
    '"brightMagenta": "#c8a8c4", "brightCyan": "#a8d0c8", "brightWhite": "#fffaf0" }',
    "Hide",
    f'Type "source {S}/setup.sh"',
    "Enter",
    "Sleep 800ms",
    "Show",
]
cues = []
t = 0
for keys, words, steps in scenes:
    start = t
    for line, ms in steps:
        tape.append(line)
        t += ms
    cues.append({"start": start, "end": t, "keys": keys, "words": words})

open(f"{out}/demo.tape", "w").write("\n".join(tape) + "\n")
json.dump({"total": t, "cues": cues}, open(f"{out}/cues.json", "w"), indent=1)
print(f"{len(scenes)} scenes, {t / 1000:.1f}s by the script")
