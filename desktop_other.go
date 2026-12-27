//go:build !windows

package main

import (
	"os"
	"os/exec"
	"os/signal"
	"syscall"
)

func openBrowser(url string) error { return exec.Command("xdg-open", url).Start() }

func showError(string) {}

var ask func(string) bool

func waitForQuit(string) {
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
}
