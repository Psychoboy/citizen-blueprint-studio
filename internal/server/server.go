// Package server serves the UI and its API on the local machine only.
package server

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"runtime/debug"
	"strconv"
	"time"

	"citizen-blueprint-studio/internal/config"
	"citizen-blueprint-studio/internal/game"
	"citizen-blueprint-studio/internal/generate"
	"citizen-blueprint-studio/internal/owned"
	"citizen-blueprint-studio/internal/stock"
)

const PingReply = "citizen-blueprint-studio"

//go:embed ui
var ui embed.FS

type Server struct {
	Version string
	Config  *config.Store
	Stock   *stock.Cache
	// SmartCitizen returns the names of the blueprints owned in Smart Citizen.
	SmartCitizen func() ([]string, error)

	// LogPath is the file the Log page shows.
	LogPath string
	// Ask puts a yes or no question on screen, and Tell a problem. Without Ask, no question is asked.
	Ask  func(text string) bool
	Tell func(text string)

	owned   owned.Lists
	tracker tracker
	scmdb   scmdb
	bridge  bridge
	session session
}

type channelState struct {
	config.Channel
	Build   *game.Build `json:"build"`
	Problem string      `json:"problem"`
}

type state struct {
	config.Settings
	Version  string         `json:"version"`
	Channels []channelState `json:"channels"`
}

func (s *Server) Handler(port int) http.Handler {
	files, err := fs.Sub(ui, "ui")
	if err != nil {
		panic(err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(files))
	mux.HandleFunc("GET /api/ping", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(PingReply)) })
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, _ *http.Request) { reply(w, s.state(), nil) })
	mux.HandleFunc("PUT /api/settings", s.saveSettings)
	mux.HandleFunc("PUT /api/text-options", s.saveTextOptions)
	mux.HandleFunc("POST /api/detect", s.detect)
	mux.HandleFunc("POST /api/channels/{id}/check", s.check)
	s.editorRoutes(mux)
	s.logRoutes(mux)
	s.scmdbRoutes(mux)
	mux.HandleFunc("GET /api/log", s.showLog)
	root := http.NewServeMux()
	root.HandleFunc(sinkPath+"{token}", s.receive)
	root.Handle("/", localOnly(port, mux))
	return root
}

// localOnly stops other websites from reaching the API through the user's browser.
func localOnly(port int, next http.Handler) http.Handler {
	hosts := map[string]bool{}
	for _, h := range []string{"127.0.0.1", "localhost"} {
		hosts[h+":"+strconv.Itoa(port)] = true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if !hosts[r.Host] || origin != "" && origin != "http://"+r.Host {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'")
		w.Header().Set("Cache-Control", "no-cache")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) state() state {
	cur := s.Config.Get()
	out := state{Settings: cur, Version: s.Version, Channels: []channelState{}}
	for _, c := range cur.Channels {
		cs := channelState{Channel: c}
		if b, err := game.ReadBuild(c.Path); err == nil {
			cs.Build = &b
		} else {
			cs.Problem = "No game found in this folder"
		}
		out.Channels = append(out.Channels, cs)
	}
	return out
}

func (s *Server) saveSettings(w http.ResponseWriter, r *http.Request) {
	var in config.Settings
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
		reply(w, nil, errors.New("the settings could not be read"))
		return
	}
	err := s.Config.Update(func(c *config.Settings) {
		c.DataDir, c.Language, c.GameFolders, c.Channels = in.DataDir, in.Language, in.GameFolders, in.Channels
		c.AutoUpdate, c.AskUpdate = in.AutoUpdate, in.AskUpdate
	})
	reply(w, s.state(), err)
}

func (s *Server) saveTextOptions(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Tags     generate.Tags     `json:"tags"`
		Missions generate.Missions `json:"missions"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
		reply(w, nil, errors.New("the settings could not be read"))
		return
	}
	err := s.Config.Update(func(c *config.Settings) { c.Tags, c.Missions = in.Tags, in.Missions })
	reply(w, s.state(), err)
}

func (s *Server) detect(w http.ResponseWriter, _ *http.Request) {
	found := game.Detect(s.Config.Get().GameFolders)
	err := s.Config.Update(func(c *config.Settings) { c.Channels = config.AddInstalls(c.Channels, found) })
	reply(w, s.state(), err)
}

type Result struct {
	Strings   int      `json:"strings"`
	Missions  int      `json:"missions"`
	Problem   string   `json:"problem"`
	Languages []string `json:"languages"`
	Millis    int64    `json:"millis"`
}

func (s *Server) check(w http.ResponseWriter, r *http.Request) {
	cur := s.Config.Get()
	for _, c := range cur.Channels {
		if c.ID == r.PathValue("id") {
			res, err := Check(s.Stock, cur, c)
			reply(w, res, err)
			return
		}
	}
	reply(w, nil, errors.New("save this channel first"))
}

// Check reads the channel's game text and missions and reports what it found.
func Check(cache *stock.Cache, cur config.Settings, c config.Channel) (Result, error) {
	defer debug.FreeOSMemory()
	start := time.Now()
	langs, err := cache.Languages(c.Path, cur.DataDir)
	if err != nil {
		return Result{}, err
	}
	text, err := cache.Text(c.Path, cur.DataDir, cur.Language)
	if err != nil {
		return Result{}, err
	}
	dirs := make([]string, len(cur.Channels))
	for i, ch := range cur.Channels {
		dirs[i] = ch.Path
	}
	cache.Prune(dirs, cur.DataDir)
	res := Result{Strings: stock.Count(text), Languages: langs}
	if data, err := cache.Data(c.Path, cur.DataDir); err != nil {
		res.Problem = err.Error()
	} else {
		res.Missions = len(data.Contracts) + len(data.Older)
	}
	res.Millis = time.Since(start).Milliseconds()
	return res, nil
}

func reply(w http.ResponseWriter, body any, err error) {
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		w.WriteHeader(http.StatusUnprocessableEntity)
		body = map[string]string{"error": err.Error()}
	}
	json.NewEncoder(w).Encode(body)
}
