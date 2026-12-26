//go:build !windows

package platform

// A stand-in for Windows so the whole app can be run and tested on Linux. The
// "game" is any process whose first argument is MonsterHunterWilds.exe.

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"huntrecorder/internal/ffmpeg"
	"huntrecorder/internal/recorder"

	"huntrecorder/internal/i18n"
)

func init() {
	ffmpeg.Prepare = func(cmd *exec.Cmd, background bool) {}
	recorder.Contain = func(cmd *exec.Cmd) {}
}

func Setup()            {}
func IsWindows11() bool { return true }
func OSName() string    { return "development build" }

func Processes() ([]Process, error) {
	dirs, _ := filepath.Glob("/proc/[0-9]*/cmdline")
	var out []Process
	for _, d := range dirs {
		b, err := os.ReadFile(d)
		if err != nil || len(b) == 0 {
			continue
		}
		arg0, _, _ := strings.Cut(string(b), "\x00")
		pid, _ := strconv.Atoi(strings.Split(d, "/")[2])
		out = append(out, Process{PID: uint32(pid), Exe: filepath.Base(arg0)})
	}
	return out, nil
}

// SteamGame reads the id a test has written down as running.
func SteamGame([]string) (app, dir string) {
	b, _ := os.ReadFile(filepath.Join(base(), "steam-running"))
	return strings.TrimSpace(string(b)), filepath.Join(base(), "Steam")
}

func size() (w, h int) {
	w, h = 1280, 720
	fmt.Sscanf(os.Getenv("WR_WINDOW"), "%dx%d", &w, &h)
	return
}

func GameWindow(pid uint32) (Window, bool) {
	w, h := size()
	if _, err := os.Stat(filepath.Join(base(), "minimised")); err == nil { // for tests
		return Window{Handle: uint64(pid), Minimized: true}, true
	}
	return Window{Handle: uint64(pid), W: w, H: h, MonW: w, MonH: h}, true
}

func WindowAlive(h uint64) bool {
	return syscall.Kill(int(h), 0) == nil
}

func PrimaryMonitor() Window {
	w, h := size()
	return Window{W: w, H: h, MonW: w, MonH: h}
}

func UIWindow() Window { return PrimaryMonitor() }

func Adapters() []recorder.Adapter { return nil }

func base() string {
	if d := os.Getenv("WR_HOME"); d != "" {
		return d
	}
	d, _ := os.UserHomeDir()
	return d
}

func VideosDir() string { return filepath.Join(base(), "Videos") }
func DataDir() string   { return filepath.Join(base(), "HuntRecorderData") }

func FreeSpace(path string) (uint64, error) {
	var s syscall.Statfs_t
	if err := syscall.Statfs(path, &s); err != nil {
		return 0, err
	}
	return s.Bavail * uint64(s.Bsize), nil
}

var lock *os.File // held as long as the app runs

func FirstInstance() bool {
	os.MkdirAll(DataDir(), 0o755)
	f, err := os.OpenFile(filepath.Join(DataDir(), "lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return true
	}
	lock = f
	return syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil
}

func YieldForeground()            {}
func CloseUI()                    {}
func OpenUI(url, _ string) error  { fmt.Println("UI:", url); return nil }
func Alert(title, text string)    { fmt.Println("ALERT", title, text) }
func OpenFolder(dir string) error { return nil }
func OpenLink(url string) error   { fmt.Println("LINK", url); return nil }
func UIProcess() uint32           { return 1 }
func Reveal(path string) error    { return nil }

func Recycle(path string) error {
	bin := filepath.Join(base(), "RecycleBin")
	os.MkdirAll(bin, 0o755)
	return os.Rename(path, filepath.Join(bin, filepath.Base(path)))
}

func PickPath(kind FileKind, title string) (string, error) {
	if p := os.Getenv("WR_PICK"); p != "" {
		return p, nil
	}
	return "", errors.New("no file dialog in the development build")
}

var quit = make(chan struct{})

func RunTray(act TrayActions, _ func(string)) error { <-quit; return nil }
func SetTray(TrayState)                             {}
func SetHotkeys(record, bookmark, keep Hotkey)      {}
func Notify(title, text string)                     { fmt.Printf("NOTIFY %s | %s\n", i18n.T(title), i18n.T(text)) }
func Popup(title, text string)                      { fmt.Printf("POPUP %s | %s\n", i18n.T(title), i18n.T(text)) }

// UILanguage is the language of the system.
func UILanguage() string { return os.Getenv("WR_LANG") }
func QuitTray()          { close(quit) }

func AutoStart() AutoStartState {
	if b, err := os.ReadFile(filepath.Join(DataDir(), "autostart")); err == nil {
		return AutoStartState(b)
	}
	return AutoStartOff
}

func SetAutoStart(on bool) error {
	f := filepath.Join(DataDir(), "autostart")
	if on {
		return os.WriteFile(f, []byte(AutoStartOn), 0o600)
	}
	return os.RemoveAll(f)
}
