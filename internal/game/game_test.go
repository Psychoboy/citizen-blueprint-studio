package game

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

const manifest = `{"Data":{"RequestedP4ChangeNum":"1"}}`

func addGame(t *testing.T, dir string) {
	t.Helper()
	write(t, filepath.Join(dir, "Data.p4k"), "")
	write(t, filepath.Join(dir, "build_manifest.id"), manifest)
}

func TestScanFindsOnlyRealInstalls(t *testing.T) {
	root := t.TempDir()
	addGame(t, filepath.Join(root, "LIVE"))
	write(t, filepath.Join(root, "PTU", "build_manifest.id"), manifest)
	write(t, filepath.Join(root, "TEST", "Data.p4k"), "")
	got := scan([]string{root, root, filepath.Join(root, "missing")})
	if len(got) != 1 || got[0].Name != "LIVE" {
		t.Fatalf("got %v", got)
	}
}

func TestDetectAcceptsAnyLevelOfAnAddedFolder(t *testing.T) {
	base := t.TempDir()
	game := filepath.Join(base, "Roberts Space Industries", "StarCitizen")
	want := Install{Name: "PTU", Path: filepath.Join(game, "PTU")}
	addGame(t, want.Path)
	for _, dir := range []string{base, filepath.Dir(game), game, want.Path} {
		if !slices.Contains(Detect([]string{dir}), want) {
			t.Errorf("PTU was not found from %s", dir)
		}
	}
}

func TestReadBuild(t *testing.T) {
	dir := t.TempDir()
	if _, err := ReadBuild(dir); err != ErrNoBuild {
		t.Fatalf("missing manifest: %v", err)
	}
	file := filepath.Join(dir, "build_manifest.id")
	write(t, file, `{"Data":{"Branch":"sc-alpha-1.0","RequestedP4ChangeNum":"123","Version":"1.0.1"}}`)
	if b, err := ReadBuild(dir); err != nil || b != (Build{"123", "1.0.1", "sc-alpha-1.0"}) {
		t.Fatalf("got %v, %v", b, err)
	}
	write(t, file, `{"Data":{"RequestedP4ChangeNum":"../up"}}`)
	if _, err := ReadBuild(dir); err != ErrNoBuild {
		t.Fatal("a build that is not a number was accepted")
	}
}
