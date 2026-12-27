// Package editor merges the user's text edits with the game's text and installs the result.
package editor

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"citizen-blueprint-studio/internal/config"
	"citizen-blueprint-studio/internal/ini"
)

const maxValue = 64 << 10

var (
	ErrChanged = errors.New("the language file changed since the preview. Review the changes again")
	tokens     = regexp.MustCompile(`~\w+\([^)]*\)`)
	tags       = regexp.MustCompile(`</?\w+>`)
)

// Target is one language of one channel.
type Target struct {
	Channel  string
	GameDir  string
	DataDir  string
	Language string
}

func (t Target) dataDir() string   { return filepath.Join(t.DataDir, "channels", t.Channel) }
func (t Target) EditsPath() string { return filepath.Join(t.dataDir(), "edits-"+t.Language+".json") }
func (t Target) statePath() string { return filepath.Join(t.dataDir(), "state-"+t.Language+".json") }
func (t Target) InstalledPath() string {
	return filepath.Join(t.GameDir, "data", "Localization", t.Language, "global.ini")
}

// applied records a file this app wrote. Kept lists the strings in it that came from another
// program, and Replaced holds text from another program that this app wrote over, so that it
// can come back when an edit is undone. Every other difference from stock is this app's own.
type applied struct {
	Hash     string            `json:"hash"`
	Kept     []string          `json:"kept"`
	Replaced map[string]string `json:"replaced"`
	// Auto files have no backup, so their record goes when the next one is written.
	Auto bool `json:"auto,omitempty"`
}

type state struct {
	Applied []applied `json:"applied"`
	// Off means the user went back to an older file or the original text.
	Off bool `json:"off,omitempty"`
}

type item struct {
	key   string
	stock string
	// base is the text without the user's edit: stock, another program's or generated.
	base string
	// fold and lower are the key and stock text in lower case, for lookups and search.
	fold  string
	lower string
}

// installed describes the game's current language file by how it differs from stock.
type installed struct {
	exists  bool
	hash    string
	size    int64
	time    time.Time
	differs map[int]string
	missing int
}

// Editor holds one target in memory while the user works on it. It is not safe for concurrent use.
type Editor struct {
	Target
	items []item
	index map[string]int
	edits map[string]ini.Entry
	state state
	now   installed
	// other is text from another program, by item, and generated is this app's tags and mission info.
	other     map[int]string
	generated map[int]string
	drop      bool
}

type Info struct {
	Strings int    `json:"strings"`
	Edits   int    `json:"edits"`
	Unknown int    `json:"unknown"`
	File    string `json:"file"`
	Differs int    `json:"differs"`
	Missing int    `json:"missing"`
	Other   bool   `json:"other"`
}

func Open(t Target, stock []byte) (*Editor, error) {
	text := string(stock)
	entries, lower := ini.Parse(text), ini.Parse(strings.ToLower(text))
	if len(entries) == 0 || len(lower) != len(entries) {
		return nil, errors.New("the game text could not be read")
	}
	e := &Editor{Target: t, index: make(map[string]int, len(entries)), edits: map[string]ini.Entry{}, items: make([]item, 0, len(entries))}
	for i, s := range entries {
		fold := lower[i].Key
		if _, dup := e.index[fold]; dup {
			continue
		}
		e.index[fold] = len(e.items)
		e.items = append(e.items, item{key: s.Key, stock: s.Value, base: s.Value, fold: fold, lower: lower[i].Value})
	}
	var saved map[string]string
	if err := readJSON(t.EditsPath(), &saved); err != nil {
		return nil, err
	}
	for k, v := range saved {
		e.edits[ini.Fold(k)] = ini.Entry{Key: k, Value: v}
	}
	if err := readJSON(t.statePath(), &e.state); err != nil {
		return nil, err
	}
	if err := e.read(); err != nil {
		return nil, err
	}
	return e, nil
}

// Refresh reads the installed file again if it changed.
func (e *Editor) Refresh() error {
	info, err := os.Stat(e.InstalledPath())
	if errors.Is(err, os.ErrNotExist) && !e.now.exists || err == nil && e.now.exists && info.Size() == e.now.size && info.ModTime().Equal(e.now.time) {
		return nil
	}
	return e.read()
}

func (e *Editor) read() error {
	next := installed{differs: map[int]string{}}
	info, err := os.Stat(e.InstalledPath())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err == nil {
		data, err := os.ReadFile(e.InstalledPath())
		if err != nil {
			return err
		}
		next.exists, next.hash, next.size, next.time = true, hash(data), info.Size(), info.ModTime()
		seen := 0
		for _, x := range ini.Parse(string(data)) {
			if i, ok := e.index[ini.Fold(x.Key)]; ok {
				seen++
				if x.Value != e.items[i].stock {
					next.differs[i] = strings.Clone(x.Value)
				}
			}
		}
		next.missing = len(e.items) - seen
	}
	e.now, e.drop = next, false
	e.findOther()
	e.rebase()
	return nil
}

// Generate sets the tags and mission info, by lower case key. They replace other programs' text.
func (e *Editor) Generate(text map[string]string) {
	e.generated = make(map[int]string, len(text))
	for k, v := range text {
		if i, ok := e.index[k]; ok {
			e.generated[i] = v
		}
	}
	e.rebase()
}

// Stock looks up the game's own text by lower case key.
func (e *Editor) Stock(fold string) (string, bool) {
	i, ok := e.index[fold]
	if !ok {
		return "", false
	}
	return e.items[i].stock, true
}

// Keys visits every string's lower case key.
func (e *Editor) Keys(yield func(string) bool) {
	for i := range e.items {
		if !yield(e.items[i].fold) {
			return
		}
	}
}

func (e *Editor) findOther() {
	e.other = map[int]string{}
	at := slices.IndexFunc(e.state.Applied, func(a applied) bool { return e.now.exists && a.Hash == e.now.hash })
	if at < 0 {
		maps.Copy(e.other, e.now.differs)
		return
	}
	ours := e.state.Applied[at]
	if ours.Kept == nil {
		maps.Copy(e.other, e.now.differs)
	}
	for _, k := range ours.Kept {
		if i, ok := e.index[k]; ok {
			if v, ok := e.now.differs[i]; ok {
				e.other[i] = v
			}
		}
	}
	for k, v := range ours.Replaced {
		if i, ok := e.index[k]; ok {
			delete(e.other, i)
			if v != e.items[i].stock {
				e.other[i] = v
			}
		}
	}
}

// rebase works out the text each string has without the user's edit.
func (e *Editor) rebase() {
	for i := range e.items {
		it := &e.items[i]
		it.base = it.stock
		if v, ok := e.other[i]; ok && !e.drop {
			it.base = v
		}
		if v, ok := e.generated[i]; ok {
			it.base = v
		}
	}
}

func (it *item) matches(words []string, edits map[string]ini.Entry) bool {
	extra, ready := "", false
	for _, w := range words {
		if strings.Contains(it.fold, w) || strings.Contains(it.lower, w) {
			continue
		}
		if !ready {
			ready = true
			if it.base != it.stock {
				extra = strings.ToLower(it.base)
			}
			if ed, ok := edits[it.fold]; ok {
				extra += "\n" + strings.ToLower(ed.Value)
			}
		}
		if !strings.Contains(extra, w) {
			return false
		}
	}
	return true
}

func (e *Editor) Info() Info {
	in := Info{Strings: len(e.items), File: "none", Other: len(e.other) > 0}
	for k := range e.edits {
		if _, ok := e.index[k]; ok {
			in.Edits++
		} else {
			in.Unknown++
		}
	}
	if e.now.exists {
		in.File, in.Differs, in.Missing = "other", len(e.now.differs), e.now.missing
		if e.isOurs() {
			in.File = "ours"
		}
	}
	return in
}

type Row struct {
	Key    string  `json:"key"`
	Stock  string  `json:"stock"`
	Base   string  `json:"base"`
	Edit   *string `json:"edit"`
	Exists bool    `json:"exists"`
}

type Page struct {
	Total int   `json:"total"`
	Rows  []Row `json:"rows"`
}

func (e *Editor) row(it *item) Row {
	r := Row{Key: it.key, Stock: it.stock, Base: it.base, Exists: true}
	if ed, ok := e.edits[it.fold]; ok {
		r.Edit = &ed.Value
	}
	return r
}

// Search finds strings that contain every word of query, with text that starts with it first.
// filter is "", "edited" or "changed".
func (e *Editor) Search(query, filter string, offset, limit int) Page {
	query = strings.ToLower(strings.TrimSpace(query))
	words := strings.Fields(query)
	var first, rest []int
	for i := range e.items {
		it := &e.items[i]
		_, edited := e.edits[it.fold]
		if filter == "edited" && !edited || filter == "changed" && !edited && it.base == it.stock || !it.matches(words, e.edits) {
			continue
		}
		if query != "" && (strings.HasPrefix(it.lower, query) || strings.HasPrefix(it.fold, query)) {
			first = append(first, i)
		} else {
			rest = append(rest, i)
		}
	}
	found := append(first, rest...)
	p := Page{Total: len(found), Rows: []Row{}}
	for _, i := range found[min(offset, len(found)):min(offset+limit, len(found))] {
		p.Rows = append(p.Rows, e.row(&e.items[i]))
	}
	if filter != "edited" {
		return p
	}
	for _, k := range slices.Sorted(maps.Keys(e.edits)) {
		ed := e.edits[k]
		gone := item{fold: k, lower: strings.ToLower(ed.Value)}
		if _, ok := e.index[k]; ok || !gone.matches(words, nil) {
			continue
		}
		if p.Total >= offset && len(p.Rows) < limit {
			p.Rows = append(p.Rows, Row{Key: ed.Key, Edit: &ed.Value})
		}
		p.Total++
	}
	return p
}

// Set saves an edit. A nil value, or the text the string already has, removes it.
func (e *Editor) Set(key string, value *string) (Row, []string, error) {
	fold := ini.Fold(key)
	i, known := e.index[fold]
	if !known {
		if _, ok := e.edits[fold]; !ok || value != nil {
			return Row{}, nil, fmt.Errorf("%s is not in this version of the game", key)
		}
	}
	var warnings []string
	next := maps.Clone(e.edits)
	if value == nil || known && *value == e.items[i].base {
		delete(next, fold)
	} else {
		if strings.ContainsAny(*value, "\r\n\x00") || !utf8.ValidString(*value) {
			return Row{}, nil, errors.New("the text contains characters the game file cannot hold")
		}
		if len(*value) > maxValue {
			return Row{}, nil, errors.New("the text is too long")
		}
		warnings = check(e.items[i].stock, *value)
		next[fold] = ini.Entry{Key: e.items[i].key, Value: *value}
	}
	saved := make(map[string]string, len(next))
	for _, ed := range next {
		saved[ed.Key] = ed.Value
	}
	if err := writeJSON(e.EditsPath(), saved); err != nil {
		return Row{}, nil, err
	}
	e.edits = next
	if !known {
		return Row{Key: key}, nil, nil
	}
	return e.row(&e.items[i]), warnings, nil
}

func check(stock, value string) []string {
	var out []string
	for _, tok := range tokens.FindAllString(stock, -1) {
		if !strings.Contains(value, tok) {
			out = append(out, "The original has "+tok+", which the game fills in. Your text leaves it out.")
		}
	}
	open := map[string]int{}
	for _, tag := range tags.FindAllString(value, -1) {
		if name, closing := strings.CutPrefix(tag, "</"); closing {
			open["<"+name]--
		} else {
			open[tag]++
		}
	}
	for _, tag := range slices.Sorted(maps.Keys(open)) {
		if open[tag] != 0 {
			out = append(out, tag+" is opened and closed a different number of times.")
		}
	}
	return slices.Compact(out)
}

// SetDrop chooses whether the next Apply removes text another program put in the installed file.
// It is never saved, so other text is only removed when the user asks for it that time.
func (e *Editor) SetDrop(drop bool) {
	if e.drop != drop {
		e.drop = drop
		e.rebase()
	}
}

type Change struct {
	Key  string `json:"key"`
	From string `json:"from"`
	To   string `json:"to"`
}

type Preview struct {
	Token string `json:"token"`
	Total int    `json:"total"`
	// Removed counts strings that lose text another program added.
	Removed int      `json:"removed"`
	Rows    []Change `json:"rows"`
}

// result is every string as Apply would write it.
func (e *Editor) result(yield func(ini.Entry) bool) {
	for i := range e.items {
		if !yield(ini.Entry{Key: e.items[i].key, Value: e.final(i)}) {
			return
		}
	}
}

func (e *Editor) final(i int) string {
	if ed, ok := e.edits[e.items[i].fold]; ok {
		return ed.Value
	}
	return e.items[i].base
}

func (e *Editor) token() string {
	h := sha256.New()
	w := bufio.NewWriter(h)
	ini.Write(w, e.result)
	w.Flush()
	return e.now.hash + hex.EncodeToString(h.Sum(nil))
}

func (e *Editor) changes(yield func(Change) bool) {
	for i := range e.items {
		from, ok := e.now.differs[i]
		if !ok {
			from = e.items[i].stock
		}
		if to := e.final(i); from != to && !yield(Change{e.items[i].key, from, to}) {
			return
		}
	}
}

// Pending counts the strings Apply would change in the game.
func (e *Editor) Pending() (int, error) {
	if err := e.Refresh(); err != nil {
		return 0, err
	}
	n := 0
	for range e.changes {
		n++
	}
	return n, nil
}

// Preview compares what Apply would write with what the game shows now.
func (e *Editor) Preview(limit int) (Preview, error) {
	if err := e.Refresh(); err != nil {
		return Preview{}, err
	}
	p := Preview{Token: e.token(), Rows: []Change{}}
	for c := range e.changes {
		if p.Total++; len(p.Rows) < limit {
			p.Rows = append(p.Rows, c)
		}
	}
	for i := range e.other {
		_, edited := e.edits[e.items[i].fold]
		_, generated := e.generated[i]
		if e.drop && !edited && !generated {
			p.Removed++
		}
	}
	return p, nil
}

// backupCurrent saves the installed file and makes sure it is the one the editor knows.
func (e *Editor) backupCurrent() error {
	data, err := readOptional(e.InstalledPath())
	if err != nil {
		return err
	}
	if (data != nil) != e.now.exists || hash(data) != e.now.hash {
		return ErrChanged
	}
	if err := e.backup(data); err != nil {
		return fmt.Errorf("nothing was changed, because the backup failed: %w", err)
	}
	return nil
}

// Apply installs exactly what the preview with this token showed.
func (e *Editor) Apply(token string) error {
	drop := e.drop
	if err := e.read(); err != nil {
		return err
	}
	e.SetDrop(drop)
	if token != e.token() {
		return ErrChanged
	}
	return e.write(false)
}

// Update installs the current text without a preview, and keeps other programs' text.
// Automatic updates leave out the backup of a file this app made itself.
func (e *Editor) Update(auto bool) error {
	if err := e.read(); err != nil {
		return err
	}
	return e.write(auto)
}

// InUse reports whether the user wants this app's text in the game.
func (e *Editor) InUse() bool { return len(e.state.Applied) > 0 && !e.state.Off }

func (e *Editor) isOurs() bool {
	return e.now.exists && slices.ContainsFunc(e.state.Applied, func(a applied) bool { return a.Hash == e.now.hash })
}

func (e *Editor) write(auto bool) error {
	if !auto || !e.isOurs() {
		if err := e.backupCurrent(); err != nil {
			return err
		}
	}
	var buf bytes.Buffer
	buf.Grow(int(e.now.size) + 1<<20)
	ini.Write(&buf, e.result)
	out := buf.Bytes()
	h := hash(out)
	record := applied{Hash: h, Kept: []string{}, Replaced: map[string]string{}, Auto: auto}
	for i, v := range e.other {
		if _, ok := e.generated[i]; ok {
			continue
		}
		if fold := e.items[i].fold; e.final(i) == v {
			record.Kept = append(record.Kept, fold)
		} else if !e.drop {
			record.Replaced[fold] = v
		}
	}
	slices.Sort(record.Kept)
	next := state{Applied: []applied{record}}
	for _, a := range e.state.Applied {
		current := a.Hash == e.now.hash
		if a.Hash == h || a.Auto && !current {
			continue
		}
		a.Auto = a.Auto && auto
		next.Applied = append(next.Applied, a)
	}
	next.Applied = next.Applied[:min(len(next.Applied), keepBackups+3)]
	if err := e.saveState(next); err != nil {
		return err
	}
	if err := setGameLanguage(e.GameDir, e.Language); err != nil {
		return fmt.Errorf("user.cfg could not be updated: %w", err)
	}
	return e.install(out)
}

func (e *Editor) saveState(next state) error {
	if err := writeJSON(e.statePath(), next); err != nil {
		return err
	}
	e.state = next
	return nil
}

func (e *Editor) turnOff() error { return e.saveState(state{Applied: e.state.Applied, Off: true}) }

func (e *Editor) install(data []byte) error {
	if err := config.WriteFile(e.InstalledPath(), data); err != nil {
		return fmt.Errorf("the language file could not be written: %w", err)
	}
	if err := e.read(); err != nil {
		return err
	}
	if e.now.hash != hash(data) {
		return errors.New("the language file does not match what was written. Another program may have changed it")
	}
	return nil
}

func (e *Editor) Restore(name string) error {
	have, err := e.Backups()
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(have, func(b Backup) bool { return b.Name == name }) {
		return errors.New("that backup no longer exists")
	}
	data, err := os.ReadFile(filepath.Join(e.backupDir(), name))
	if err != nil {
		return err
	}
	if err := e.read(); err != nil {
		return err
	}
	if err := e.backupCurrent(); err != nil {
		return err
	}
	if err := e.turnOff(); err != nil {
		return err
	}
	return e.install(data)
}

// Uninstall removes the language file, so the game goes back to its built-in text. Edits are kept.
func (e *Editor) Uninstall() error {
	if err := e.Refresh(); err != nil || !e.now.exists {
		return err
	}
	if err := e.backupCurrent(); err != nil {
		return err
	}
	if err := e.turnOff(); err != nil {
		return err
	}
	if err := os.Remove(e.InstalledPath()); err != nil {
		return err
	}
	return e.Refresh()
}
