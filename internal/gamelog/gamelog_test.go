package gamelog

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func line(minute int, text string) string {
	return fmt.Sprintf("<2026-06-01T10:%02d:00.000Z> [Notice] <SHUDEvent_OnNotification> Added notification \"%s: \" [3] to queue. [Missions]\r\n", minute, text)
}

func at(minute int) time.Time { return time.Date(2026, 6, 1, 10, minute, 0, 0, time.UTC) }

func names(t *testing.T, r *Reader, m Matcher) []string {
	t.Helper()
	events, err := r.Poll(m, func(int, int) {})
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, e := range events {
		out = append(out, e.Name)
	}
	return out
}

func check(t *testing.T, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestParse(t *testing.T) {
	m := NewMatcher("Received Blueprint: %s", "%s", "Plano recibido: %s ", "Received Blueprint: %s (new)", "no name", "Received Blueprint: %s")
	if len(m) != 3 {
		t.Fatalf("got %d templates", len(m))
	}
	for text, want := range map[string]string{
		`Received Blueprint: Big "Red" Gun [P-S3]`: `Big "Red" Gun [P-S3]`,
		"Received Blueprint: Gun (new)":            "Gun",
		"Plano recibido: Casco":                    "Casco",
		"Received Blueprint: ":                     "",
		"New Objective: Received Blueprint: Gun":   "",
	} {
		if e, _ := m.parse([]byte(line(1, text))); e.Name != want {
			t.Errorf("%s gave %q", text, e.Name)
		}
	}
	for _, bad := range []string{
		"<2026-06-01T10:00:00.000Z>    \"Received Blueprint: Gun: \" [3]\r\n",
		"<2026-06-01T10:00:00.000Z> [Notice] <UpdateNotificationItem> Notification \"Received Blueprint: Gun: \" [3], Action: Next\r\n",
		"<yesterday> <SHUDEvent_OnNotification> Added notification \"Received Blueprint: Gun: \" [3]\r\n",
		"<2026-06-01T10:00:00.000Z> <SHUDEvent_OnNotification> Added notification \"Received Blueprint: Gu",
	} {
		if e, ok := m.parse([]byte(bad)); ok {
			t.Errorf("%q gave %+v", bad, e)
		}
	}
}

func TestReaderFollowsTheGame(t *testing.T) {
	dir := t.TempDir()
	live, old := filepath.Join(dir, "Game.log"), filepath.Join(dir, "logbackups")
	os.Mkdir(old, 0o755)
	write := func(path, text string, minute int) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		os.Chtimes(path, at(minute), at(minute))
	}
	add := func(text string) {
		t.Helper()
		f, err := os.OpenFile(live, os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		f.WriteString(text)
	}
	m := NewMatcher(EnglishTemplate)
	write(filepath.Join(old, "a.log"), line(1, "Received Blueprint: Old"), 1)
	write(filepath.Join(old, "b.log"), line(3, "Received Blueprint: Handled")+line(5, "Received Blueprint: Missed"), 5)
	write(filepath.Join(old, "c.txt"), line(6, "Received Blueprint: Not a log"), 6)
	write(live, "<start one>\r\n"+line(10, "Received Blueprint: One"), 10)

	r := NewReader(dir, at(3))
	check(t, names(t, r, m), "Missed", "One")
	if r.Pending() {
		t.Error("nothing changed, but there is something to read")
	}
	next := line(11, "Received Blueprint: Two")
	add(next[:90])
	check(t, names(t, r, m))
	add(next[90:])
	if !r.Pending() {
		t.Error("an added line was not noticed")
	}
	check(t, names(t, r, m), "Two")

	// The game ends one session and starts a longer one between two polls.
	add(line(12, "Received Blueprint: Three"))
	if err := os.Rename(live, filepath.Join(old, "d.log")); err != nil {
		t.Fatal(err)
	}
	write(live, "<start two>\r\n"+line(20, "New Objective: Fly")+line(21, "New Objective: Fly")+line(22, "New Objective: Fly")+line(23, "New Objective: Fly")+line(24, "Received Blueprint: Four"), 24)
	if r.Session() != 1 {
		t.Errorf("session %d, want 1", r.Session())
	}
	events, err := r.Poll(m, func(int, int) {})
	if err != nil || len(events) != 2 || events[0].Name != "Three" || !events[0].Old || events[1].Name != "Four" || events[1].Old || r.Session() != 2 {
		t.Errorf("got %+v, session %d, %v", events, r.Session(), err)
	}
	check(t, names(t, r, m))
	if now, err := Current(dir, m); err != nil || len(now) != 1 || now[0].Name != "Four" {
		t.Errorf("got %+v, %v", now, err)
	}

	os.Remove(live)
	if r.Pending() {
		t.Error("a missing log has something to read")
	}
	check(t, names(t, NewReader(t.TempDir(), Epoch), m))
}
