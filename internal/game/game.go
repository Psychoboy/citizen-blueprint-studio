// Package game finds Star Citizen installs and reads their build.
package game

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

type Install struct {
	Name string
	Path string
}

type Build struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	Branch  string `json:"branch"`
}

var ErrNoBuild = errors.New("build_manifest.id is missing or unreadable")

func ArchivePath(dir string) string { return filepath.Join(dir, "Data.p4k") }

// IsLiveName is the default type for a channel; the user can change it.
func IsLiveName(name string) bool {
	return strings.EqualFold(name, "LIVE") || strings.EqualFold(name, "HOTFIX")
}

func ReadBuild(dir string) (Build, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "build_manifest.id"))
	if err != nil {
		return Build{}, ErrNoBuild
	}
	var m struct {
		Data struct{ Branch, RequestedP4ChangeNum, Version string }
	}
	if json.Unmarshal(raw, &m) != nil || !isNumber(m.Data.RequestedP4ChangeNum) {
		return Build{}, ErrNoBuild
	}
	return Build{ID: m.Data.RequestedP4ChangeNum, Version: m.Data.Version, Branch: m.Data.Branch}, nil
}

func isNumber(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}

// Detect looks in the usual install locations and in the folders the user added.
func Detect(extra []string) []Install {
	all := roots()
	for _, dir := range extra {
		// The user may pick the game folder itself or any level the launcher creates above it.
		all = append(all, dir, filepath.Join(dir, "StarCitizen"), filepath.Join(dir, "Roberts Space Industries", "StarCitizen"))
		if in, ok := install(dir); ok {
			all = append(all, filepath.Dir(in.Path))
		}
	}
	return scan(all)
}

func install(dir string) (Install, bool) {
	if _, err := os.Stat(ArchivePath(dir)); err != nil {
		return Install{}, false
	}
	if _, err := ReadBuild(dir); err != nil {
		return Install{}, false
	}
	return Install{Name: filepath.Base(dir), Path: filepath.Clean(dir)}, true
}

func scan(roots []string) []Install {
	var found []Install
	for _, root := range roots {
		dirs, _ := os.ReadDir(root)
		for _, d := range dirs {
			in, ok := install(filepath.Join(root, d.Name()))
			if ok && !slices.Contains(found, in) {
				found = append(found, in)
			}
		}
	}
	return found
}

func roots() []string {
	const game = "Roberts Space Industries/StarCitizen"
	var bases []string
	if runtime.GOOS == "windows" {
		for d := 'C'; d <= 'Z'; d++ {
			drive := string(d) + `:\`
			if _, err := os.Stat(drive); err != nil {
				continue
			}
			for _, sub := range []string{"", "Program Files", "Program Files (x86)", "Games"} {
				bases = append(bases, filepath.Join(drive, sub))
			}
		}
	} else if home, err := os.UserHomeDir(); err == nil {
		for _, prefix := range []string{"Games/star-citizen", ".wine"} {
			bases = append(bases, filepath.Join(home, prefix, "drive_c/Program Files"))
		}
	}
	var out []string
	for _, b := range bases {
		if p := filepath.Join(b, filepath.FromSlash(game)); !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}
