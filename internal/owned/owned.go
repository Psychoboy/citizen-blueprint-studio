// Package owned keeps the list of blueprints the user has.
package owned

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"citizen-blueprint-studio/internal/config"
)

// Lists reads and writes the owned lists. Channels of the live type share one, others have their own.
type Lists struct {
	mu sync.Mutex
}

type file struct {
	Blueprints []string `json:"blueprints"`
}

// Shared reports whether two channels use the same list.
func Shared(a, b config.Channel) bool { return a.ID == b.ID || a.Live && b.Live }

func path(dataDir string, c config.Channel) string {
	name := "live.json"
	if !c.Live {
		name = "test-" + c.ID + ".json"
	}
	return filepath.Join(dataDir, "owned", name)
}

func read(path string) (map[string]bool, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]bool{}, nil
	}
	if err != nil {
		return nil, err
	}
	var f file
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("%s is damaged: %w", path, err)
	}
	out := make(map[string]bool, len(f.Blueprints))
	for _, tag := range f.Blueprints {
		out[tag] = true
	}
	return out, nil
}

// Get returns the owned blueprint tags.
func (l *Lists) Get(dataDir string, c config.Channel) (map[string]bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return read(path(dataDir, c))
}

// Set adds or removes blueprints and reports how many changed.
func (l *Lists) Set(dataDir string, c config.Channel, have bool, tags ...string) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	list, err := read(path(dataDir, c))
	if err != nil {
		return 0, err
	}
	changed := 0
	for _, tag := range tags {
		if list[tag] == have {
			continue
		}
		changed++
		if list[tag] = have; !have {
			delete(list, tag)
		}
	}
	if changed == 0 {
		return 0, nil
	}
	f := file{Blueprints: []string{}}
	for tag := range list {
		f.Blueprints = append(f.Blueprints, tag)
	}
	slices.Sort(f.Blueprints)
	raw, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return 0, err
	}
	return changed, config.WriteFile(path(dataDir, c), raw)
}
