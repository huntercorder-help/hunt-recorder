// Hunt Recorder records Monster Hunter Wilds whenever it runs and finds the
// hunts in the footage afterwards. It only films the screen: it never opens,
// reads or changes the game's process or files.
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"syscall"
	"time"

	"huntrecorder/internal/app"
	"huntrecorder/internal/i18n"
	"huntrecorder/internal/platform"
	"huntrecorder/internal/server"
)

type contact struct{ Addr, Token, Version string }

func contactFile() string { return filepath.Join(platform.DataDir(), "running.json") }

func main() {
	if slices.Contains(os.Args[1:], "--version") {
		fmt.Println(app.Version) // asked by the previous version before it steps aside
		return
	}
	platform.Setup()
	i18n.Set(platform.UILanguage())
	background := slices.Contains(os.Args[1:], "--background")
	updated := slices.Contains(os.Args[1:], "--updated")
	first := platform.FirstInstance()
	for i := 0; updated && !first && i < 150; i++ { // the previous version is closing
		time.Sleep(200 * time.Millisecond)
		first = platform.FirstInstance()
	}
	if !first {
		if !background {
			wakeOther()
		}
		return
	}
	os.Remove(contactFile()) // left behind if the last run ended abruptly
	a, err := app.New()
	if err != nil {
		platform.Alert("Hunt Recorder could not start", err.Error())
		os.Exit(1)
	}
	srv, err := server.Start(a)
	if err != nil {
		platform.Alert("Hunt Recorder could not start", err.Error())
		os.Exit(1)
	}
	b, _ := json.Marshal(contact{srv.Addr(), srv.Token(), app.Version})
	os.WriteFile(contactFile(), b, 0o600)
	defer os.Remove(contactFile())

	open := func() {
		a.Showing()
		if err := platform.OpenUI(srv.URL(), filepath.Join(a.Data, "window")); err != nil {
			a.Log.Printf("opening the window: %v", err)
		}
	}
	srv.Show = open
	quit := func() {
		a.Shutdown()
		platform.QuitTray()
	}
	var next *exec.Cmd
	a.Restart = func(exe string, show bool) {
		next = exec.Command(exe, "--updated")
		if !show {
			next.Args = append(next.Args, "--background")
		}
		next.Dir = filepath.Dir(exe)
		go func() {
			if show {
				platform.CloseUI()
			}
			quit()
		}()
	}
	go a.Run()
	if updated {
		go a.Updated()
	}
	if !background {
		go open()
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() { <-sig; quit() }()

	err = platform.RunTray(platform.TrayActions{
		Open: open,
		ToggleRec: func() {
			if a.Status().Mode == "recording" {
				a.StopRecording(true)
			} else if err := a.StartManual(); err != nil {
				platform.Notify("Not recording", err.Error())
			}
		},
		TogglePaus: func() { a.SetPaused(!a.Status().Paused) },
		OpenFolder: func() { platform.OpenFolder(a.Store().Root) },
		Bookmark:   func() { a.Bookmark("") },
		KeepHunt: func() {
			if err := a.KeepHunt(); err != nil {
				a.Tell("Nothing to save", "No game is being recorded right now.")
			}
		},
		Quit: quit,
	}, func(msg string) { a.Log.Printf("%s", msg); platform.Notify("Hotkey not available", msg) })
	if err != nil {
		a.Log.Printf("tray: %v", err)
		platform.Alert("Hunt Recorder", fmt.Sprintf("The icon next to the clock could not be shown: %v", err))
		a.Shutdown()
	}
	if next != nil {
		if err := next.Start(); err != nil {
			a.Log.Printf("starting the new version: %v", err)
		}
	}
}

// wakeOther asks the copy that is already running to show its window. If that is
// another version it says so, or the player would think the new one had opened.
func wakeOther() {
	b, err := os.ReadFile(contactFile())
	var c contact
	if err != nil || json.Unmarshal(b, &c) != nil {
		return
	}
	if c.Version != app.Version {
		old := "Another version"
		if c.Version != "" {
			old = "Version " + c.Version
		}
		platform.Alert("Hunt Recorder is already open", old+" of Hunt Recorder is still running, so version "+app.Version+" was not started.\n\nRight-click its icon next to the clock, choose Quit, and open this one again.")
		return
	}
	platform.YieldForeground()
	req, _ := http.NewRequest(http.MethodPost, "http://"+c.Addr+"/api/show", nil)
	req.Header.Set("X-Key", c.Token)
	cl := http.Client{Timeout: 5 * time.Second}
	if r, err := cl.Do(req); err == nil {
		r.Body.Close()
	}
}
