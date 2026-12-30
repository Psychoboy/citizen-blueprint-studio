package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"time"

	"citizen-blueprint-studio/internal/config"
	"citizen-blueprint-studio/internal/server"
	"citizen-blueprint-studio/internal/smartcitizen"
	"citizen-blueprint-studio/internal/stock"
)

func main() {
	defaultPath, err := config.DefaultPath()
	configPath := flag.String("config", defaultPath, "settings file")
	check := flag.Bool("check", false, "read the game text of every channel, print the result and exit")
	quiet := flag.Bool("background", false, "start without opening the page")
	flag.Parse()
	if err == nil || *configPath != "" {
		err = run(*configPath, *check, *quiet)
	}
	if err != nil {
		log.Print(err)
		showError(err.Error())
		os.Exit(1)
	}
}

func run(configPath string, check, quiet bool) error {
	debug.SetGCPercent(50)
	store, err := config.Open(configPath)
	if err != nil {
		return err
	}
	cache := &stock.Cache{}
	cur := store.Get()
	if check {
		return printCheck(cache, cur)
	}
	logPath := filepath.Join(filepath.Dir(configPath), "app.log")
	if f, err := os.Create(logPath); err == nil {
		defer f.Close()
		log.SetOutput(io.MultiWriter(f, os.Stderr))
	}

	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(cur.Port))
	url := "http://" + addr
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		if alreadyRunning(url) {
			if quiet {
				return nil
			}
			return openBrowser(url)
		}
		return fmt.Errorf("port %d is used by another program. Change \"port\" in %s", cur.Port, configPath)
	}
	app := &server.Server{Version: appVersion(), Config: store, Stock: cache, SmartCitizen: smartcitizen.Owned, LogPath: logPath, Ask: ask, Tell: showError}
	srv := &http.Server{Handler: app.Handler(cur.Port), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()
	go app.Track()
	log.Printf("version %s, running at %s", appVersion(), url)
	if !quiet {
		if err := openBrowser(url); err != nil {
			log.Print(err)
		}
	}
	waitForQuit(url)
	log.Print("quit")
	return srv.Close()
}

func alreadyRunning(url string) bool {
	client := http.Client{Timeout: 2 * time.Second}
	res, err := client.Get(url + "/api/ping")
	if err != nil {
		return false
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 100))
	return string(body) == server.PingReply
}

func printCheck(cache *stock.Cache, cur config.Settings) error {
	if len(cur.Channels) == 0 {
		return errors.New("no game found")
	}
	for _, c := range cur.Channels {
		res, err := server.Check(cache, cur, c)
		if err != nil {
			return fmt.Errorf("%s: %w", c.Name, err)
		}
		fmt.Printf("%s: %d strings in %s, %d missions, %d languages, %d ms %s\n", c.Name, res.Strings, cur.Language, res.Missions, len(res.Languages), res.Millis, res.Problem)
	}
	return nil
}
