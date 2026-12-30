package server

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"citizen-blueprint-studio/internal/config"
)

func message(ts int64, event string, tags ...string) envelope {
	e := envelope{Schema: 1, Event: event, TS: ts}
	e.User.ID = "me"
	if event == "blueprint.snapshot" {
		for _, tag := range tags {
			e.Payload.Owned = append(e.Payload.Owned, struct {
				Tag string `json:"tag"`
			}{tag})
		}
	} else {
		e.Payload.Tag = tags[0]
	}
	return e
}

func TestScmdbMessagesInAnyOrder(t *testing.T) {
	const snapshot, added, removed = "blueprint.snapshot", "blueprint.owned.added", "blueprint.owned.removed"
	var st scmdbState
	check := func(owned string, added []string, events ...envelope) {
		t.Helper()
		if got := st.apply(events); !slices.Equal(got, added) || strings.Join(st.Owned, " ") != owned {
			t.Errorf("added %q, SCMDB has %q; want %q and %q", got, st.Owned, added, owned)
		}
	}
	check("a b", []string{"a", "b"}, message(10, snapshot, "a", "b"))
	check("a b", nil, message(20, snapshot, "b", "a"))
	check("a b c", []string{"c"}, message(30, added, "c"))
	check("a b c", nil, message(25, snapshot, "a", "b"))
	check("a b c", nil, message(30, added, "c"), message(15, added, "old"), message(5, snapshot, "x"))
	check("b c", nil, message(41, removed, "a"), message(40, snapshot, "a", "b", "c"))
	check("b c", nil, message(39, added, "a"))
	check("b c d", []string{"d"}, message(51, removed, "d"), message(52, added, "d"))
	check("b c d", []string{"b"}, message(60, added, "b"))
	check("b c d", nil, message(70, added, "../bad"), message(71, "mission.tracked", "x"))
	check("", nil, message(80, snapshot))
}

func (f *fixture) scmdb() scmdbStatus {
	f.Helper()
	var s scmdbStatus
	call(f.T, f.h, "GET", "/api/scmdb", "", &s)
	return s
}

func tags(rows []blueprintRow) string {
	var out []string
	for _, r := range rows {
		out = append(out, r.Tag)
	}
	return strings.Join(out, " ")
}

func TestScmdbSync(t *testing.T) {
	old := batchDelay
	batchDelay = time.Hour
	defer func() { batchDelay = old }()
	f := follow(t)
	f.receive("Guard")
	f.track()
	f.apply()
	var s scmdbStatus
	call(t, f.h, "POST", "/api/scmdb/link", "", &s)
	path := strings.TrimPrefix(s.Link, "http://127.0.0.1:17423")
	const origin = "https://scmdb.net"
	post := func(path, host, origin string, e envelope) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(e)
		return send(f.h, "POST", path, host, origin, string(raw))
	}
	snapshot := message(10, "blueprint.snapshot", "B")
	for _, c := range []struct {
		path, host, origin string
		want               int
	}{
		{path, "127.0.0.1:17423", origin, 204},
		{path + "x", "127.0.0.1:17423", origin, 404},
		{path, "127.0.0.1:17423", "https://example.com", 403},
		{path, "evil.example:17423", origin, 403},
		{"/api/state", "127.0.0.1:17423", origin, 403},
	} {
		if got := post(c.path, c.host, c.origin, snapshot); got.Code != c.want {
			t.Errorf("%s from %s to %s: %d, want %d", c.path, c.origin, c.host, got.Code, c.want)
		}
	}
	if got := post(path, "127.0.0.1:17423", origin, snapshot).Header().Get("Access-Control-Allow-Origin"); got != origin {
		t.Errorf("allowed origin %q", got)
	}
	f.handleMessages()
	f.owned("A", "B", "R")
	if !strings.Contains(f.installed(), "Shield <EM4>[Owned]</EM4>") {
		t.Error("the game text was not updated")
	}
	if s = f.scmdb(); !s.Known || tags(s.OnlyHere) != "A" || len(s.OnlyThere) != 0 {
		t.Errorf("got %+v", s)
	}
	w := send(f.h, "GET", "/api/scmdb/import-file", "127.0.0.1:17423", "", "")
	if !strings.Contains(w.Body.String(), `"missions":[],"blueprints":[{"productName":"Guard","tag":"A"}]`) {
		t.Errorf("import file: %s", w.Body)
	}

	// A blueprint removed here stays removed when SCMDB sends its list again.
	call(t, f.h, "PUT", "/api/scmdb/owned", `{"key":"B","owned":false}`, &s)
	snapshot.TS = 20
	post(path, "127.0.0.1:17423", origin, snapshot)
	f.handleMessages()
	f.owned("A", "R")
	if s = f.scmdb(); tags(s.OnlyThere) != "B" {
		t.Errorf("got %+v", s)
	}

	// Removing in SCMDB never removes here, and another account changes nothing.
	post(path, "127.0.0.1:17423", origin, message(30, "blueprint.snapshot"))
	stranger := message(40, "blueprint.snapshot", "C")
	stranger.User.ID = "someone"
	post(path, "127.0.0.1:17423", origin, stranger)
	f.handleMessages()
	f.owned("A", "R")
	if s = f.scmdb(); s.Problem == "" || len(s.OnlyThere) != 0 {
		t.Errorf("got %+v", s)
	}
	if w := send(f.h, "POST", path, "127.0.0.1:17423", origin, "not json"); w.Code != 400 {
		t.Errorf("bad message: %d", w.Code)
	}
	f.Config.Update(func(c *config.Settings) { c.Channels[0].Live = false })
	if w := send(f.h, "GET", live+"blueprints/export?format=scmdb", "127.0.0.1:17423", "", "").Code; w != 422 {
		t.Errorf("a separate list gave %d", w)
	}
}

func TestScmdbWatcher(t *testing.T) {
	f := follow(t)
	dir := filepath.Join(t.TempDir(), "LIVE")
	if err := os.CopyFS(dir, os.DirFS(f.dir)); err != nil {
		t.Fatal(err)
	}
	old, _ := os.Stat(filepath.Join(f.dir, "Data.p4k"))
	os.Chtimes(filepath.Join(dir, "Data.p4k"), old.ModTime(), old.ModTime())
	f.dir, f.log = dir, filepath.Join(dir, "Game.log")
	port := freePort(t)
	f.Config.Update(func(c *config.Settings) { c.Channels[0].Path, c.Scmdb.WatcherPort = dir, port })
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	f.receive("Guard [MIL-S1-B]")
	f.track()
	if _, err := http.Get(base + "/ping"); err == nil {
		t.Fatal("the watcher runs before it is switched on")
	}
	call(t, f.h, "PUT", "/api/scmdb/watcher", `{"on":true}`, nil)
	get := func(path, origin string) *http.Response {
		t.Helper()
		r, _ := http.NewRequest("GET", base+path, nil)
		r.Header.Set("Origin", origin)
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { res.Body.Close() })
		return res
	}
	if got := get("/events", "https://example.com").StatusCode; got != 403 {
		t.Errorf("another website got %d", got)
	}
	var ping map[string]string
	json.NewDecoder(get("/ping", "https://scmdb.net").Body).Decode(&ping)
	if ping["channel"] != "LIVE" || ping["client"] != clientName || ping["version"] != protocol {
		t.Errorf("got %v", ping)
	}
	lines := bufio.NewScanner(get("/events", "https://scmdb.net").Body)
	next := func(want string) {
		t.Helper()
		for lines.Scan() {
			if text := lines.Text(); text != "" {
				if text != "data: "+want {
					t.Errorf("got %s, want %s", text, want)
				}
				return
			}
		}
		t.Error("the stream ended")
	}
	next(`{"type":"blueprint_received","channel":"LIVE","replay":true,"productName":"Guard","ts":1780308060}`)
	next(`{"type":"state_snapshot","channel":"LIVE","active":[]}`)
	if s := f.scmdb(); s.Pages != 1 {
		t.Errorf("%d pages", s.Pages)
	}
	f.receive("Shield")
	f.track()
	next(`{"type":"blueprint_received","channel":"LIVE","productName":"Shield","ts":1780308120}`)

	os.Mkdir(filepath.Join(dir, "logbackups"), 0o755)
	f.receive("Twin")
	os.Rename(f.log, filepath.Join(dir, "logbackups", "old.log"))
	os.WriteFile(f.log, []byte("<another start>\r\n"), 0o644)
	f.track()
	next(`{"type":"session_reset","channel":"LIVE"}`)

	call(t, f.h, "PUT", "/api/scmdb/watcher", `{"on":false}`, nil)
	if _, err := http.Get(base + "/ping"); err == nil {
		t.Error("the watcher still runs after it is switched off")
	}
	taken := httptest.NewServer(nil)
	defer taken.Close()
	fmt.Sscanf(taken.URL, "http://127.0.0.1:%d", &port)
	f.Config.Update(func(c *config.Settings) { c.Scmdb.WatcherPort = port })
	var s scmdbStatus
	call(t, f.h, "PUT", "/api/scmdb/watcher", `{"on":true}`, &s)
	if s.Blocked == "" {
		t.Error("a port in use was not reported")
	}
}

func freePort(t *testing.T) int {
	t.Helper()
	s := httptest.NewServer(nil)
	defer s.Close()
	var port int
	fmt.Sscanf(s.URL, "http://127.0.0.1:%d", &port)
	return port
}
