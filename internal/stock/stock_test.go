package stock

import (
	"archive/zip"
	"hash/crc32"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"citizen-blueprint-studio/internal/dcb/dcbtest"
)

func fakeGame(t *testing.T, dir, build string, files map[string]string) {
	t.Helper()
	f, err := os.Create(filepath.Join(dir, "Data.p4k"))
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	for name, text := range files {
		e, err := w.CreateRaw(&zip.FileHeader{Name: name, Method: zip.Store, CRC32: crc(text), CompressedSize64: uint64(len(text)), UncompressedSize64: uint64(len(text))})
		if err != nil {
			t.Fatal(err)
		}
		e.Write([]byte(text))
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
	manifest := `{"Data":{"RequestedP4ChangeNum":"` + build + `"}}`
	if err := os.WriteFile(filepath.Join(dir, "build_manifest.id"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestTextIsCachedPerArchive(t *testing.T) {
	dir, data := t.TempDir(), t.TempDir()
	fakeGame(t, dir, "1", map[string]string{`Data\Localization\English\global.ini`: "a=1\r\nb=2\r\n", `Data\Localization\french\global.ini`: "a=un\r\n", `Data\x.xml`: ""})
	var c Cache
	langs, err := c.Languages(dir, data)
	if err != nil || strings.Join(langs, ",") != "english,french" {
		t.Fatalf("got %v, %v", langs, err)
	}
	text, err := c.Text(dir, data, "english")
	if err != nil || Count(text) != 2 {
		t.Fatalf("got %q, %v", text, err)
	}
	if _, err := c.Text(dir, data, "klingon"); err == nil {
		t.Error("an unknown language was accepted")
	}

	fakeGame(t, dir, "1", map[string]string{`Data\Localization\english\global.ini`: "a=1\r\nb=2\r\nc=3\r\n"})
	later := time.Now().Add(time.Hour)
	os.Chtimes(filepath.Join(dir, "Data.p4k"), later, later)
	if text, err = c.Text(dir, data, "english"); err != nil || Count(text) != 3 {
		t.Fatalf("a patched archive gave old text: %q, %v", text, err)
	}
	c.Prune([]string{dir}, data)
	if left, _ := os.ReadDir(filepath.Join(data, "cache", "stock")); len(left) != 1 {
		t.Errorf("%d builds left after pruning", len(left))
	}
}

func TestDamagedArchive(t *testing.T) {
	dir, data := t.TempDir(), t.TempDir()
	fakeGame(t, dir, "1", nil)
	os.WriteFile(filepath.Join(dir, "Data.p4k"), []byte("half written"), 0o644)
	var c Cache
	if _, err := c.Text(dir, data, "english"); err == nil || !strings.Contains(err.Error(), "updating") {
		t.Fatalf("got %v", err)
	}
	if _, err := os.Stat(filepath.Join(data, "cache")); err == nil {
		t.Error("a damaged archive was cached")
	}
}

func crc(s string) uint32 { return crc32.Checksum([]byte(s), crc32.MakeTable(crc32.Castagnoli)) }

func TestDataIsCachedAndLeavesNoTemporaryFile(t *testing.T) {
	dir, data := t.TempDir(), t.TempDir()
	db := dcbtest.Build([]dcbtest.Struct{{Name: "Any"}}, nil)
	fakeGame(t, dir, "1", map[string]string{`Data\Localization\english\global.ini`: "a=1\r\n", `Data\Game2.dcb`: string(db)})
	var c Cache
	d, err := c.Data(dir, data)
	if err != nil || len(d.Missing) == 0 {
		t.Fatalf("got %+v, %v", d, err)
	}
	src, _ := open(dir, data)
	if left, _ := filepath.Glob(filepath.Join(src.dir, "*")); len(left) != 2 {
		t.Errorf("files left: %v", left)
	}
	if again, err := c.Data(dir, data); err != nil || len(again.Missing) != len(d.Missing) {
		t.Errorf("cached: %+v, %v", again, err)
	}

	fakeGame(t, dir, "2", map[string]string{`Data\Localization\english\global.ini`: "a=1\r\n"})
	if _, err := c.Data(dir, data); err == nil {
		t.Error("a missing database was not reported")
	}
}
