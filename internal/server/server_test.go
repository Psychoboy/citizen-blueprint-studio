package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"hash/crc32"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"citizen-blueprint-studio/internal/config"
	"citizen-blueprint-studio/internal/editor"
	"citizen-blueprint-studio/internal/generate"
	"citizen-blueprint-studio/internal/stock"
)

func newHandler(t *testing.T) http.Handler {
	t.Helper()
	return newServer(t).Handler(17423)
}

func newServer(t *testing.T) *Server {
	t.Helper()
	store, err := config.Open(filepath.Join(t.TempDir(), "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	return &Server{Config: store, Stock: &stock.Cache{}}
}

func send(h http.Handler, method, path, host, origin, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Host = host
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestOnlyTheLocalPageIsServed(t *testing.T) {
	h := newHandler(t)
	const host = "127.0.0.1:17423"
	for _, c := range []struct {
		host, origin string
		want         int
	}{
		{host, "", 200},
		{host, "http://" + host, 200},
		{host, "https://example.com", 403},
		{"example.com:17423", "", 403},
	} {
		if got := send(h, "GET", "/api/state", c.host, c.origin, "").Code; got != c.want {
			t.Errorf("host %s origin %s: %d", c.host, c.origin, got)
		}
	}
	if w := send(h, "GET", "/", host, "", ""); w.Code != 200 || !strings.Contains(w.Body.String(), "Citizen Blueprint Studio") {
		t.Errorf("page: %d", w.Code)
	}
}

func TestSettingsRoundTrip(t *testing.T) {
	h := newHandler(t)
	const host = "127.0.0.1:17423"
	dir := t.TempDir()
	in, _ := json.Marshal(config.Settings{DataDir: dir, Language: "english", Channels: []config.Channel{{Name: "Test", Path: dir}}})
	w := send(h, "PUT", "/api/settings", host, "", string(in))
	var got state
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if len(got.Channels) != 1 || got.Channels[0].Problem == "" || got.Port != 17423 {
		t.Fatalf("got %+v", got)
	}
	if w := send(h, "PUT", "/api/settings", host, "", `{"dataDir":"x"}`); w.Code != 422 || !strings.Contains(w.Body.String(), "full path") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := send(h, "POST", "/api/channels/test/check", host, "", ""); w.Code != 422 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

// openGame serves a made-up game whose mission info cannot be read.
func openGame(t *testing.T) (http.Handler, string) {
	t.Helper()
	s, dir := newGame(t, "item_NameA=Guard\r\nitem_DescA=Size: 1\\nGrade: B\\nClass: Military\r\nMission=Go\r\n")
	return s.Handler(17423), dir
}

func newGame(t *testing.T, text string) (*Server, string) {
	t.Helper()
	dir := t.TempDir()
	var archive bytes.Buffer
	z := zip.NewWriter(&archive)
	w, _ := z.CreateRaw(&zip.FileHeader{Name: `Data\Localization\english\global.ini`, Method: zip.Store, CRC32: crc32.Checksum([]byte(text), crc32.MakeTable(crc32.Castagnoli)), CompressedSize64: uint64(len(text)), UncompressedSize64: uint64(len(text))})
	w.Write([]byte(text))
	z.Close()
	for name, data := range map[string]string{"Data.p4k": archive.String(), "build_manifest.id": `{"Data":{"RequestedP4ChangeNum":"1"}}`} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s := newServer(t)
	err := s.Config.Update(func(c *config.Settings) {
		c.DataDir, c.Channels = t.TempDir(), []config.Channel{{Name: "Live", Path: dir, Live: true}}
	})
	if err != nil {
		t.Fatal(err)
	}
	return s, dir
}

func call(t *testing.T, h http.Handler, method, path, body string, into any) {
	t.Helper()
	w := send(h, method, path, "127.0.0.1:17423", "", body)
	if w.Code != 200 {
		t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
	}
	if into != nil {
		if err := json.Unmarshal(w.Body.Bytes(), into); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTagsWorkWithoutMissionInfo(t *testing.T) {
	app, dir := newGame(t, "item_NameA=Guard\r\nitem_DescA=Size: 1\\nGrade: B\\nClass: Military\r\nMission=Go\r\n")
	app.SmartCitizen = func() ([]string, error) { return []string{"Guard"}, nil }
	h := app.Handler(17423)
	var s editorState
	call(t, h, "GET", "/api/channels/live/editor", "", &s)
	if s.Pending != 1 || s.Problem == "" || len(s.Examples) != 1 {
		t.Fatalf("got %+v", s)
	}
	options, _ := json.Marshal(map[string]any{"tags": map[string]any{"components": map[string]any{"on": true, "format": "{size} {name}"}}, "missions": generate.Missions{}})
	call(t, h, "PUT", "/api/text-options", string(options), nil)
	var p editor.Preview
	call(t, h, "GET", "/api/channels/live/preview", "", &p)
	if len(p.Rows) != 1 || p.Rows[0].To != "S1 Guard" {
		t.Fatalf("got %+v", p)
	}
	call(t, h, "POST", "/api/channels/live/apply", `{"token":"`+p.Token+`"}`, &s)
	raw, err := os.ReadFile(filepath.Join(dir, "data", "Localization", "english", "global.ini"))
	if err != nil || !strings.Contains(string(raw), "item_NameA=S1 Guard\r\n") || s.Pending != 0 {
		t.Fatalf("got %q, %v, %+v", raw, err, s)
	}
	if w := send(h, "PUT", "/api/text-options", "127.0.0.1:17423", "", `{"tags":{"components":{"format":"x"}}}`); w.Code != 422 {
		t.Errorf("a bad format gave %d", w.Code)
	}
	if w := send(h, "POST", "/api/channels/live/import-smart-citizen", "127.0.0.1:17423", "", "{}"); w.Code != 422 {
		t.Errorf("an import without blueprints gave %d", w.Code)
	}
}
