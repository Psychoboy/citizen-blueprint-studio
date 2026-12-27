package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"citizen-blueprint-studio/internal/config"
	"citizen-blueprint-studio/internal/editor"
	"citizen-blueprint-studio/internal/gamedata"
)

const live = "/api/channels/live/"

type fixture struct {
	*testing.T
	*Server
	h    http.Handler
	dir  string
	log  string
	time int
}

// follow serves a game with a mission that can give the blueprints A and B. C and D share a name.
func follow(t *testing.T) *fixture {
	t.Helper()
	s, dir := newGame(t, "item_A=Guard\r\nitem_B=Shield\r\nitem_C=Twin\r\nitem_D=Twin\r\nitem_Namebehr_rifle_ballistic_01=Rifle\r\nM_title=Job\r\nM_desc=Do it\r\n")
	cur := s.Config.Get()
	if _, err := s.Stock.Text(dir, cur.DataDir, "english"); err != nil {
		t.Fatal(err)
	}
	cached, _ := filepath.Glob(filepath.Join(cur.DataDir, "cache", "stock", "*"))
	raw, _ := json.Marshal(gamedata.Data{
		Format:     gamedata.Format,
		Blueprints: []gamedata.Blueprint{{Tag: "A", NameKey: "item_A"}, {Tag: "B", NameKey: "item_B"}, {Tag: "C", NameKey: "item_C"}, {Tag: "D", NameKey: "item_D"}, {Tag: "R", NameKey: "item_Namebehr_rifle_ballistic_01"}},
		Pools:      map[string]gamedata.Pool{"p": {Name: "p", Items: []int{0, 1}}},
		Contracts:  []gamedata.Contract{{TitleKey: "M_title", DescKey: "M_desc", Rewards: []gamedata.Reward{{Pool: "p", Chance: 1}}}},
	})
	if err := os.WriteFile(filepath.Join(cached[0], "missions.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return &fixture{T: t, Server: s, h: s.Handler(17423), dir: dir, log: filepath.Join(dir, "Game.log")}
}

func (f *fixture) receive(names ...string) {
	f.Helper()
	log, err := os.OpenFile(f.log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		f.Fatal(err)
	}
	defer log.Close()
	for _, name := range names {
		f.time++
		fmt.Fprintf(log, "<2026-06-01T10:%02d:00.000Z> [Notice] <SHUDEvent_OnNotification> Added notification \"Received Blueprint: %s: \" [3] to queue.\r\n", f.time, name)
	}
}

func (f *fixture) owned(want ...string) {
	f.Helper()
	have, err := f.Server.owned.Get(f.Config.Get().DataDir, f.Config.Get().Channels[0])
	if err != nil || len(have) != len(want) || slices.ContainsFunc(want, func(t string) bool { return !have[t] }) {
		f.Errorf("owned %v, want %v, %v", have, want, err)
	}
}

func (f *fixture) get(path string, into any) { f.Helper(); call(f.T, f.h, "GET", live+path, "", into) }

func (f *fixture) apply() {
	f.Helper()
	var p editor.Preview
	f.get("preview", &p)
	call(f.T, f.h, "POST", live+"apply", `{"token":"`+p.Token+`"}`, nil)
}

func (f *fixture) installed() string {
	raw, _ := os.ReadFile(filepath.Join(f.dir, "data", "Localization", "english", "global.ini"))
	return string(raw)
}

func (f *fixture) pending() int {
	f.Helper()
	var s editorState
	f.get("editor", &s)
	return s.Pending
}

func TestLogsMarkBlueprints(t *testing.T) {
	f := follow(t)
	f.receive("Guard [MIL-S1-B]", "Twin", "Mystery")
	f.track()
	f.owned("A", "R")
	if f.installed() != "" {
		t.Error("the game text was written before the user ever applied it")
	}
	var s logStatus
	f.get("logs", &s)
	if s.Reading || s.Last != "Mystery" || len(s.Review) != 2 || len(s.Review[0].Choices) != 2 || len(s.Review[1].Choices) != 0 {
		t.Fatalf("got %+v", s)
	}
	call(t, f.h, "PUT", live+"logs/reviewed", `{"name":"Mystery"}`, &s)
	if len(s.Review) != 1 {
		t.Errorf("got %+v", s.Review)
	}

	// A blueprint the user removed stays removed, also after the app starts again.
	call(t, f.h, "PUT", live+"blueprints", `{"key":"A","owned":false}`, nil)
	f.tracker = tracker{}
	f.receive("Shield")
	f.track()
	f.owned("B", "R")
	f.get("logs", &s)
	if len(s.Review) != 1 || s.Review[0].Name != "Twin" {
		t.Errorf("got %+v", s.Review)
	}
	f.tracker.wake = make(chan struct{}, 1)
	call(t, f.h, "POST", live+"logs/reread", "{}", &s)
	if !s.Reading || s.Total != 0 || len(f.tracker.wake) != 1 {
		t.Errorf("reading again did not start: %+v", s)
	}
	f.track()
	f.owned("A", "B", "R")
	if f.get("logs", &s); s.Reading {
		t.Error("still reading after the end")
	}
}

func TestReclassifiedChannelReadsItsLogsAgain(t *testing.T) {
	f := follow(t)
	f.receive("Guard")
	f.track()
	f.Config.Update(func(c *config.Settings) { c.Channels[0].Live = false })
	f.owned()
	f.track()
	f.owned("A", "R")
}

func TestNewBlueprintUpdatesTheGame(t *testing.T) {
	f := follow(t)
	f.track()
	f.apply()
	if strings.Contains(f.installed(), "[Owned]") {
		t.Fatal("nothing is owned yet")
	}
	f.receive("Guard")
	f.track()
	if !strings.Contains(f.installed(), "Guard <EM4>[Owned]</EM4>") || f.pending() != 0 {
		t.Errorf("not updated: %s", f.installed())
	}

	// Changes the user did not apply are never applied along with a blueprint.
	call(t, f.h, "PUT", live+"strings", `{"key":"item_C","value":"Mine"}`, nil)
	before := f.installed()
	f.receive("Shield")
	f.track()
	f.owned("A", "B", "R")
	if f.installed() != before || f.pending() == 0 {
		t.Error("an unfinished change was applied")
	}
	f.apply()

	f.Config.Update(func(c *config.Settings) { c.AutoUpdate = false })
	call(t, f.h, "PUT", live+"blueprints", `{"key":"A","owned":false}`, nil)
	f.apply()
	before = f.installed()
	f.receive("Guard")
	f.track()
	if f.installed() != before {
		t.Error("the game was updated with the option off")
	}
}

func TestAskToUpdate(t *testing.T) {
	f := follow(t)
	asked, answer := make(chan string, 1), make(chan bool)
	f.Ask = func(text string) bool { asked <- text; return <-answer }
	f.Tell = func(text string) { t.Error(text) }
	settle := func() {
		f.session.release()
		f.session.mu.Lock()
		f.session.used = time.Now().Add(-askAfter)
		f.session.mu.Unlock()
	}
	check := func(want bool) {
		t.Helper()
		settle()
		f.track()
		if got := f.tracker.isAsking(); got != want {
			t.Fatalf("asked: %v, want %v", got, want)
		}
	}
	reply := func(yes bool) {
		<-asked
		answer <- yes
		for f.tracker.isAsking() {
			time.Sleep(time.Millisecond)
		}
	}
	check(false)
	f.apply()
	check(false)

	call(t, f.h, "PUT", live+"strings", `{"key":"item_C","value":"Mine"}`, nil)
	f.track()
	if f.tracker.isAsking() {
		t.Fatal("asked while the page is in use")
	}
	check(true)
	reply(false)
	check(false)
	f.tracker.mu.Lock()
	f.tracker.followers = nil
	f.tracker.mu.Unlock()
	check(false)

	call(t, f.h, "PUT", live+"strings", `{"key":"item_C","value":"Other"}`, nil)
	check(true)
	reply(true)
	if !strings.Contains(f.installed(), "item_C=Other") {
		t.Error("the answer Yes did not update the game")
	}
	check(false)

	// Going back to the original text is a choice, not something to be reminded of.
	call(t, f.h, "POST", live+"uninstall", "{}", nil)
	check(false)
}
