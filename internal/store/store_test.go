package store

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestFirstRunHasDefaults(t *testing.T) {
	s := Open(filepath.Join(t.TempDir(), "nested", "cooked.json"))
	st, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(st.Watchlist, Defaults) {
		t.Fatalf("watchlist %v", st.Watchlist)
	}
	st.Watchlist[0] = "CHANGED"
	if Defaults[0] == "CHANGED" {
		t.Fatal("Load handed out the defaults slice itself")
	}
}

func TestRoundTrip(t *testing.T) {
	s := Open(filepath.Join(t.TempDir(), "nested", "cooked.json"))
	want := State{
		Watchlist: []string{"NVDA", "AAPL"},
		Positions: map[string]Position{"NVDA": {Shares: 10, Cost: 101.5}},
		Alerts:    []Alert{{Symbol: "AAPL", Above: true, Level: 400}},
		Range:     "5D",
		Chart:     "line",
	}
	if err := s.Save(want); err != nil {
		t.Fatal(err)
	}
	got, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
	left, _ := filepath.Glob(filepath.Join(filepath.Dir(s.Path), ".cooked-*"))
	if len(left) > 0 {
		t.Fatalf("temp files left behind: %v", left)
	}
}

func TestDamagedFileIsAnError(t *testing.T) {
	p := filepath.Join(t.TempDir(), "cooked.json")
	os.WriteFile(p, []byte("{nope"), 0o644)
	if _, err := Open(p).Load(); err == nil {
		t.Fatal("a damaged file loaded without complaint")
	}
}

func TestNormalize(t *testing.T) {
	got := Normalize([]string{" aapl", "MSFT", "", "AAPL", "btc-usd "})
	want := []string{"AAPL", "MSFT", "BTC-USD"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
}
