// Package config holds the user's settings and their file.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"citizen-blueprint-studio/internal/game"
	"citizen-blueprint-studio/internal/generate"
)

const appName = "Citizen Blueprint Studio"

type Channel struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
	Live bool   `json:"live"`
}

type Settings struct {
	Port     int    `json:"port"`
	DataDir  string `json:"dataDir"`
	Language string `json:"language"`
	// GameFolders are extra places to look for installs.
	GameFolders []string  `json:"gameFolders"`
	Channels    []Channel `json:"channels"`
	// AutoUpdate updates the game text when a log shows a new blueprint. AskUpdate offers to
	// update it when it is out of date for another reason.
	AutoUpdate bool `json:"autoUpdate"`
	AskUpdate  bool `json:"askUpdate"`

	Scmdb Scmdb `json:"scmdb"`

	Tags     generate.Tags     `json:"tags"`
	Missions generate.Missions `json:"missions"`
}

// Scmdb holds the sync options. Token is the secret part of the link SCMDB sends to, and Watcher
// lets the SCMDB page read new blueprints from this app.
type Scmdb struct {
	Token       string `json:"token"`
	Watcher     bool   `json:"watcher"`
	WatcherPort int    `json:"watcherPort"`
}

type Store struct {
	mu   sync.Mutex
	path string
	cur  Settings
}

func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, appName, "config.json"), err
}

func Open(path string) (*Store, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	s := &Store{path: path, cur: Settings{Port: 17423, DataDir: filepath.Join(cache, appName), Language: "english", AutoUpdate: true, AskUpdate: true, Scmdb: Scmdb{WatcherPort: 23456}, Tags: generate.DefaultTags(), Missions: generate.DefaultMissions()}}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		s.cur.Channels = AddInstalls(nil, game.Detect(nil))
		return s, s.save(s.cur)
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &s.cur); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if err := s.cur.validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return s, nil
}

func (s *Store) Get() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.cur
	c.Channels = slices.Clone(c.Channels)
	return c
}

// Update applies change to a copy and keeps it only if it is valid and saved.
func (s *Store) Update(change func(*Settings)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.cur
	next.Channels = slices.Clone(next.Channels)
	change(&next)
	if err := next.validate(); err != nil {
		return err
	}
	return s.save(next)
}

func (s *Store) save(next Settings) error {
	raw, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	if err := WriteFile(s.path, raw); err != nil {
		return err
	}
	s.cur = next
	return nil
}

func (s *Settings) validate() error {
	if s.Port < 1024 || s.Port > 65535 {
		return errors.New("the port must be between 1024 and 65535")
	}
	if p := s.Scmdb.WatcherPort; p < 1024 || p > 65535 || p == s.Port {
		return errors.New("the SCMDB watcher port must be between 1024 and 65535, and not the app's own port")
	}
	s.DataDir = strings.TrimSpace(s.DataDir)
	if !filepath.IsAbs(s.DataDir) {
		return errors.New("the data folder must be a full path")
	}
	if s.Language == "" {
		return errors.New("choose a language")
	}
	if err := s.Tags.Validate(); err != nil {
		return err
	}
	folders := []string{}
	for _, f := range s.GameFolders {
		if f = strings.TrimSpace(f); f == "" || slices.Contains(folders, f) {
			continue
		}
		if !filepath.IsAbs(f) {
			return fmt.Errorf("%s is not a full folder path", f)
		}
		folders = append(folders, f)
	}
	s.GameFolders = folders
	if s.Channels == nil {
		s.Channels = []Channel{}
	}
	ids, names := map[string]bool{}, map[string]bool{}
	for i := range s.Channels {
		c := &s.Channels[i]
		c.Name, c.Path = strings.TrimSpace(c.Name), strings.TrimSpace(c.Path)
		if c.Name == "" {
			return errors.New("every channel needs a name")
		}
		if !filepath.IsAbs(c.Path) {
			return fmt.Errorf("%s needs the full path of its game folder", c.Name)
		}
		if c.ID == "" {
			c.ID = newID(c.Name, s.Channels)
		}
		if ids[c.ID] || names[strings.ToLower(c.Name)] {
			return fmt.Errorf("two channels are called %s", c.Name)
		}
		ids[c.ID], names[strings.ToLower(c.Name)] = true, true
	}
	return nil
}

// AddInstalls adds installs whose folder is not listed yet. Channel IDs never change, so
// ownership and edits survive a rename.
func AddInstalls(channels []Channel, found []game.Install) []Channel {
	for _, in := range found {
		if slices.ContainsFunc(channels, func(c Channel) bool { return strings.EqualFold(filepath.Clean(c.Path), in.Path) }) {
			continue
		}
		name := in.Name
		for n := 2; slices.ContainsFunc(channels, func(c Channel) bool { return strings.EqualFold(c.Name, name) }); n++ {
			name = fmt.Sprintf("%s %d", in.Name, n)
		}
		channels = append(channels, Channel{ID: newID(name, channels), Name: name, Path: in.Path, Live: game.IsLiveName(in.Name)})
	}
	return channels
}

func newID(name string, channels []Channel) string {
	base := strings.Trim(strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			return r
		}
		return '-'
	}, strings.ToLower(name)), "-")
	if base == "" {
		base = "channel"
	}
	id := base
	for n := 2; slices.ContainsFunc(channels, func(c Channel) bool { return c.ID == id }); n++ {
		id = fmt.Sprintf("%s-%d", base, n)
	}
	return id
}
