// Package gamelog finds received blueprints in the game's logs.
package gamelog

import (
	"bufio"
	"bytes"
	"cmp"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
)

const (
	// TemplateKey is the game text shown, and logged, when a blueprint is received.
	TemplateKey     = "crafting_hud_notification_received_blueprint"
	EnglishTemplate = "Received Blueprint: %s"

	bufferSize = 256 << 10
	headSize   = 128
)

// Epoch is when the game got blueprints. Older logs cannot hold any.
var Epoch = time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)

type Event struct {
	Time time.Time
	Name string
	// Old events come from a session that has ended.
	Old bool
}

type template struct{ before, after string }

// Matcher recognizes the notification in each language it was made for.
type Matcher []template

// NewMatcher skips templates that would match any notification.
func NewMatcher(texts ...string) Matcher {
	var m Matcher
	for _, text := range texts {
		before, after, ok := strings.Cut(strings.TrimSpace(text), "%s")
		t := template{before, after}
		if ok && strings.ContainsFunc(before+after, unicode.IsLetter) && !strings.Contains(after, "%s") && !slices.Contains(m, t) {
			m = append(m, t)
		}
	}
	// The longest goes first, so extra words are not read as part of the name.
	slices.SortStableFunc(m, func(a, b template) int {
		return cmp.Compare(len(b.before)+len(b.after), len(a.before)+len(a.after))
	})
	return m
}

var mark = []byte(`<SHUDEvent_OnNotification> Added notification "`)

func (m Matcher) parse(line []byte) (Event, bool) {
	start, rest, ok := bytes.Cut(line, mark)
	if !ok {
		return Event{}, false
	}
	raw, _, ok := bytes.Cut(rest, []byte(`: " [`))
	stamp, _, timed := bytes.Cut(bytes.TrimPrefix(start, []byte("<")), []byte(">"))
	when, err := time.Parse(time.RFC3339, string(stamp))
	if !ok || !timed || err != nil {
		return Event{}, false
	}
	text := strings.TrimSpace(strings.ToValidUTF8(string(raw), "?"))
	for _, t := range m {
		if len(text) > len(t.before)+len(t.after) && strings.HasPrefix(text, t.before) && strings.HasSuffix(text, t.after) {
			if name := strings.TrimSpace(text[len(t.before) : len(text)-len(t.after)]); name != "" {
				return Event{Time: when, Name: name}, true
			}
		}
	}
	return Event{}, false
}

// Reader reads every log in a game folder once, then only what is added to Game.log.
type Reader struct {
	dir     string
	since   time.Time
	started bool
	session int
	offset  int64
	// head is the start of Game.log. It holds the time the log was made, so it tells logs apart.
	head []byte
}

// NewReader skips events up to since.
func NewReader(dir string, since time.Time) *Reader { return &Reader{dir: dir, since: since} }

func (r *Reader) live() string { return filepath.Join(r.dir, "Game.log") }

// Pending reports whether there is something new to read, without opening a file.
func (r *Reader) Pending() bool {
	if !r.started {
		return true
	}
	info, err := os.Stat(r.live())
	return err == nil && info.Size() != r.offset
}

// Session goes up each time a new Game.log is found. It is 0 before the first read.
func (r *Reader) Session() int { return r.session }

// Current returns every event in Game.log, which holds only the latest game session.
func Current(dir string, m Matcher) ([]Event, error) {
	f, err := open(filepath.Join(dir, "Game.log"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	events, _, err := scan(f, m)
	return events, err
}

// Poll returns the new events. The game moves Game.log to logbackups when it starts, so a new
// Game.log means the backups are checked too. That way the end of the last session is not lost.
func (r *Reader) Poll(m Matcher, progress func(done, total int)) ([]Event, error) {
	f, err := open(r.live())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	var head []byte
	if err == nil {
		defer f.Close()
		info, err := f.Stat()
		if err != nil {
			return nil, err
		}
		head = make([]byte, headSize)
		n, err := f.ReadAt(head, 0)
		if err != nil && err != io.EOF {
			return nil, err
		}
		head = head[:n]
		if info.Size() < r.offset || !bytes.HasPrefix(head, r.head) {
			r.started = false
		}
	} else {
		f = nil
	}

	var events []Event
	if !r.started {
		r.offset = 0
		files := backups(r.dir, r.since)
		for i, path := range files {
			progress(i, len(files))
			old, err := open(path)
			if err != nil {
				continue
			}
			found, _, _ := scan(old, m)
			old.Close()
			for i := range found {
				found[i].Old = true
			}
			events = append(events, found...)
		}
	}
	offset := r.offset
	if f != nil {
		if _, err := f.Seek(r.offset, io.SeekStart); err != nil {
			return nil, err
		}
		found, n, err := scan(f, m)
		if err != nil {
			return nil, err
		}
		events, offset = append(events, found...), offset+n
	}
	if !r.started {
		events = slices.DeleteFunc(events, func(e Event) bool { return !e.Time.After(r.since) })
	}
	if !r.started {
		r.session++
	}
	r.started, r.offset, r.head = true, offset, head
	for _, e := range events {
		if e.Time.After(r.since) {
			r.since = e.Time
		}
	}
	return events, nil
}

func backups(dir string, since time.Time) []string {
	dir = filepath.Join(dir, "logbackups")
	entries, _ := os.ReadDir(dir)
	var out []string
	for _, e := range entries {
		if !strings.EqualFold(filepath.Ext(e.Name()), ".log") {
			continue
		}
		if info, err := e.Info(); err == nil && info.Mode().IsRegular() && info.ModTime().After(since) {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	return out
}

// scan also reports how many bytes were finished lines. The game may still be writing the last one.
func scan(f io.Reader, m Matcher) ([]Event, int64, error) {
	var events []Event
	var done int64
	r := bufio.NewReaderSize(f, bufferSize)
	for {
		line, err := r.ReadSlice('\n')
		if e, ok := m.parse(line); ok {
			events = append(events, e)
		}
		if err == io.EOF {
			return events, done, nil
		}
		if err != nil && err != bufio.ErrBufferFull {
			return events, done, err
		}
		done += int64(len(line))
	}
}
