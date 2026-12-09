// Package store keeps what cooked remembers between runs: the watchlist, in
// the order you arranged it, what you hold of each, the alerts you set and
// how you like the chart.
package store

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Defaults is the watchlist a first run opens on.
var Defaults = []string{"AAPL", "MSFT", "NVDA", "GOOGL", "AMZN", "META", "TSLA", "BTC-USD"}

// Position is what you hold of one symbol.
type Position struct {
	Shares float64 `json:"shares"`
	Cost   float64 `json:"cost"` // average price paid per share
}

// Alert fires once when a price crosses a level.
type Alert struct {
	Symbol string  `json:"symbol"`
	Above  bool    `json:"above"` // true: fire when the price rises to Level
	Level  float64 `json:"level"`
}

// State is everything saved.
type State struct {
	Watchlist []string            `json:"watchlist"`
	Positions map[string]Position `json:"positions,omitempty"`
	Alerts    []Alert             `json:"alerts,omitempty"`
	Range     string              `json:"range,omitempty"` // chart range label, e.g. "1D"
	Chart     string              `json:"chart,omitempty"` // area, line, bars or candles
	Sort      string              `json:"sort,omitempty"`  // how the watchlist is ordered
	Wire      string              `json:"wire,omitempty"`  // the wire's section: "market", or empty for your stocks
}

// Store reads and writes State at one path.
type Store struct {
	Path string
}

// DefaultPath is $XDG_CONFIG_HOME/cooked/cooked.json, or the platform's
// equivalent.
func DefaultPath() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		dir = filepath.Join(os.TempDir(), "cooked-config")
	}
	return filepath.Join(dir, "cooked", "cooked.json")
}

// Open returns a store at path, or at DefaultPath when path is empty.
func Open(path string) *Store {
	if path == "" {
		path = DefaultPath()
	}
	return &Store{Path: path}
}

// Load reads the saved state. A store that has never been saved opens on
// the default watchlist; a damaged one is an error, so it is never
// silently replaced.
func (s *Store) Load() (State, error) {
	b, err := os.ReadFile(s.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return State{Watchlist: append([]string(nil), Defaults...)}, nil
	}
	if err != nil {
		return State{}, err
	}
	var st State
	if err := json.Unmarshal(b, &st); err != nil {
		return State{}, err
	}
	st.Watchlist = Normalize(st.Watchlist)
	return st, nil
}

// Save writes the state atomically: a crash mid-write leaves the old file.
func (s *Store) Save(st State) error {
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.Path), ".cooked-*.json")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(append(b, '\n')); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), s.Path)
}

// Normalize upper-cases symbols, trims them and drops blanks and repeats,
// keeping the first of each.
func Normalize(symbols []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(symbols))
	for _, s := range symbols {
		s = strings.ToUpper(strings.TrimSpace(s))
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}
