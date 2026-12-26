// Package platform holds everything that talks to the operating system.
package platform

import "huntrecorder/internal/recorder"

// Process is a running program.
type Process struct {
	PID uint32
	Exe string // file name only
}

// Window is the main window of a program.
type Window struct {
	Handle     uint64
	W, H       int
	Minimized  bool
	MonAdapter int // graphics card the monitor is attached to
	Monitor    int // output number on that card
	MonW, MonH int
}

// TrayState is what the tray icon shows.
// AutoStartState says whether Windows opens the app after sign-in.
type AutoStartState string

const (
	AutoStartOff     AutoStartState = "off"
	AutoStartOn      AutoStartState = "on"
	AutoStartBlocked AutoStartState = "blocked" // switched on here, but off in Windows' own list
)

type TrayState struct {
	Recording bool
	Paused    bool
	Tip       string
}

// TrayActions are called from the tray menu and hotkeys.
type TrayActions struct {
	Open       func()
	ToggleRec  func()
	TogglePaus func()
	OpenFolder func()
	Bookmark   func()
	KeepHunt   func()
	Quit       func()
}

// Hotkey is a key combination such as Ctrl+Shift+F9.
type Hotkey struct {
	Mods uint32
	Key  uint32
}

// FileKind selects what a file dialog offers.
type FileKind int

const (
	PickVideo FileKind = iota
	PickFolder
	PickProgram
	PickBackup
)

// GPUs lists graphics cards in the order FFmpeg numbers them.
var _ = recorder.Adapter{}
