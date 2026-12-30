package server

import (
	"cmp"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"citizen-blueprint-studio/internal/config"
	"citizen-blueprint-studio/internal/ini"
)

// SCMDB documents both directions:
// https://scmdb.net/docs/sync-sink-schema.md (its page sends the user's changes to a link) and
// https://scmdb.net/docs/watcher-protocol.md (its page reads new blueprints from a local watcher).

const (
	sinkPath   = "/scmdb/"
	clientName = "citizen-blueprint-studio"
	clientVer  = "0.1"
	protocol   = "0.1.9"
)

// batchDelay groups the messages of a large import, because each group can update the game text.
var batchDelay = time.Second

var blueprintTag = regexp.MustCompile(`^[\w.-]{1,120}$`)

type scmdb struct {
	mu      sync.Mutex // guards queue and problem
	queue   []envelope
	problem string
	work    sync.Mutex // guards the state file
}

type envelope struct {
	Schema int    `json:"schema"`
	Event  string `json:"event"`
	User   struct {
		ID     string `json:"id"`
		Handle string `json:"handle"`
	} `json:"user"`
	TS      int64 `json:"ts"`
	Payload struct {
		Tag   string `json:"tag"`
		Owned []struct {
			Tag string `json:"tag"`
		} `json:"owned"`
	} `json:"payload"`
}

// scmdbState is what SCMDB has, as far as its messages tell.
type scmdbState struct {
	User     string   `json:"user"`
	Handle   string   `json:"handle"`
	Owned    []string `json:"owned"`
	Last     int64    `json:"last"`
	Snapshot int64    `json:"snapshot"`
	// Newer holds the time of each change after the snapshot, because messages can arrive in any order.
	Newer map[string]int64 `json:"newer"`
}

// apply returns the blueprints that are new in SCMDB since the last message. One that was there
// before is left out, so a blueprint the user removes in this app does not come back by itself.
func (st *scmdbState) apply(events []envelope) []string {
	slices.SortStableFunc(events, func(a, b envelope) int { return cmp.Compare(a.TS, b.TS) })
	before, now := map[string]bool{}, map[string]bool{}
	for _, tag := range st.Owned {
		before[tag], now[tag] = true, true
	}
	if st.Newer == nil {
		st.Newer = map[string]int64{}
	}
	for _, e := range events {
		st.Last = max(st.Last, e.TS)
		tag := e.Payload.Tag
		switch e.Event {
		case "blueprint.snapshot":
			if e.TS < st.Snapshot {
				continue
			}
			next := map[string]bool{}
			for _, o := range e.Payload.Owned {
				if blueprintTag.MatchString(o.Tag) {
					next[o.Tag] = true
				}
			}
			for tag, ts := range st.Newer {
				if ts <= e.TS {
					delete(st.Newer, tag)
				} else if next[tag] = now[tag]; !now[tag] {
					delete(next, tag)
				}
			}
			now, st.Snapshot = next, e.TS
		case "blueprint.owned.added", "blueprint.owned.removed":
			if e.TS <= max(st.Snapshot, st.Newer[tag]) || !blueprintTag.MatchString(tag) {
				continue
			}
			st.Newer[tag] = e.TS
			if e.Event == "blueprint.owned.added" {
				now[tag] = true
				// The user may have ticked it again after removing it here.
				delete(before, tag)
			} else {
				delete(now, tag)
			}
		}
	}
	st.Owned = []string{}
	var added []string
	for tag := range now {
		st.Owned = append(st.Owned, tag)
		if !before[tag] {
			added = append(added, tag)
		}
	}
	slices.Sort(st.Owned)
	slices.Sort(added)
	return added
}

func scmdbPath(dataDir string) string { return filepath.Join(dataDir, "scmdb.json") }

func readScmdb(dataDir string) (scmdbState, error) {
	var st scmdbState
	raw, err := os.ReadFile(scmdbPath(dataDir))
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err == nil {
		err = json.Unmarshal(raw, &st)
	}
	return st, err
}

func writeScmdb(dataDir string, st scmdbState) error {
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return config.WriteFile(scmdbPath(dataDir), raw)
}

// fromScmdb lets only SCMDB's pages use an address, and only through this computer's own name.
func fromScmdb(w http.ResponseWriter, r *http.Request, port int) bool {
	host, origin := r.Host, r.Header.Get("Origin")
	if host != fmt.Sprintf("127.0.0.1:%d", port) && host != fmt.Sprintf("localhost:%d", port) ||
		origin != "" && origin != "https://scmdb.net" && origin != "https://www.scmdb.net" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return false
	}
	if origin != "" {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Vary", "Origin")
	}
	if r.Method == http.MethodOptions {
		w.Header().Set("Access-Control-Allow-Private-Network", "true")
		w.WriteHeader(http.StatusNoContent)
		return false
	}
	return true
}

// receive answers at once and does the work later, so SCMDB's page never waits for this app.
func (s *Server) receive(w http.ResponseWriter, r *http.Request) {
	cur := s.Config.Get()
	if !fromScmdb(w, r, cur.Port) {
		return
	}
	if cur.Scmdb.Token == "" || subtle.ConstantTimeCompare([]byte(r.PathValue("token")), []byte(cur.Scmdb.Token)) != 1 {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "use POST", http.StatusMethodNotAllowed)
		return
	}
	var e envelope
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&e)
	sc := &s.scmdb
	sc.mu.Lock()
	defer sc.mu.Unlock()
	if err != nil || e.Schema != 1 || e.TS <= 0 {
		sc.problem = "SCMDB sent something this version of the app cannot read."
		http.Error(w, "not supported", http.StatusBadRequest)
		return
	}
	sc.queue = append(sc.queue, e)
	if len(sc.queue) == 1 {
		time.AfterFunc(batchDelay, s.handleMessages)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleMessages() {
	sc := &s.scmdb
	sc.work.Lock()
	defer sc.work.Unlock()
	sc.mu.Lock()
	events := sc.queue
	sc.queue = nil
	sc.mu.Unlock()
	problem, err := s.applyMessages(events)
	if err != nil {
		problem = err.Error()
	}
	if problem != "" {
		log.Printf("SCMDB: %s", problem)
	}
	sc.mu.Lock()
	sc.problem = problem
	sc.mu.Unlock()
	s.tracker.mu.Lock()
	s.tracker.version++
	s.tracker.mu.Unlock()
}

func (s *Server) applyMessages(events []envelope) (problem string, err error) {
	cur := s.Config.Get()
	st, err := readScmdb(cur.DataDir)
	if err != nil {
		return "", err
	}
	events = slices.DeleteFunc(events, func(e envelope) bool {
		if st.User == "" {
			st.User = e.User.ID
		}
		if e.User.ID != st.User {
			problem = fmt.Sprintf("Changes from another SCMDB account (%s) were left out. Make a new link to switch accounts.", cmp.Or(e.User.Handle, "no name"))
			return true
		}
		st.Handle = e.User.Handle
		return false
	})
	if len(events) == 0 {
		return problem, nil
	}
	added := st.apply(events)
	log.Printf("SCMDB: %d messages, it has %d blueprints", len(events), len(st.Owned))
	have, err := s.owned.Get(cur.DataDir, liveList(cur))
	if err != nil {
		return problem, err
	}
	added = slices.DeleteFunc(added, func(tag string) bool { return have[tag] })
	if err := s.addFound(cur, liveList(cur), added, "SCMDB"); err != nil {
		return problem, err
	}
	return problem, writeScmdb(cur.DataDir, st)
}

// liveList is a channel that uses the shared list, the only one SCMDB syncs.
func liveList(cur config.Settings) config.Channel {
	for _, c := range cur.Channels {
		if c.Live {
			return c
		}
	}
	return config.Channel{ID: "live", Name: "LIVE", Live: true}
}

type scmdbStatus struct {
	Link      string         `json:"link"`
	Handle    string         `json:"handle"`
	Last      int64          `json:"last"`
	Known     bool           `json:"known"`
	Problem   string         `json:"problem"`
	OnlyThere []blueprintRow `json:"onlyThere"`
	OnlyHere  []blueprintRow `json:"onlyHere"`
	Watcher   bool           `json:"watcher"`
	Pages     int            `json:"pages"`
	Blocked   string         `json:"blocked"`
	Version   int            `json:"version"`
}

func (s *Server) scmdbStatus() (scmdbStatus, error) {
	cur := s.Config.Get()
	out := scmdbStatus{OnlyThere: []blueprintRow{}, OnlyHere: []blueprintRow{}, Watcher: cur.Scmdb.Watcher}
	out.Pages, out.Blocked = s.bridge.status()
	s.scmdb.mu.Lock()
	out.Problem = s.scmdb.problem
	s.scmdb.mu.Unlock()
	if cur.Scmdb.Token != "" {
		out.Link = fmt.Sprintf("http://127.0.0.1:%d%s%s", cur.Port, sinkPath, cur.Scmdb.Token)
	}
	st, err := readScmdb(cur.DataDir)
	if err != nil {
		return out, err
	}
	have, err := s.owned.Get(cur.DataDir, liveList(cur))
	if err != nil {
		return out, err
	}
	out.Handle, out.Last, out.Known = st.Handle, st.Last, st.Snapshot > 0
	s.tracker.mu.Lock()
	defer s.tracker.mu.Unlock()
	out.Version = s.tracker.version
	n := s.tracker.liveNames()
	row := func(tag string, owned bool) blueprintRow {
		return blueprintRow{Tag: tag, Name: cmp.Or(n.english[tag], tag), Owned: owned}
	}
	there := map[string]bool{}
	for _, tag := range st.Owned {
		if there[tag] = true; !have[tag] {
			out.OnlyThere = append(out.OnlyThere, row(tag, false))
		}
	}
	for tag := range have {
		// SCMDB counts the starter blueprints as owned without storing them.
		if !there[tag] && !slices.Contains(n.starters, tag) {
			out.OnlyHere = append(out.OnlyHere, row(tag, true))
		}
	}
	slices.SortFunc(out.OnlyHere, func(a, b blueprintRow) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.Tag, b.Tag))
	})
	return out, nil
}

// liveNames needs the lock. It is empty until the logs of a live channel have been read.
func (t *tracker) liveNames() names {
	for _, f := range t.followers {
		if f.channel.Live && f.names != nil {
			return *f.names
		}
	}
	return names{}
}

type importFile struct {
	Schema     int               `json:"exportSchemaVersion"`
	Protocol   string            `json:"watcherVersion"`
	Client     string            `json:"client"`
	ClientVer  string            `json:"clientVersion"`
	Channel    string            `json:"channel"`
	ExportedAt string            `json:"exportedAt"`
	Missions   []struct{}        `json:"missions"`
	Blueprints []importBlueprint `json:"blueprints"`
}

type importBlueprint struct {
	Name string `json:"productName"`
	Tag  string `json:"tag"`
}

func newImportFile() importFile {
	return importFile{1, protocol, clientName, clientVer, "LIVE", time.Now().UTC().Format(time.RFC3339), []struct{}{}, []importBlueprint{}}
}

// scmdbExport has every owned blueprint, also those SCMDB already has.
func (s *Server) scmdbExport(e *opened) (exportFile, error) {
	if !e.channel.Live {
		return exportFile{}, errors.New("SCMDB takes only the list that LIVE and HOTFIX share")
	}
	data, err := s.Stock.Data(e.channel.Path, e.dataDir)
	if err != nil {
		return exportFile{}, err
	}
	starter := map[string]bool{}
	for _, b := range data.Blueprints {
		starter[b.Tag] = starters[ini.Fold(b.NameKey)]
	}
	file := newImportFile()
	for _, b := range e.ownedEntries() {
		if !starter[b.Tag] {
			file.Blueprints = append(file.Blueprints, importBlueprint{b.Name, b.Tag})
		}
	}
	raw, err := json.Marshal(file)
	return exportFile{Name: "all-blueprints-for-scmdb-" + time.Now().Format("2006-01-02") + ".json", Text: string(raw)}, err
}

func (s *Server) scmdbRoutes(mux *http.ServeMux) {
	status := func(w http.ResponseWriter, err error) {
		if err != nil {
			reply(w, nil, err)
			return
		}
		out, err := s.scmdbStatus()
		reply(w, out, err)
	}
	mux.HandleFunc("GET /api/scmdb", func(w http.ResponseWriter, _ *http.Request) { status(w, nil) })
	// A new link stops the old one and forgets what the old account had.
	mux.HandleFunc("POST /api/scmdb/link", func(w http.ResponseWriter, _ *http.Request) {
		s.scmdb.work.Lock()
		defer s.scmdb.work.Unlock()
		err := s.Config.Update(func(c *config.Settings) { c.Scmdb.Token = rand.Text() })
		if err == nil {
			err = writeScmdb(s.Config.Get().DataDir, scmdbState{})
		}
		s.scmdb.mu.Lock()
		s.scmdb.queue, s.scmdb.problem = nil, ""
		s.scmdb.mu.Unlock()
		status(w, err)
	})
	mux.HandleFunc("PUT /api/scmdb/watcher", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			On bool `json:"on"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<10)).Decode(&in); err != nil {
			status(w, errors.New("the request could not be read"))
			return
		}
		err := s.Config.Update(func(c *config.Settings) { c.Scmdb.Watcher = in.On })
		s.bridge.sync(s, s.Config.Get())
		status(w, err)
	})
	mux.HandleFunc("PUT /api/scmdb/owned", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Key   string `json:"key"`
			Owned bool   `json:"owned"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<10)).Decode(&in); err != nil || !blueprintTag.MatchString(in.Key) {
			status(w, errors.New("the request could not be read"))
			return
		}
		cur := s.Config.Get()
		_, err := s.owned.Set(cur.DataDir, liveList(cur), in.Owned, in.Key)
		status(w, err)
	})
	mux.HandleFunc("GET /api/scmdb/import-file", func(w http.ResponseWriter, _ *http.Request) {
		st, err := s.scmdbStatus()
		if err != nil {
			reply(w, nil, err)
			return
		}
		out := newImportFile()
		for _, b := range st.OnlyHere {
			out.Blueprints = append(out.Blueprints, importBlueprint{b.Name, b.Tag})
		}
		w.Header().Set("Content-Disposition", `attachment; filename="blueprints-for-scmdb.json"`)
		reply(w, out, nil)
	})
}
