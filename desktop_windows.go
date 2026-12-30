package main

import (
	_ "embed"
	"log"
	"os/exec"
	"path/filepath"

	"fyne.io/systray"
	"golang.org/x/sys/windows"
)

//go:embed icon.ico
var icon []byte

// openBrowser uses a helper process because ShellExecute would leave tens of MB of shell libraries loaded here.
func openBrowser(url string) error {
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	return exec.Command(filepath.Join(system, "rundll32.exe"), "url.dll,FileProtocolHandler", url).Run()
}

func showError(text string) { messageBox(text, windows.MB_ICONERROR) }

func ask(text string) bool {
	const yes = 6
	return messageBox(text, windows.MB_ICONQUESTION|windows.MB_YESNO|windows.MB_SETFOREGROUND) == yes
}

func messageBox(text string, kind uint32) int32 {
	t, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return 0
	}
	title, _ := windows.UTF16PtrFromString("Citizen Blueprint Studio")
	answer, _ := windows.MessageBox(0, t, title, kind)
	return answer
}

func waitForQuit(url string) {
	open := func() {
		if err := openBrowser(url); err != nil {
			log.Print(err)
		}
	}
	systray.Run(func() {
		systray.SetIcon(icon)
		systray.SetTooltip("Citizen Blueprint Studio " + appVersion())
		systray.SetOnTapped(open)
		openItem := systray.AddMenuItem("Open", "")
		quitItem := systray.AddMenuItem("Quit", "")
		go func() {
			for {
				select {
				case <-openItem.ClickedCh:
					open()
				case <-quitItem.ClickedCh:
					systray.Quit()
					return
				}
			}
		}()
	}, nil)
}
