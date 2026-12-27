package editor

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"citizen-blueprint-studio/internal/config"
)

const (
	keepBackups = 6
	backupTime  = "2006-01-02 15-04-05.000"
)

func hash(data []byte) string {
	if data == nil {
		return ""
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// readOptional returns nil when the file does not exist.
func readOptional(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if data == nil {
		data = []byte{}
	}
	return data, err
}

func readJSON(path string, into any) error {
	raw, err := readOptional(path)
	if err != nil || raw == nil {
		return err
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return errors.New(path + " is damaged: " + err.Error())
	}
	return nil
}

func writeJSON(path string, v any) error {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return config.WriteFile(path, raw)
}

type Backup struct {
	Name string    `json:"name"`
	Time time.Time `json:"time"`
	Size int64     `json:"size"`
}

func (t Target) backupDir() string { return filepath.Join(t.dataDir(), "backups", t.Language) }

// Backups lists saved copies, newest first.
func (t Target) Backups() ([]Backup, error) {
	files, err := os.ReadDir(t.backupDir())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	out := []Backup{}
	for _, f := range files {
		when, err := time.ParseInLocation(backupTime, strings.TrimSuffix(f.Name(), ".ini"), time.Local)
		info, infoErr := f.Info()
		if err == nil && infoErr == nil {
			out = append(out, Backup{f.Name(), when, info.Size()})
		}
	}
	slices.SortFunc(out, func(a, b Backup) int { return b.Time.Compare(a.Time) })
	return out, nil
}

// backup saves a copy unless an identical one exists. The oldest copy is never removed,
// because it is the file from before this app was used.
func (t Target) backup(data []byte) error {
	if data == nil {
		return nil
	}
	have, err := t.Backups()
	if err != nil {
		return err
	}
	for _, b := range have {
		if b.Size != int64(len(data)) {
			continue
		}
		if old, err := os.ReadFile(filepath.Join(t.backupDir(), b.Name)); err == nil && bytes.Equal(old, data) {
			return nil
		}
	}
	if err := config.WriteFile(filepath.Join(t.backupDir(), time.Now().Format(backupTime)+".ini"), data); err != nil {
		return err
	}
	if have, err = t.Backups(); err != nil {
		return err
	}
	for i := keepBackups - 1; i < len(have)-1; i++ {
		if err := os.Remove(filepath.Join(t.backupDir(), have[i].Name)); err != nil {
			return err
		}
	}
	return nil
}

var languageLine = regexp.MustCompile(`(?im)^[ \t]*g_language[ \t]*=[ \t]*"?([^";#\r\n]*?)"?[ \t]*(?:[;#][^\r\n]*)?(\r?)$`)

// setGameLanguage makes the game load the edited language file. Every other line is left alone.
func setGameLanguage(gameDir, language string) error {
	path := filepath.Join(gameDir, "user.cfg")
	old, err := readOptional(path)
	if err != nil {
		return err
	}
	line := "g_language = " + language
	var next []byte
	if found := languageLine.FindAllSubmatch(old, -1); len(found) > 0 {
		if strings.EqualFold(string(found[len(found)-1][1]), language) {
			return nil
		}
		next = languageLine.ReplaceAll(old, []byte(strings.ReplaceAll(line, "$", "$$")+"${2}"))
	} else {
		next = slices.Clone(old)
		if len(next) > 0 && next[len(next)-1] != '\n' {
			next = append(next, "\r\n"...)
		}
		next = append(next, line+"\r\n"...)
	}
	return config.WriteFile(path, next)
}
