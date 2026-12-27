package config

import (
	"os"
	"path/filepath"
	"testing"

	"citizen-blueprint-studio/internal/game"
)

func TestInstallsKeepUserChanges(t *testing.T) {
	a, b, c := filepath.Join(t.TempDir(), "LIVE"), filepath.Join(t.TempDir(), "LIVE"), filepath.Join(t.TempDir(), "PTU")
	first := AddInstalls(nil, []game.Install{{Name: "LIVE", Path: a}})
	first[0].Name, first[0].Live = "Main", false
	got := AddInstalls(first, []game.Install{{Name: "LIVE", Path: a}, {Name: "LIVE", Path: b}, {Name: "PTU", Path: c}})
	if len(got) != 3 || got[0].Name != "Main" || got[0].Live {
		t.Fatalf("got %+v", got)
	}
	if got[1].ID == got[0].ID || !got[1].Live || got[2].Live {
		t.Fatalf("got %+v", got)
	}
}

func TestUpdateRejectsBadSettings(t *testing.T) {
	file := filepath.Join(t.TempDir(), "config.json")
	s, err := Open(file)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	bad := map[string]func(*Settings){
		"relative data folder":   func(c *Settings) { c.DataDir = "data" },
		"relative game folder":   func(c *Settings) { c.Channels = []Channel{{Name: "A", Path: "x"}} },
		"no name":                func(c *Settings) { c.Channels = []Channel{{Path: dir}} },
		"same name":              func(c *Settings) { c.Channels = []Channel{{Name: "A", Path: dir}, {Name: "a", Path: dir}} },
		"relative search folder": func(c *Settings) { c.GameFolders = []string{"games"} },
		"port":                   func(c *Settings) { c.Port = 80 },
	}
	before, _ := os.ReadFile(file)
	for name, change := range bad {
		if s.Update(change) == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if after, _ := os.ReadFile(file); string(after) != string(before) {
		t.Error("a rejected change was saved")
	}
	if err := s.Update(func(c *Settings) { c.Channels = []Channel{{Name: "Test", Path: dir}} }); err != nil {
		t.Fatal(err)
	}
	again, err := Open(file)
	if err != nil || again.Get().Channels[0].ID != "test" {
		t.Fatalf("got %+v, %v", again.Get(), err)
	}
}
