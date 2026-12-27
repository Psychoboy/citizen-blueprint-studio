package editor

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const stockText = "\ufeffShip_A,P=Alpha\r\nShip_B=Beta\r\nMission=Go to ~mission(Location) now\r\n"

func setup(t *testing.T, installed string) *Editor {
	t.Helper()
	tg := Target{Channel: "live", GameDir: t.TempDir(), DataDir: t.TempDir(), Language: "english"}
	if installed != "" {
		put(t, tg.InstalledPath(), installed)
	}
	return open(t, tg)
}

func open(t *testing.T, tg Target) *Editor {
	t.Helper()
	e, err := Open(tg, []byte(stockText))
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func set(t *testing.T, e *Editor, key, value string) {
	t.Helper()
	if _, _, err := e.Set(key, &value); err != nil {
		t.Fatal(err)
	}
}

func apply(t *testing.T, e *Editor) {
	t.Helper()
	p, err := e.Preview(10)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Apply(p.Token); err != nil {
		t.Fatal(err)
	}
}

func file(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestApplyWritesEditsOverStock(t *testing.T) {
	e := setup(t, "")
	set(t, e, "ship_a", "Mine")
	apply(t, e)
	want := "\ufeffShip_A=Mine\r\nShip_B=Beta\r\nMission=Go to ~mission(Location) now\r\n"
	if got := file(t, e.InstalledPath()); got != want {
		t.Fatalf("got %q", got)
	}
	if got := file(t, filepath.Join(e.GameDir, "user.cfg")); got != "g_language = english\r\n" {
		t.Errorf("user.cfg: %q", got)
	}
	if again := open(t, e.Target); again.Info().Edits != 1 || again.Info().File != "ours" {
		t.Errorf("after reopening: %+v", again.Info())
	}
}

func TestKeepsTextFromAnotherProgram(t *testing.T) {
	const other = "\ufeffShip_A=Alpha [S1]\r\nShip_B=Beta [S2]\r\nMission=Go to ~mission(Location) now\r\n"
	e := setup(t, other)
	if in := e.Info(); in.File != "other" || in.Differs != 2 {
		t.Fatalf("got %+v", in)
	}
	set(t, e, "Ship_A", "Mine")
	apply(t, e)
	if got := file(t, e.InstalledPath()); !strings.Contains(got, "Ship_A=Mine\r\nShip_B=Beta [S2]") {
		t.Fatalf("got %q", got)
	}

	e = open(t, e.Target)
	if _, _, err := e.Set("Ship_A", nil); err != nil {
		t.Fatal(err)
	}
	apply(t, e)
	if got := file(t, e.InstalledPath()); got != other {
		t.Fatalf("resetting the edit gave %q", got)
	}

	set(t, e, "Ship_A", "Mine")
	e.SetDrop(true)
	if p, _ := e.Preview(10); p.Removed != 1 || p.Total != 2 {
		t.Fatalf("got %+v", p)
	}
	apply(t, e)
	if got := file(t, e.InstalledPath()); strings.Contains(got, "[S2]") || !strings.Contains(got, "Ship_A=Mine") {
		t.Fatalf("got %q", got)
	}
}

func TestRemovingOtherTextIsAskedEveryTime(t *testing.T) {
	const other = "\ufeffShip_A=Alpha [S1]\r\nShip_B=Beta\r\nMission=x\r\n"
	e := setup(t, other)
	e.SetDrop(true)
	apply(t, e)
	b, _ := e.Backups()
	if err := e.Restore(b[0].Name); err != nil {
		t.Fatal(err)
	}
	set(t, e, "Ship_B", "Mine")
	if p, _ := e.Preview(10); p.Removed != 0 || p.Total != 1 {
		t.Fatalf("got %+v", p)
	}
	apply(t, e)
	if got := file(t, e.InstalledPath()); !strings.Contains(got, "[S1]") {
		t.Fatalf("got %q", got)
	}
}

func TestApplyNeedsACurrentPreview(t *testing.T) {
	e := setup(t, stockText)
	p, _ := e.Preview(10)
	set(t, e, "Ship_A", "Mine")
	if err := e.Apply(p.Token); !errors.Is(err, ErrChanged) {
		t.Errorf("edit after preview: %v", err)
	}
	p, _ = e.Preview(10)
	put(t, e.InstalledPath(), stockText+"x=y\r\n")
	if err := e.Apply(p.Token); !errors.Is(err, ErrChanged) {
		t.Errorf("file changed after preview: %v", err)
	}
	if got := file(t, e.InstalledPath()); got != stockText+"x=y\r\n" {
		t.Errorf("the file was changed: %q", got)
	}
}

func TestRestoreAndUninstall(t *testing.T) {
	const other = "\ufeffShip_A=Before\r\n"
	e := setup(t, other)
	set(t, e, "Ship_B", "Mine")
	apply(t, e)
	b, err := e.Backups()
	if err != nil || len(b) != 1 {
		t.Fatalf("got %v, %v", b, err)
	}
	if err := e.Restore(b[0].Name); err != nil {
		t.Fatal(err)
	}
	if got := file(t, e.InstalledPath()); got != other {
		t.Fatalf("got %q", got)
	}
	if err := e.Restore("../../edits-english.json"); err == nil {
		t.Error("a file outside the backups was restored")
	}
	if err := e.Uninstall(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(e.InstalledPath()); !errors.Is(err, os.ErrNotExist) {
		t.Error("the language file is still there")
	}
	if e.Info().Edits != 1 {
		t.Error("the edits were lost")
	}
}

func TestFailedBackupChangesNothing(t *testing.T) {
	e := setup(t, stockText)
	put(t, filepath.Join(e.dataDir(), "backups"), "a file where the folder should be")
	set(t, e, "Ship_A", "Mine")
	p, _ := e.Preview(10)
	if err := e.Apply(p.Token); err == nil {
		t.Fatal("applied without a backup")
	}
	if got := file(t, e.InstalledPath()); got != stockText {
		t.Errorf("got %q", got)
	}
}

func TestOldestBackupIsKept(t *testing.T) {
	e := setup(t, "")
	for i := range 10 {
		if err := e.backup([]byte{byte(i)}); err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Millisecond)
	}
	b, _ := e.Backups()
	if len(b) != keepBackups {
		t.Fatalf("%d backups", len(b))
	}
	if got := file(t, filepath.Join(e.backupDir(), b[len(b)-1].Name)); got != "\x00" {
		t.Errorf("the first backup is gone, oldest is %q", got)
	}
}

func TestSetChecksText(t *testing.T) {
	e := setup(t, "")
	bad := "two\nlines"
	if _, _, err := e.Set("Ship_A", &bad); err == nil {
		t.Error("a line break was accepted")
	}
	v := "Go <EM4>there"
	if _, w, err := e.Set("Mission", &v); err != nil || len(w) != 2 {
		t.Errorf("got %v, %v", w, err)
	}
	if _, _, err := e.Set("Nope", &v); err == nil {
		t.Error("an unknown key was accepted")
	}
	same := "Beta"
	if r, _, _ := e.Set("Ship_B", &same); r.Edit != nil {
		t.Error("unchanged text was saved as an edit")
	}
}

func TestSearch(t *testing.T) {
	e := setup(t, "")
	set(t, e, "Ship_B", "Renamed")
	put(t, e.EditsPath(), `{"Ship_B":"Renamed","Gone":"Old text"}`)
	e = open(t, e.Target)
	if n, err := e.Pending(); n != 1 || err != nil {
		t.Errorf("pending %d, %v", n, err)
	}
	for _, c := range []struct {
		query, filter string
		want          int
	}{{"", "", 3}, {"SHIP", "", 2}, {"now go", "", 1}, {"renamed", "", 1}, {"beta", "", 1}, {"", "edited", 2}, {"old", "edited", 1}, {"zzz", "", 0}} {
		if got := e.Search(c.query, c.filter, 0, 10); got.Total != c.want || len(got.Rows) != c.want {
			t.Errorf("%q %q: %+v", c.query, c.filter, got)
		}
	}
	if got := e.Search("", "", 2, 1); got.Total != 3 || len(got.Rows) != 1 || got.Rows[0].Key != "Mission" {
		t.Errorf("paging: %+v", got)
	}
	if got := e.Search("mis", "", 9, 5); got.Total != 1 || len(got.Rows) != 0 {
		t.Errorf("past the end: %+v", got)
	}
	if got := e.Search("b", "", 0, 1); got.Rows[0].Key != "Ship_B" {
		t.Errorf("best match: %+v", got)
	}
	if e.Info().Unknown != 1 {
		t.Errorf("got %+v", e.Info())
	}
}

func TestGameLanguage(t *testing.T) {
	for in, want := range map[string]string{
		"a = 1":                           "a = 1\r\ng_language = english\r\n",
		"G_Language=\"English\"\r\na = 1": "G_Language=\"English\"\r\na = 1",
		"a = 1\r\ng_language = french\r\nb = 2\r\n": "a = 1\r\ng_language = english\r\nb = 2\r\n",
	} {
		dir := t.TempDir()
		put(t, filepath.Join(dir, "user.cfg"), in)
		if err := setGameLanguage(dir, "english"); err != nil {
			t.Fatal(err)
		}
		if got := file(t, filepath.Join(dir, "user.cfg")); got != want {
			t.Errorf("%q became %q", in, got)
		}
	}
}

func TestGeneratedText(t *testing.T) {
	const other = "\ufeffShip_A=Alpha [other]\r\nShip_B=Beta [S2]\r\nMission=Go to ~mission(Location) now\r\n"
	e := setup(t, other)
	info := map[string]string{"ship_a": "Alpha [M]", "mission": "Go. Info", "gone": "x"}
	e.Generate(info)
	if n, _ := e.Pending(); n != 2 {
		t.Fatalf("%d pending", n)
	}
	set(t, e, "Mission", "Mine")
	apply(t, e)
	if got := file(t, e.InstalledPath()); got != "\ufeffShip_A=Alpha [M]\r\nShip_B=Beta [S2]\r\nMission=Mine\r\n" {
		t.Fatalf("got %q", got)
	}

	e = open(t, e.Target)
	e.Generate(info)
	if n, _ := e.Pending(); n != 0 || !e.Info().Other {
		t.Fatalf("%d pending after applying, %+v", n, e.Info())
	}
	if r, _, err := e.Set("Mission", nil); err != nil || r.Base != "Go. Info" {
		t.Fatalf("undoing an edit gave %+v, %v", r, err)
	}
	info["ship_a"] = "Alpha [New]"
	e.Generate(info)
	if n, _ := e.Pending(); n != 2 {
		t.Fatalf("%d pending", n)
	}

	e.Generate(nil)
	apply(t, e)
	if got := file(t, e.InstalledPath()); got != "\ufeffShip_A=Alpha\r\nShip_B=Beta [S2]\r\nMission=Go to ~mission(Location) now\r\n" {
		t.Fatalf("turning everything off left %q", got)
	}
	e.SetDrop(true)
	if p, _ := e.Preview(10); p.Removed != 1 || p.Total != 1 {
		t.Fatalf("got %+v", p)
	}
}

func TestReadsStateFromTheFirstVersion(t *testing.T) {
	e := setup(t, "\ufeffShip_A=Mine\r\nShip_B=Beta [S2]\r\nMission=x\r\n")
	put(t, e.statePath(), `{"applied":[{"hash":"`+e.now.hash+`","replaced":{"ship_a":"Alpha [S1]"}}]}`)
	e = open(t, e.Target)
	if a, b := e.items[0].base, e.items[1].base; a != "Alpha [S1]" || b != "Beta [S2]" {
		t.Errorf("got %q and %q", a, b)
	}
}

func TestAutomaticUpdatesKeepBackupsAndOtherText(t *testing.T) {
	e := setup(t, "\ufeffa=Other\r\n")
	keys := []string{}
	for k := range e.Keys {
		keys = append(keys, k)
	}
	set := func(v string) {
		t.Helper()
		if _, _, err := e.Set(keys[0], &v); err != nil {
			t.Fatal(err)
		}
	}
	if e.InUse() {
		t.Error("nothing was applied yet")
	}
	set("0")
	if err := e.Update(true); err != nil {
		t.Fatal(err)
	}
	for i := range 20 {
		set(strings.Repeat("x", i+1))
		if err := e.Update(true); err != nil {
			t.Fatal(err)
		}
	}
	if have, _ := e.Backups(); len(have) != 1 {
		t.Errorf("%d backups, want only the file from before", len(have))
	}
	if n := len(e.state.Applied); n > 2 {
		t.Errorf("%d records are kept", n)
	}
	set("last")
	if err := e.Update(false); err != nil {
		t.Fatal(err)
	}
	have, _ := e.Backups()
	if len(have) != 2 || !e.InUse() {
		t.Fatalf("got %v", have)
	}
	if err := e.Restore(have[0].Name); err != nil {
		t.Fatal(err)
	}
	if e.Info().File != "ours" || e.InUse() {
		t.Errorf("after a restore: %+v", e.Info())
	}
}
