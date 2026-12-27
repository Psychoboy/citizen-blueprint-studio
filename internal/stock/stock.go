// Package stock provides the game's original text and mission facts, cached per game build.
package stock

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"citizen-blueprint-studio/internal/config"
	"citizen-blueprint-studio/internal/game"
	"citizen-blueprint-studio/internal/gamedata"
	"citizen-blueprint-studio/internal/p4k"
)

const (
	maxText     = 128 << 20
	maxDatabase = 2 << 30
)

var (
	prefix   = []byte(`data\localization\`)
	suffix   = []byte(`\global.ini`)
	database = []byte(`data\game2.dcb`)
)

type index struct {
	Languages map[string]p4k.Entry `json:"languages"`
	Database  *p4k.Entry           `json:"database"`
}

type Cache struct {
	mu sync.Mutex
}

type source struct {
	archive string
	dir     string
}

func open(gameDir, dataDir string) (source, error) {
	archive := game.ArchivePath(gameDir)
	info, err := os.Stat(archive)
	if err != nil {
		return source{}, fmt.Errorf("Data.p4k was not found in %s", gameDir)
	}
	build, err := game.ReadBuild(gameDir)
	if err != nil {
		return source{}, err
	}
	// Size and time are part of the key because the launcher can patch the archive before the manifest.
	key := fmt.Sprintf("%s-%x-%x", build.ID, info.Size(), info.ModTime().Unix())
	return source{archive: archive, dir: filepath.Join(dataDir, "cache", "stock", key)}, nil
}

// Languages lists the languages the game ships, by folder name.
func (c *Cache) Languages(gameDir, dataDir string) ([]string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	src, err := open(gameDir, dataDir)
	if err != nil {
		return nil, err
	}
	index, err := src.index()
	if err != nil {
		return nil, err
	}
	var out []string
	for lang := range index.Languages {
		out = append(out, lang)
	}
	slices.Sort(out)
	return out, nil
}

func (c *Cache) Text(gameDir, dataDir, language string) ([]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	src, err := open(gameDir, dataDir)
	if err != nil {
		return nil, err
	}
	index, err := src.index()
	if err != nil {
		return nil, err
	}
	entry, ok := index.Languages[language]
	if !ok {
		return nil, fmt.Errorf("the game has no text for %s", language)
	}
	file := filepath.Join(src.dir, language+".ini")
	if text, err := os.ReadFile(file); err == nil && uint64(len(text)) == entry.Size {
		return text, nil
	}
	f, err := os.Open(src.archive)
	if err != nil {
		return nil, explain(err)
	}
	defer f.Close()
	text, err := p4k.Read(f, entry, maxText)
	if err != nil {
		return nil, explain(err)
	}
	return text, config.WriteFile(file, text)
}

// Data returns the mission and blueprint facts of the installed build.
func (c *Cache) Data(gameDir, dataDir string) (*gamedata.Data, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	src, err := open(gameDir, dataDir)
	if err != nil {
		return nil, err
	}
	file := filepath.Join(src.dir, "missions.json")
	if raw, err := os.ReadFile(file); err == nil {
		var data gamedata.Data
		if json.Unmarshal(raw, &data) == nil && data.Format == gamedata.Format {
			return &data, nil
		}
	}
	index, err := src.index()
	if err != nil {
		return nil, err
	}
	if index.Database == nil {
		return nil, errors.New("Data.p4k has no mission database")
	}
	data, err := src.extract(*index.Database)
	if err != nil {
		return nil, explain(err)
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	return data, config.WriteFile(file, raw)
}

// extract unpacks the database to a temporary file, because it is far too large to keep in memory.
func (s source) extract(e p4k.Entry) (*gamedata.Data, error) {
	f, err := os.Open(s.archive)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return nil, err
	}
	leftovers, _ := filepath.Glob(filepath.Join(s.dir, "database-*.tmp"))
	for _, old := range leftovers {
		os.Remove(old)
	}
	tmp, err := os.CreateTemp(s.dir, "database-*.tmp")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if err := p4k.Unpack(f, e, tmp, maxDatabase); err != nil {
		return nil, err
	}
	return gamedata.Extract(tmp, int64(e.Size))
}

func (s source) index() (index, error) {
	file := filepath.Join(s.dir, "files.json")
	var saved index
	if raw, err := os.ReadFile(file); err == nil && json.Unmarshal(raw, &saved) == nil && len(saved.Languages) > 0 {
		return saved, nil
	}
	f, err := os.Open(s.archive)
	if err != nil {
		return index{}, explain(err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return index{}, explain(err)
	}
	entries, err := p4k.List(f, info.Size(), func(name []byte) bool {
		return bytes.EqualFold(name, database) || len(name) > len(prefix)+len(suffix) &&
			bytes.EqualFold(name[:len(prefix)], prefix) && bytes.EqualFold(name[len(name)-len(suffix):], suffix)
	})
	if err != nil {
		return index{}, explain(err)
	}
	found := index{Languages: map[string]p4k.Entry{}}
	for _, e := range entries {
		if bytes.EqualFold([]byte(e.Name), database) {
			found.Database = &e
			continue
		}
		lang := strings.ToLower(e.Name[len(prefix) : len(e.Name)-len(suffix)])
		if filepath.IsLocal(lang) && !strings.ContainsAny(lang, `/\:`) {
			found.Languages[lang] = e
		}
	}
	if len(found.Languages) == 0 {
		return index{}, errors.New("Data.p4k has no localization files")
	}
	raw, err := json.Marshal(found)
	if err != nil {
		return index{}, err
	}
	return found, config.WriteFile(file, raw)
}

func explain(err error) error {
	switch {
	case isLocked(err):
		return errors.New("Data.p4k is in use. Wait for the launcher to finish updating or verifying, then try again")
	case errors.Is(err, p4k.ErrFormat):
		return errors.New("Data.p4k could not be read. If the game is updating, wait for it to finish, then try again")
	}
	return err
}

// Prune removes text cached for builds that no listed game folder has any more.
func (c *Cache) Prune(gameDirs []string, dataDir string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	keep := map[string]bool{}
	for _, dir := range gameDirs {
		src, err := open(dir, dataDir)
		if err != nil {
			return
		}
		keep[src.dir] = true
	}
	root := filepath.Join(dataDir, "cache", "stock")
	dirs, _ := os.ReadDir(root)
	for _, d := range dirs {
		if p := filepath.Join(root, d.Name()); d.IsDir() && !keep[p] {
			os.RemoveAll(p)
		}
	}
}

func Count(text []byte) int {
	n := 0
	for line := range bytes.Lines(text) {
		if bytes.IndexByte(line, '=') > 0 {
			n++
		}
	}
	return n
}
