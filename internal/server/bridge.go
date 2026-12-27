package server

import (
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"citizen-blueprint-studio/internal/config"
	"citizen-blueprint-studio/internal/gamelog"
)

const (
	heartbeat   = 15 * time.Second
	replayLimit = 500
)

// bridge is the local server SCMDB's page reads new blueprints from. It only runs when switched on.
type bridge struct {
	mu      sync.Mutex
	server  *http.Server
	port    int
	pages   map[chan bridgeEvent]bool
	blocked string
	retry   time.Time
}

type bridgeEvent struct {
	Type    string  `json:"type"`
	Channel string  `json:"channel"`
	Replay  bool    `json:"replay,omitempty"`
	Name    string  `json:"productName,omitempty"`
	TS      float64 `json:"ts,omitempty"`
	// Active is always empty, because this app does not follow missions.
	Active *[]struct{} `json:"active,omitempty"`
}

// logChannel is the game channel by SCMDB's rules, which go by the install folder.
func logChannel(c config.Channel) string {
	if name := strings.ToUpper(filepath.Base(c.Path)); c.Live && (name == "LIVE" || name == "HOTFIX") {
		return name
	}
	return "UNKNOWN"
}

// sync starts or stops the server to match the settings.
func (b *bridge) sync(s *Server, cur config.Settings) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.server != nil && (!cur.Scmdb.Watcher || b.port != cur.Scmdb.WatcherPort) {
		b.server.Close()
		b.server = nil
		log.Print("SCMDB watcher stopped")
	}
	if !cur.Scmdb.Watcher {
		b.blocked, b.retry = "", time.Time{}
	}
	if !cur.Scmdb.Watcher || b.server != nil || time.Now().Before(b.retry) {
		return
	}
	port := cur.Scmdb.WatcherPort
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		b.blocked = fmt.Sprintf("Port %d is in use, probably by another log watcher. Close it, and this app takes over within a minute.", port)
		if b.retry.IsZero() {
			log.Printf("SCMDB watcher: %s", b.blocked)
		}
		b.retry = time.Now().Add(retryAfter)
		return
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ping", s.ping)
	mux.HandleFunc("GET /events", s.events)
	srv := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fromScmdb(w, r, port) {
			mux.ServeHTTP(w, r)
		}
	})}
	b.server, b.port, b.blocked, b.retry, b.pages = srv, port, "", time.Time{}, map[chan bridgeEvent]bool{}
	go srv.Serve(ln)
	log.Printf("SCMDB watcher at port %d", port)
}

func (b *bridge) status() (pages int, blocked string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.server == nil {
		return 0, b.blocked
	}
	return len(b.pages), b.blocked
}

func (b *bridge) join() chan bridgeEvent {
	b.mu.Lock()
	defer b.mu.Unlock()
	page := make(chan bridgeEvent, 256)
	b.pages[page] = true
	return page
}

func (b *bridge) leave(page chan bridgeEvent) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.pages[page] {
		delete(b.pages, page)
		close(page)
	}
}

// send never waits. A page that does not keep up is dropped, and catches up when it connects again.
func (b *bridge) send(events ...bridgeEvent) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for page := range b.pages {
		for _, e := range events {
			select {
			case page <- e:
				continue
			default:
			}
			delete(b.pages, page)
			close(page)
			break
		}
	}
}

// report passes on what was just added to a game log.
func (b *bridge) report(f *follower, events []gamelog.Event, newSession bool) {
	channel := logChannel(f.channel)
	if channel == "UNKNOWN" {
		return
	}
	var out []bridgeEvent
	if newSession {
		out = append(out, bridgeEvent{Type: "session_reset", Channel: channel})
	}
	b.send(append(out, received(*f.names, channel, events, false)...)...)
}

// received leaves out sessions that have ended, as SCMDB asks. The import file is for those.
func received(n names, channel string, events []gamelog.Event, replay bool) []bridgeEvent {
	var out []bridgeEvent
	for _, e := range events {
		if e.Old {
			continue
		}
		name := e.Name
		if tags := n.index.Lookup(e.Name); len(tags) > 0 && n.english[tags[0]] != "" {
			name = n.english[tags[0]]
		}
		out = append(out, bridgeEvent{Type: "blueprint_received", Channel: channel, Replay: replay, Name: name, TS: float64(e.Time.UnixMilli()) / 1000})
	}
	return out
}

type watched struct {
	channel, dir string
	names        names
}

// watched returns the channels SCMDB accepts whose names are known.
func (t *tracker) watched(cur config.Settings) []watched {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []watched
	for _, c := range cur.Channels {
		f, channel := t.followers[c.ID], logChannel(c)
		if channel != "UNKNOWN" && f != nil && f.names != nil {
			out = append(out, watched{channel, c.Path, *f.names})
		}
	}
	return out
}

func (s *Server) ping(w http.ResponseWriter, _ *http.Request) {
	channel := "UNKNOWN"
	for _, c := range s.Config.Get().Channels {
		if channel = logChannel(c); channel != "UNKNOWN" {
			break
		}
	}
	reply(w, map[string]string{"status": "ok", "version": protocol, "channel": channel, "client": clientName, "clientVersion": clientVer}, nil)
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	out := http.NewResponseController(w)
	write := func(e bridgeEvent) {
		raw, _ := json.Marshal(e)
		fmt.Fprintf(w, "data: %s\n\n", raw)
	}
	page := s.bridge.join()
	defer s.bridge.leave(page)
	log.Print("SCMDB watcher: a page connected")
	defer log.Print("SCMDB watcher: a page disconnected")
	list := s.tracker.watched(s.Config.Get())
	for _, c := range list {
		// Without a log there is nothing to catch up on.
		events, _ := gamelog.Current(c.dir, c.names.matcher)
		for _, e := range received(c.names, c.channel, events[max(0, len(events)-replayLimit):], true) {
			write(e)
		}
	}
	for _, c := range list {
		write(bridgeEvent{Type: "state_snapshot", Channel: c.channel, Active: &[]struct{}{}})
	}
	tick := time.NewTicker(heartbeat)
	defer tick.Stop()
	for {
		if out.Flush() != nil {
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-tick.C:
			// The names were still being read when the page connected. Closing makes it connect again.
			if len(list) == 0 && len(s.tracker.watched(s.Config.Get())) > 0 {
				return
			}
			fmt.Fprint(w, ": heartbeat\n\n")
		case e, ok := <-page:
			if !ok {
				return
			}
			write(e)
		}
	}
}
