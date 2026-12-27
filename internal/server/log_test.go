package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.log")
	write := func(text string) {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	check := func(from int64, want logText) {
		t.Helper()
		if got, err := readLog(path, from); err != nil || got != want {
			t.Errorf("from %d: got %d bytes, next %d, restart %v, %v", from, len(got.Text), got.Next, got.Restart, err)
		}
	}
	write("one\ntwo\n")
	check(0, logText{"one\ntwo\n", 8, true})
	check(4, logText{"two\n", 8, false})
	check(8, logText{"", 8, false})
	check(50, logText{"one\ntwo\n", 8, true})
	line := strings.Repeat("x", 99) + "\n"
	write("start\n" + strings.Repeat(line, 1000))
	check(0, logText{strings.Repeat(line, logPart/100), 100006, true})
	check(6, logText{strings.Repeat(line, logPart/100), 100006, true})
	if _, err := readLog(path+"x", 0); err == nil {
		t.Error("a missing file gave no error")
	}
}
