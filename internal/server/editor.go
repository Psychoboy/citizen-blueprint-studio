package server

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"citizen-blueprint-studio/internal/config"
	"citizen-blueprint-studio/internal/editor"
	"citizen-blueprint-studio/internal/game"
	"citizen-blueprint-studio/internal/generate"
	"citizen-blueprint-studio/internal/ini"
	"citizen-blueprint-studio/internal/owned"
)

const (
	idleRelease = 2 * time.Minute
	pageSize    = 100
	// maxRequest leaves room for an imported file.
	maxRequest = 8 << 20
)

// session keeps one editor loaded while the page is in use and frees it when idle.
type session struct {
	mu     sync.Mutex
	open   *opened
	target editor.Target
	build  string
	timer  *time.Timer
	used   time.Time // by the page
}

// opened is a loaded editor with what was generated for it.
type opened struct {
	*editor.Editor
	channel    config.Channel
	dataDir    string
	recipe     string
	blueprints []generate.Blueprint
	missions   []generate.Mission
	examples   []generate.Example
	owned      map[string]bool
	problem    string
}

func (s *Server) use(id string, heavy bool, fn func(*opened) error) error {
	ses, cur := &s.session, s.Config.Get()
	ses.mu.Lock()
	defer ses.mu.Unlock()
	for _, c := range cur.Channels {
		if c.ID != id {
			continue
		}
		build, err := game.ReadBuild(c.Path)
		if err != nil {
			return err
		}
		target := editor.Target{Channel: c.ID, GameDir: c.Path, DataDir: cur.DataDir, Language: cur.Language}
		if ses.open == nil || ses.target != target || ses.build != build.ID {
			ses.open, heavy = nil, true
			text, err := s.Stock.Text(c.Path, cur.DataDir, cur.Language)
			if err != nil {
				return err
			}
			ed, err := editor.Open(target, text)
			if err != nil {
				return err
			}
			log.Printf("%s: game text loaded, build %s", c.Name, build.ID)
			ses.open, ses.target, ses.build = &opened{Editor: ed, dataDir: cur.DataDir}, target, build.ID
		}
		if ses.timer != nil {
			ses.timer.Stop()
		}
		ses.timer = time.AfterFunc(idleRelease, ses.release)
		ses.open.channel = c
		generated, err := s.generate(ses.open, cur)
		if err != nil {
			return err
		}
		if generated || heavy {
			defer debug.FreeOSMemory()
		}
		return fn(ses.open)
	}
	return errors.New("this channel no longer exists")
}

// generate writes the tags and mission info again if the options or owned blueprints changed.
func (s *Server) generate(o *opened, cur config.Settings) (bool, error) {
	have, err := s.owned.Get(cur.DataDir, o.channel)
	if err != nil {
		return false, err
	}
	recipe, err := json.Marshal([]any{cur.Tags, cur.Missions, have})
	if err != nil || o.recipe == string(recipe) {
		return false, err
	}
	in := generate.Input{Language: o.Stock, English: o.Stock, Owned: have, Tags: cur.Tags, Missions: cur.Missions}
	if cur.Language != "english" {
		text, err := s.Stock.Text(o.channel.Path, cur.DataDir, "english")
		if err != nil {
			return false, err
		}
		english := map[string]string{}
		for _, e := range ini.Parse(string(text)) {
			english[ini.Fold(e.Key)] = e.Value
		}
		in.English = func(fold string) (string, bool) { v, ok := english[fold]; return v, ok }
	}
	for fold := range o.Keys {
		if generate.IsItemName(fold) {
			in.Names = append(in.Names, fold)
		}
	}
	o.problem = ""
	in.Data, err = s.Stock.Data(o.channel.Path, cur.DataDir)
	if err != nil {
		in.Data, o.problem = nil, "Mission info is left out: "+err.Error()
	} else if len(in.Data.Missing) > 0 {
		o.problem = "Some mission or blueprint info is left out, because this version of the game stores it differently: " + strings.Join(in.Data.Missing, ", ")
	}
	r := in.Run()
	o.Generate(r.Text)
	o.recipe, o.blueprints, o.missions, o.examples, o.owned = string(recipe), r.Blueprints, r.Missions, r.Examples, have
	return true, nil
}

func (s *session) release() {
	s.mu.Lock()
	if s.open != nil {
		log.Print("Game text freed from memory")
	}
	s.open = nil
	s.mu.Unlock()
	debug.FreeOSMemory()
}

// idle reports for how long the page has not used an editor. It is zero while one is loaded.
func (s *session) idle() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.open != nil {
		return 0
	}
	return time.Since(s.used)
}

type editorState struct {
	editor.Info
	Pending  int                `json:"pending"`
	Backups  []editor.Backup    `json:"backups"`
	Examples []generate.Example `json:"examples"`
	Problem  string             `json:"problem"`
}

func describe(e *opened) (any, error) {
	pending, err := e.Pending()
	if err != nil {
		return nil, err
	}
	backups, err := e.Backups()
	return editorState{e.Info(), pending, backups, e.examples, e.problem}, err
}

func (s *Server) editorRoutes(mux *http.ServeMux) {
	type input struct {
		Key   string  `json:"key"`
		Value *string `json:"value"`
		Drop  bool    `json:"drop"`
		Token string  `json:"token"`
		Name  string  `json:"name"`
		Owned bool    `json:"owned"`
		File  string  `json:"file"`
	}
	handle := func(pattern string, fn func(*opened, *http.Request, input) (any, error)) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			var in input
			if r.Method != http.MethodGet {
				if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequest)).Decode(&in); err != nil {
					reply(w, nil, errors.New("the request could not be read"))
					return
				}
			}
			var out any
			err := s.use(r.PathValue("id"), r.Method == http.MethodPost, func(e *opened) (err error) {
				s.session.used = time.Now()
				out, err = fn(e, r, in)
				return err
			})
			reply(w, out, err)
		})
	}
	const base = "/api/channels/{id}/"
	handle("GET "+base+"editor", func(e *opened, _ *http.Request, _ input) (any, error) { return describe(e) })
	handle("GET "+base+"strings", func(e *opened, r *http.Request, _ input) (any, error) {
		q := r.URL.Query()
		offset, _ := strconv.Atoi(q.Get("offset"))
		return e.Search(q.Get("q"), q.Get("filter"), max(offset, 0), pageSize), nil
	})
	handle("PUT "+base+"strings", func(e *opened, _ *http.Request, in input) (any, error) {
		row, warnings, err := e.Set(in.Key, in.Value)
		return map[string]any{"row": row, "warnings": warnings}, err
	})
	handle("GET "+base+"preview", func(e *opened, _ *http.Request, _ input) (any, error) { return e.Preview(pageSize) })
	handle("PUT "+base+"drop", func(e *opened, _ *http.Request, in input) (any, error) {
		e.SetDrop(in.Drop)
		return e.Preview(pageSize)
	})
	handle("POST "+base+"apply", func(e *opened, _ *http.Request, in input) (any, error) {
		if err := e.Apply(in.Token); err != nil {
			return nil, err
		}
		log.Printf("%s: game text applied", e.channel.Name)
		return describe(e)
	})
	handle("POST "+base+"restore", func(e *opened, _ *http.Request, in input) (any, error) {
		if err := e.Restore(in.Name); err != nil {
			return nil, err
		}
		log.Printf("%s: backup %s restored", e.channel.Name, in.Name)
		return describe(e)
	})
	handle("POST "+base+"uninstall", func(e *opened, _ *http.Request, _ input) (any, error) {
		if err := e.Uninstall(); err != nil {
			return nil, err
		}
		log.Printf("%s: back to the original game text", e.channel.Name)
		return describe(e)
	})
	handle("GET "+base+"blueprints", func(e *opened, r *http.Request, _ input) (any, error) {
		q := r.URL.Query()
		offset, _ := strconv.Atoi(q.Get("offset"))
		return e.search(blueprintFilter{q.Get("q"), q.Get("filter"), q.Get("type"), q.Get("maker"), q.Get("mission"), q.Get("material")}, max(offset, 0)), nil
	})
	handle("GET "+base+"blueprints/choices", func(e *opened, _ *http.Request, _ input) (any, error) { return e.choices(), nil })
	handle("GET "+base+"blueprints/{tag}/missions", func(e *opened, r *http.Request, _ input) (any, error) {
		data, err := s.Stock.Data(e.channel.Path, e.dataDir)
		if err != nil {
			return nil, err
		}
		return generate.Input{Language: e.Stock, Data: data, Owned: e.owned}.Sources(r.PathValue("tag")), nil
	})
	handle("GET "+base+"blueprints/{tag}/recipe", func(e *opened, r *http.Request, _ input) (any, error) {
		data, err := s.Stock.Data(e.channel.Path, e.dataDir)
		if err != nil {
			return nil, err
		}
		return generate.Input{Language: e.Stock, Data: data}.Recipe(r.PathValue("tag")), nil
	})
	handle("GET "+base+"missions", func(e *opened, r *http.Request, _ input) (any, error) {
		q := r.URL.Query()
		offset, _ := strconv.Atoi(q.Get("offset"))
		return e.searchMissions(missionFilter{q.Get("q"), q.Get("filter"), q.Get("giver"), q.Get("type"), q.Get("system"), q.Get("sort")}, max(offset, 0)), nil
	})
	handle("GET "+base+"missions/choices", func(e *opened, _ *http.Request, _ input) (any, error) { return e.missionChoices(), nil })
	handle("GET "+base+"missions/details", func(e *opened, r *http.Request, _ input) (any, error) {
		data, err := s.Stock.Data(e.channel.Path, e.dataDir)
		if err != nil {
			return nil, err
		}
		return e.missionDetails(data, r.URL.Query().Get("title")), nil
	})
	handle("PUT "+base+"blueprints", func(e *opened, _ *http.Request, in input) (any, error) {
		if !slices.ContainsFunc(e.blueprints, func(b generate.Blueprint) bool { return b.Tag == in.Key }) {
			return nil, errors.New("this version of the game does not have that blueprint")
		}
		_, err := s.owned.Set(e.dataDir, e.channel, in.Owned, in.Key)
		return struct{}{}, err
	})
	handle("POST "+base+"import-smart-citizen", func(e *opened, _ *http.Request, _ input) (any, error) {
		names, err := s.SmartCitizen()
		if err != nil {
			return nil, err
		}
		list := make([]owned.Entry, len(names))
		for i, name := range names {
			list[i].Name = name
		}
		return s.importOwned(e, list, "Smart Citizen")
	})
	handle("POST "+base+"blueprints/import", func(e *opened, _ *http.Request, in input) (any, error) {
		list, err := owned.ParseFile(in.File)
		if err != nil {
			return nil, err
		}
		return s.importOwned(e, list, "a file")
	})
	handle("GET "+base+"blueprints/export", func(e *opened, r *http.Request, _ input) (any, error) {
		format := r.URL.Query().Get("format")
		if format == "scmdb" {
			return s.scmdbExport(e)
		}
		return e.export(format == "csv")
	})
}
