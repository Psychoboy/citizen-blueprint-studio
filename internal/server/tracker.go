package server

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"

	"citizen-blueprint-studio/internal/config"
	"citizen-blueprint-studio/internal/editor"
	"citizen-blueprint-studio/internal/game"
	"citizen-blueprint-studio/internal/gamelog"
	"citizen-blueprint-studio/internal/ini"
	"citizen-blueprint-studio/internal/owned"
)

const (
	pollEvery  = 5 * time.Second
	retryAfter = time.Minute
	// askAfter gives the user time to choose Apply on the page before a question appears.
	askAfter = 5 * time.Minute
	// startDelay lets the page open first when the app starts.
	startDelay = 30 * time.Second
)

// starters are given to every player without a log entry, by lower case name key.
var starters = map[string]bool{
	"item_namebehr_rifle_ballistic_01":      true,
	"item_namebehr_rifle_ballistic_01_mag":  true,
	"item_namebehr_pistol_ballistic_01":     true,
	"item_namebehr_pistol_ballistic_01_mag": true,
	"item_name_cds_light_armor_01_arms":     true,
	"item_name_cds_light_armor_01_core":     true,
	"item_name_cds_light_helmet_01":         true,
	"item_name_cds_light_armor_01_legs":     true,
}

// tracker follows the game log of every channel.
type tracker struct {
	mu        sync.Mutex
	followers map[string]*follower
	version   int
	asking    bool
	// wake starts the next check early.
	wake chan struct{}
}

type follower struct {
	channel config.Channel
	dataDir string
	state   logState
	reader  *gamelog.Reader
	names   *names
	retry   time.Time
	reread  bool
	reading bool
	done    int
	total   int
	problem string
	checked string
}

// logState is what is kept between starts. Path and Live tell when the logs or the list are others.
type logState struct {
	Path   string       `json:"path"`
	Live   bool         `json:"live"`
	Until  time.Time    `json:"until"`
	Last   string       `json:"last"`
	Review []reviewName `json:"review"`
	// Asked is the situation the user last answered No to.
	Asked string `json:"asked"`
}

type reviewName struct {
	Name string   `json:"name"`
	Tags []string `json:"tags"`
}

// names is what the logs can call each blueprint.
type names struct {
	key      string
	index    owned.Names
	matcher  gamelog.Matcher
	starters []string
	// english has the catalogue name of every blueprint by tag.
	english map[string]string
}

func (f *follower) path() string { return filepath.Join(f.dataDir, "logs", f.channel.ID+".json") }

func (f *follower) save() error {
	raw, err := json.MarshalIndent(f.state, "", "  ")
	if err != nil {
		return err
	}
	return config.WriteFile(f.path(), raw)
}

func (f *follower) restart() {
	since := f.state.Until
	if since.IsZero() {
		since = gamelog.Epoch
	}
	f.reader = gamelog.NewReader(f.channel.Path, since)
}

// Track follows the logs until the app ends.
func (s *Server) Track() {
	s.session.mu.Lock()
	s.session.used = time.Now().Add(startDelay - askAfter)
	s.session.mu.Unlock()
	wake := make(chan struct{}, 1)
	s.tracker.mu.Lock()
	s.tracker.wake = wake
	s.tracker.mu.Unlock()
	for {
		s.track()
		select {
		case <-wake:
		case <-time.After(pollEvery):
		}
	}
}

func (s *Server) track() {
	cur := s.Config.Get()
	for _, f := range s.follow(cur) {
		if time.Now().Before(f.retry) || !f.reader.Pending() {
			continue
		}
		err := s.readLogs(f, cur)
		s.tracker.mu.Lock()
		f.reading, f.problem, f.retry = false, "", time.Time{}
		if err != nil {
			log.Printf("%s: %v. Trying again in a minute", f.channel.Name, err)
			f.problem, f.retry = err.Error(), time.Now().Add(retryAfter)
		}
		s.tracker.mu.Unlock()
	}
	s.bridge.sync(s, cur)
	s.remind(cur)
}

// follow returns a follower for every channel.
func (s *Server) follow(cur config.Settings) []*follower {
	t := &s.tracker
	t.mu.Lock()
	defer t.mu.Unlock()
	next := map[string]*follower{}
	var out []*follower
	for _, c := range cur.Channels {
		f := t.followers[c.ID]
		if f == nil || f.channel != c || f.dataDir != cur.DataDir {
			f = &follower{channel: c, dataDir: cur.DataDir}
			raw, err := os.ReadFile(f.path())
			if err == nil {
				err = json.Unmarshal(raw, &f.state)
			}
			if err != nil || f.state.Path != c.Path || f.state.Live != c.Live {
				f.state = logState{Path: c.Path, Live: c.Live}
			}
			f.restart()
		}
		if f.reread {
			f.reread, f.reading, f.retry, f.state.Until, f.state.Review = false, true, time.Time{}, time.Time{}, nil
			f.restart()
		}
		next[c.ID] = f
		out = append(out, f)
	}
	t.followers = next
	return out
}

func (s *Server) readLogs(f *follower, cur config.Settings) error {
	if err := s.loadNames(f, cur); err != nil {
		return err
	}
	session := f.reader.Session()
	events, err := f.reader.Poll(f.names.matcher, func(done, total int) {
		s.tracker.mu.Lock()
		f.reading, f.done, f.total = true, done, total
		s.tracker.mu.Unlock()
	})
	if err != nil {
		return fmt.Errorf("the game log could not be read: %w", err)
	}
	switch {
	case session == 0:
		log.Printf("%s: caught up with the game logs, now watching Game.log", f.channel.Name)
	case f.reader.Session() != session:
		log.Printf("%s: the game started a new log", f.channel.Name)
	}
	if session > 0 {
		s.bridge.report(f, events, f.reader.Session() != session)
	}
	first := f.state.Until.IsZero()
	if !first && len(events) == 0 {
		return nil
	}
	have, err := s.owned.Get(f.dataDir, f.channel)
	if err != nil {
		f.restart()
		return err
	}
	var found []string
	var review []reviewName
	until, last := f.state.Until, f.state.Last
	if first {
		found, until = slices.Clone(f.names.starters), gamelog.Epoch
	}
	for _, e := range events {
		tags := f.names.index.Lookup(e.Name)
		if !first {
			log.Printf("%s: blueprint received: %s", f.channel.Name, e.Name)
		}
		if len(tags) == 1 {
			found = append(found, tags[0])
		} else if len(tags) == 0 || slices.ContainsFunc(tags, func(t string) bool { return !have[t] }) {
			review = append(review, reviewName{e.Name, tags})
		}
		if e.Time.After(until) {
			until, last = e.Time, e.Name
		}
	}
	found = slices.DeleteFunc(found, func(t string) bool { return have[t] })
	if err := s.addFound(cur, f.channel, found, "the game log"); err != nil {
		f.restart()
		return err
	}
	s.tracker.mu.Lock()
	defer s.tracker.mu.Unlock()
	f.state.Until, f.state.Last = until, last
	for _, r := range review {
		if !slices.ContainsFunc(f.state.Review, func(old reviewName) bool { return old.Name == r.Name }) {
			f.state.Review = append(f.state.Review, r)
		}
	}
	s.tracker.version++
	return f.save()
}

// addFound marks blueprints owned and updates the game text of every channel that shows them. Text
// that was already out of date is left for the user, so nothing they did not apply gets in.
func (s *Server) addFound(cur config.Settings, c config.Channel, tags []string, source string) error {
	if len(tags) == 0 {
		return nil
	}
	ready := map[string]string{}
	if cur.AutoUpdate {
		defer s.releaseIfIdle()()
		for _, other := range cur.Channels {
			if !owned.Shared(c, other) {
				continue
			}
			err := s.use(other.ID, true, func(o *opened) error {
				n, err := o.Pending()
				if err == nil && n == 0 && o.InUse() {
					ready[other.ID] = o.problem
				}
				return err
			})
			if err != nil {
				log.Printf("%s: %v", other.Name, err)
			}
		}
	}
	added, err := s.owned.Set(cur.DataDir, c, true, tags...)
	if err != nil {
		return err
	}
	if added == 0 {
		return nil
	}
	log.Printf("%s: new blueprints from %s: %d", c.Name, source, added)
	for id, problem := range ready {
		err := s.use(id, true, func(o *opened) error {
			if o.problem != problem {
				return errors.New(o.problem)
			}
			if n, err := o.Pending(); err != nil || n == 0 {
				return err
			}
			if err := o.Update(true); err != nil {
				return err
			}
			log.Printf("%s: game text updated by itself", o.channel.Name)
			return nil
		})
		if err != nil {
			log.Printf("%s: the game text was not updated: %v", id, err)
		}
	}
	return nil
}

// releaseIfIdle returns a function that frees the editor again if the page was not using it.
func (s *Server) releaseIfIdle() func() {
	if s.session.idle() == 0 {
		return func() {}
	}
	return s.session.release
}

func (s *Server) loadNames(f *follower, cur config.Settings) error {
	build, err := game.ReadBuild(f.channel.Path)
	if err != nil {
		return err
	}
	installed := editor.Target{GameDir: f.channel.Path, Language: cur.Language}.InstalledPath()
	key := strings.Join([]string{build.ID, cur.Language, stamp(installed)}, "|")
	if f.names != nil && f.names.key == key {
		return nil
	}
	defer debug.FreeOSMemory()
	data, err := s.Stock.Data(f.channel.Path, f.dataDir)
	if err != nil {
		return err
	}
	n := &names{key: key, index: owned.Names{}, english: map[string]string{}}
	wanted := map[string]bool{gamelog.TemplateKey: true}
	for _, bp := range data.Blueprints {
		fold := ini.Fold(bp.NameKey)
		wanted[fold] = true
		if starters[fold] {
			n.starters = append(n.starters, bp.Tag)
		}
	}
	templates := []string{gamelog.EnglishTemplate}
	add := func(text []byte) {
		values := ini.Pick(text, wanted)
		if len(n.english) == 0 {
			for _, bp := range data.Blueprints {
				n.english[bp.Tag] = strings.TrimSpace(strings.ReplaceAll(values[ini.Fold(bp.NameKey)], `\n`, " "))
			}
		}
		templates = append(templates, values[gamelog.TemplateKey])
		for _, bp := range data.Blueprints {
			n.index.Add(bp.Tag, values[ini.Fold(bp.NameKey)])
		}
	}
	for _, language := range slices.Compact([]string{"english", cur.Language}) {
		text, err := s.Stock.Text(f.channel.Path, f.dataDir, language)
		if err != nil {
			return err
		}
		add(text)
	}
	// The log uses the names the game shows, which are the ones in the installed file.
	if text, err := os.ReadFile(installed); err == nil {
		add(text)
	}
	n.matcher = gamelog.NewMatcher(templates...)
	s.tracker.mu.Lock()
	f.names = n
	s.tracker.mu.Unlock()
	log.Printf("%s: %d blueprint names read, build %s", f.channel.Name, len(data.Blueprints), build.ID)
	return nil
}

func stamp(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return "none"
	}
	return fmt.Sprintf("%x-%x", info.Size(), info.ModTime().UnixNano())
}

func (t *tracker) isAsking() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.asking
}

// remind asks to update game text that is out of date, once for each situation.
func (s *Server) remind(cur config.Settings) {
	t := &s.tracker
	if s.Ask == nil || !cur.AskUpdate || t.isAsking() || s.session.idle() < askAfter {
		return
	}
	for _, c := range cur.Channels {
		t.mu.Lock()
		f := t.followers[c.ID]
		asked := f.state.Asked
		t.mu.Unlock()
		now, err := s.situation(cur, c)
		if err != nil || f.checked == now || asked == now || game.Running() {
			continue
		}
		f.checked = now
		pending, problem := 0, ""
		err = s.use(c.ID, true, func(o *opened) (err error) {
			if o.InUse() && len(o.blueprints) > 0 {
				pending, err = o.Pending()
				problem = o.problem
			}
			return err
		})
		s.session.release()
		if err != nil {
			log.Printf("%s: %v", c.Name, err)
		}
		if pending == 0 {
			continue
		}
		t.mu.Lock()
		t.asking = true
		t.mu.Unlock()
		go s.askUpdate(f, now, pending, problem)
		return
	}
}

func (s *Server) askUpdate(f *follower, now string, pending int, problem string) {
	text := fmt.Sprintf("The game text of %s is out of date, because the game was updated or you have changes that are not applied yet. %d texts would change.", f.channel.Name, pending)
	if problem != "" {
		text += "\n\n" + problem
	}
	log.Printf("%s: %d texts are out of date, asking to update", f.channel.Name, pending)
	yes := s.Ask(text + "\n\nUpdate it now? The current file is backed up first.")
	log.Printf("%s: update now? %v", f.channel.Name, map[bool]string{true: "Yes", false: "No"}[yes])
	if yes {
		done := s.releaseIfIdle()
		err := s.use(f.channel.ID, true, func(o *opened) error { return o.Update(false) })
		done()
		if err == nil {
			log.Printf("%s: game text updated", f.channel.Name)
		} else {
			log.Printf("%s: %v", f.channel.Name, err)
			s.Tell("The game text was not updated: " + err.Error())
		}
	}
	t := &s.tracker
	t.mu.Lock()
	defer t.mu.Unlock()
	t.asking = false
	t.version++
	if !yes {
		f.state.Asked = now
		if err := f.save(); err != nil {
			log.Print(err)
		}
	}
}

// situation changes whenever the game text may have become out of date.
func (s *Server) situation(cur config.Settings, c config.Channel) (string, error) {
	build, err := game.ReadBuild(c.Path)
	if err != nil {
		return "", err
	}
	have, err := s.owned.Get(cur.DataDir, c)
	if err != nil {
		return "", err
	}
	target := editor.Target{Channel: c.ID, GameDir: c.Path, DataDir: cur.DataDir, Language: cur.Language}
	raw, err := json.Marshal([]any{build.ID, cur.Language, cur.Tags, cur.Missions, have, stamp(target.EditsPath()), stamp(target.InstalledPath())})
	return fmt.Sprintf("%x", sha256.Sum256(raw)), err
}

type reviewRow struct {
	Name    string         `json:"name"`
	Choices []blueprintRow `json:"choices"`
}

type logStatus struct {
	Reading bool        `json:"reading"`
	Done    int         `json:"done"`
	Total   int         `json:"total"`
	Problem string      `json:"problem"`
	Last    string      `json:"last"`
	Until   time.Time   `json:"until"`
	Review  []reviewRow `json:"review"`
	// Version changes when the owned list or the game text may have changed.
	Version int `json:"version"`
}

func (s *Server) logRoutes(mux *http.ServeMux) {
	t := &s.tracker
	handle := func(pattern string, fn func(f *follower, r *http.Request) error) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			t.mu.Lock()
			defer t.mu.Unlock()
			f := t.followers[r.PathValue("id")]
			if f == nil {
				reply(w, logStatus{Reading: true, Review: []reviewRow{}}, nil)
				return
			}
			if err := fn(f, r); err != nil {
				reply(w, nil, err)
				return
			}
			have, err := s.owned.Get(f.dataDir, f.channel)
			out := logStatus{f.reading || f.reread, f.done, f.total, f.problem, f.state.Last, f.state.Until, []reviewRow{}, t.version}
			for _, r := range f.state.Review {
				row := reviewRow{r.Name, []blueprintRow{}}
				for _, tag := range r.Tags {
					row.Choices = append(row.Choices, blueprintRow{Tag: tag, Name: r.Name, Owned: have[tag]})
				}
				out.Review = append(out.Review, row)
			}
			reply(w, out, err)
		})
	}
	const base = "/api/channels/{id}/logs"
	handle("GET "+base, func(*follower, *http.Request) error { return nil })
	handle("POST "+base+"/reread", func(f *follower, _ *http.Request) error {
		f.reread, f.done, f.total = true, 0, 0
		select {
		case t.wake <- struct{}{}:
		default:
		}
		return nil
	})
	handle("PUT "+base+"/reviewed", func(f *follower, r *http.Request) error {
		var in struct {
			Name string `json:"name"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&in); err != nil {
			return errors.New("the request could not be read")
		}
		f.state.Review = slices.DeleteFunc(slices.Clone(f.state.Review), func(r reviewName) bool { return r.Name == in.Name })
		return f.save()
	})
}
