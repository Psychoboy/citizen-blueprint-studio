package owned

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"citizen-blueprint-studio/internal/config"
)

func TestLiveChannelsShareOneList(t *testing.T) {
	var l Lists
	dir := t.TempDir()
	live, hotfix, ptu := config.Channel{ID: "live", Live: true}, config.Channel{ID: "hotfix", Live: true}, config.Channel{ID: "ptu"}
	if n, err := l.Set(dir, live, true, "a", "b", "a"); n != 2 || err != nil {
		t.Fatalf("got %d, %v", n, err)
	}
	if n, _ := l.Set(dir, live, true, "a"); n != 0 {
		t.Error("adding twice changed the list")
	}
	if n, _ := l.Set(dir, hotfix, false, "b"); n != 1 {
		t.Error("live channels do not share a list")
	}
	if got, _ := l.Get(dir, live); len(got) != 1 || !got["a"] {
		t.Errorf("got %v", got)
	}
	if got, _ := l.Get(dir, ptu); len(got) != 0 {
		t.Errorf("a test channel shares the live list: %v", got)
	}
}

func TestDamagedListIsNotReplaced(t *testing.T) {
	var l Lists
	dir, c := t.TempDir(), config.Channel{ID: "live", Live: true}
	os.MkdirAll(filepath.Dir(path(dir, c)), 0o755)
	os.WriteFile(path(dir, c), []byte("{"), 0o644)
	if _, err := l.Set(dir, c, true, "a"); err == nil {
		t.Fatal("a damaged list was accepted")
	}
	if raw, _ := os.ReadFile(path(dir, c)); string(raw) != "{" {
		t.Errorf("the file became %q", raw)
	}
}

func TestLookup(t *testing.T) {
	n := Names{}
	for tag, name := range map[string]string{"1": "Abrade Scraper Module", "2": "S0 Helix", "3": "Twin", "4": "Twin", "5": "S71 Rifle", "6": "", "7": "Mag (40 cap)", "8": "Guard"} {
		n.Add(tag, name)
	}
	n.Add("8", "Guardia")
	n.Add("8", "guard")
	for name, want := range map[string]string{
		"abrade  scraper module": "1", "Helix": "2", "Twin": "3 4", "Nope": "", "S71 Rifle": "5", "Mag (40 cap)": "7", "Mag (60 cap)": "",
		"Guard [MIL-S1-B]": "8", "[MIL-S1-B] Guard": "8", "Guardia (S1B)": "8", "Ind/1/B Guard": "8", "<EM4>S1</EM4> Guard": "8", "Golden Guard": "",
	} {
		if got := strings.Join(slices.Sorted(slices.Values(n.Lookup(name))), " "); got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
}
