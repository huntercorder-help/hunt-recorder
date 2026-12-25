//go:build windows

package platform

import (
	_ "embed"
	"encoding/binary"
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"huntrecorder/internal/i18n"
)

//go:embed icon_idle.ico
var icoIdle []byte

//go:embed icon_rec.ico
var icoRec []byte

var (
	pRegisterClassExW         = user32.NewProc("RegisterClassExW")
	pCreateWindowExW          = user32.NewProc("CreateWindowExW")
	pDefWindowProcW           = user32.NewProc("DefWindowProcW")
	pGetMessageW              = user32.NewProc("GetMessageW")
	pTranslateMessage         = user32.NewProc("TranslateMessage")
	pDispatchMessageW         = user32.NewProc("DispatchMessageW")
	pPostMessageW             = user32.NewProc("PostMessageW")
	pPostQuitMessage          = user32.NewProc("PostQuitMessage")
	pRegisterWindowMessageW   = user32.NewProc("RegisterWindowMessageW")
	pCreatePopupMenu          = user32.NewProc("CreatePopupMenu")
	pAppendMenuW              = user32.NewProc("AppendMenuW")
	pTrackPopupMenu           = user32.NewProc("TrackPopupMenu")
	pDestroyMenu              = user32.NewProc("DestroyMenu")
	pSetMenuDefaultItem       = user32.NewProc("SetMenuDefaultItem")
	pGetCursorPos             = user32.NewProc("GetCursorPos")
	pGetSystemMetrics         = user32.NewProc("GetSystemMetrics")
	pCreateIconFromResourceEx = user32.NewProc("CreateIconFromResourceEx")
	pRegisterHotKey           = user32.NewProc("RegisterHotKey")
	pUnregisterHotKey         = user32.NewProc("UnregisterHotKey")
	pShellNotifyIconW         = shell32.NewProc("Shell_NotifyIconW")
	pGetModuleHandleW         = kernel32.NewProc("GetModuleHandleW")
)

type notifyIconData struct {
	Size     uint32
	Wnd      uintptr
	ID       uint32
	Flags    uint32
	Callback uint32
	Icon     uintptr
	Tip      [128]uint16
	State    uint32
	Mask     uint32
	Info     [256]uint16
	Version  uint32
	Title    [64]uint16
	InfoFlag uint32
	GUID     guid
	Balloon  uintptr
}

type wndClassEx struct {
	Size, Style        uint32
	Proc               uintptr
	ClsExtra, WndExtra int32
	Instance, Icon     uintptr
	Cursor, Background uintptr
	Menu, Class        *uint16
	IconSm             uintptr
}

type message struct {
	Wnd            uintptr
	Msg            uint32
	WParam, LParam uintptr
	Time           uint32
	X, Y           int32
	Private        uint32
}

const (
	wmCommandTray = 0x8000 + 1 // mouse activity on the tray icon
	wmRefresh     = 0x8000 + 2 // state or hotkeys changed
	wmQuitTray    = 0x8000 + 3

	menuOpen = iota + 100
	menuRec
	menuPause
	menuFolder
	menuQuit

	hotRec  = 1
	hotMark = 2
	hotKeep = 3
)

type tray struct {
	mu      sync.Mutex
	wnd     uintptr
	state   TrayState
	act     TrayActions
	rec     Hotkey
	mark    Hotkey
	keep    Hotkey
	keysNew bool
	keyErr  func(string)
	notes   []note
	taskbar uint32
	icons   [2]uintptr
	added   bool
}

type note struct{ title, text string }

var theTray tray

// RunTray shows the tray icon and handles it until QuitTray is called.
func RunTray(act TrayActions, onKeyError func(string)) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	t := &theTray
	t.act, t.keyErr = act, onKeyError
	inst, _, _ := pGetModuleHandleW.Call(0)
	cls := wstr("HuntRecorderTray")
	wc := wndClassEx{Proc: syscall.NewCallback(t.proc), Instance: inst, Class: cls}
	wc.Size = uint32(unsafe.Sizeof(wc))
	if r, _, err := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return fmt.Errorf("tray window class: %w", err)
	}
	r, _, err := pRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(wstr("TaskbarCreated"))))
	t.taskbar = uint32(r)
	_ = err
	wnd, _, err := pCreateWindowExW.Call(0, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(wstr("Hunt Recorder tray"))), 0, 0, 0, 0, 0, 0, 0, inst, 0)
	if wnd == 0 {
		return fmt.Errorf("tray window: %w", err)
	}
	t.icons[0], t.icons[1] = loadIcon(icoIdle), loadIcon(icoRec)
	t.mu.Lock()
	t.wnd = wnd
	t.mu.Unlock()
	t.refresh()
	var m message
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return nil
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func (t *tray) post(msg uint32) {
	t.mu.Lock()
	w := t.wnd
	t.mu.Unlock()
	if w != 0 {
		pPostMessageW.Call(w, uintptr(msg), 0, 0)
	}
}

// SetTray updates the icon and its tooltip.
func SetTray(s TrayState) {
	s.Tip = i18n.T(s.Tip)
	theTray.mu.Lock()
	theTray.state = s
	theTray.mu.Unlock()
	theTray.post(wmRefresh)
}

// SetHotkeys changes the global key combinations.
func SetHotkeys(record, bookmark, keep Hotkey) {
	theTray.mu.Lock()
	theTray.rec, theTray.mark, theTray.keep, theTray.keysNew = record, bookmark, keep, true
	theTray.mu.Unlock()
	theTray.post(wmRefresh)
}

// Notify shows a Windows notification.
func Notify(title, text string) {
	title, text = i18n.T(title), i18n.T(text)
	theTray.mu.Lock()
	theTray.notes = append(theTray.notes, note{title, text})
	theTray.mu.Unlock()
	theTray.post(wmRefresh)
}

// QuitTray ends RunTray.
func QuitTray() { theTray.post(wmQuitTray) }

func put(dst []uint16, s string) {
	u, _ := syscall.UTF16FromString(s)
	if len(u) > len(dst) {
		u = append(u[:len(dst)-1], 0)
	}
	copy(dst, u)
}

func (t *tray) refresh() {
	t.mu.Lock()
	s, wnd := t.state, t.wnd
	notes := t.notes
	t.notes = nil
	keys, rec, mark, keep := t.keysNew, t.rec, t.mark, t.keep
	t.keysNew = false
	t.mu.Unlock()

	d := notifyIconData{Wnd: wnd, ID: 1, Flags: 1 | 2 | 4, Callback: wmCommandTray, Icon: t.icons[0]}
	d.Size = uint32(unsafe.Sizeof(d))
	if s.Recording {
		d.Icon = t.icons[1]
	}
	tip := s.Tip
	if tip == "" {
		tip = "Hunt Recorder"
	}
	put(d.Tip[:], tip)
	const add, modify = 0, 1
	op := uintptr(modify)
	if !t.added {
		op = add
	}
	if r, _, _ := pShellNotifyIconW.Call(op, uintptr(unsafe.Pointer(&d))); r != 0 {
		t.added = true
	}
	for _, n := range notes {
		b := notifyIconData{Wnd: wnd, ID: 1, Flags: 0x10, InfoFlag: 1 | 0x10} // information, no sound
		b.Size = uint32(unsafe.Sizeof(b))
		put(b.Title[:], n.title)
		put(b.Info[:], n.text)
		pShellNotifyIconW.Call(modify, uintptr(unsafe.Pointer(&b)))
	}
	if keys {
		for id, k := range map[uintptr]Hotkey{hotRec: rec, hotMark: mark, hotKeep: keep} {
			pUnregisterHotKey.Call(wnd, id)
			if k.Key == 0 {
				continue
			}
			const noRepeat = 0x4000
			if r, _, _ := pRegisterHotKey.Call(wnd, id, uintptr(k.Mods|noRepeat), uintptr(k.Key)); r == 0 && t.keyErr != nil {
				name := map[uintptr]string{hotRec: "record", hotMark: "bookmark", hotKeep: "save this hunt"}[id]
				go t.keyErr("The \"" + name + "\" hotkey is already used by another program.")
			}
		}
	}
}

func (t *tray) proc(wnd, msg, wp, lp uintptr) uintptr {
	run := func(f func()) {
		if f != nil {
			go f()
		}
	}
	switch uint32(msg) {
	case wmCommandTray:
		const lButtonUp, rButtonUp, balloonClick = 0x202, 0x205, 0x405
		switch uint32(lp) & 0xFFFF {
		case lButtonUp, balloonClick:
			run(t.act.Open)
		case rButtonUp:
			t.menu(wnd)
		}
		return 0
	case wmRefresh:
		t.refresh()
		return 0
	case wmQuitTray:
		d := notifyIconData{Wnd: wnd, ID: 1}
		d.Size = uint32(unsafe.Sizeof(d))
		pShellNotifyIconW.Call(2, uintptr(unsafe.Pointer(&d)))
		pPostQuitMessage.Call(0)
		return 0
	case 0x0312: // hotkey pressed
		if wp == hotRec {
			run(t.act.ToggleRec)
		} else if wp == hotMark {
			run(t.act.Bookmark)
		} else if wp == hotKeep {
			run(t.act.KeepHunt)
		}
		return 0
	case 0x0011: // Windows is shutting down: finish the file first
		if t.act.Quit != nil {
			t.act.Quit()
		}
		return 1
	}
	if t.taskbar != 0 && uint32(msg) == t.taskbar { // Explorer restarted
		t.added = false
		t.refresh()
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(wnd, msg, wp, lp)
	return r
}

func (t *tray) menu(wnd uintptr) {
	m, _, _ := pCreatePopupMenu.Call()
	if m == 0 {
		return
	}
	defer pDestroyMenu.Call(m)
	t.mu.Lock()
	s := t.state
	t.mu.Unlock()
	item := func(id uintptr, text string, checked bool) {
		f := uintptr(0)
		if checked {
			f = 0x8
		}
		pAppendMenuW.Call(m, f, id, uintptr(unsafe.Pointer(wstr(i18n.T(text)))))
	}
	sep := func() { pAppendMenuW.Call(m, 0x800, 0, 0) }
	item(menuOpen, "Open Hunt Recorder", false)
	pSetMenuDefaultItem.Call(m, menuOpen, 0)
	if s.Recording {
		item(menuRec, "Stop recording", false)
	} else {
		item(menuRec, "Start recording now", false)
	}
	item(menuPause, "Pause automatic recording", s.Paused)
	item(menuFolder, "Open recordings folder", false)
	sep()
	item(menuQuit, "Quit", false)
	var pt struct{ X, Y int32 }
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	pSetForegroundWindow.Call(wnd) // so the menu closes when clicking elsewhere
	const returnCmd, rightButton = 0x100, 0x2
	id, _, _ := pTrackPopupMenu.Call(m, returnCmd|rightButton, uintptr(pt.X), uintptr(pt.Y), 0, wnd, 0)
	pPostMessageW.Call(wnd, 0, 0, 0)
	var f func()
	switch id {
	case menuOpen:
		f = t.act.Open
	case menuRec:
		f = t.act.ToggleRec
	case menuPause:
		f = t.act.TogglePaus
	case menuFolder:
		f = t.act.OpenFolder
	case menuQuit:
		f = t.act.Quit
	}
	if f != nil {
		go f()
	}
}

// loadIcon picks the best size for this screen out of an .ico file.
func loadIcon(ico []byte) uintptr {
	if len(ico) < 6 {
		return 0
	}
	want, _, _ := pGetSystemMetrics.Call(49) // small icon width
	if want == 0 {
		want = 16
	}
	n := int(binary.LittleEndian.Uint16(ico[4:]))
	best, bestW := -1, 0
	for i := 0; i < n; i++ {
		w := int(ico[6+16*i])
		if w == 0 {
			w = 256
		}
		if best < 0 || (w >= int(want) && (bestW < int(want) || w < bestW)) {
			best, bestW = i, w
		}
	}
	if best < 0 {
		return 0
	}
	e := ico[6+16*best:]
	size, off := binary.LittleEndian.Uint32(e[8:]), binary.LittleEndian.Uint32(e[12:])
	data := ico[off : off+size]
	h, _, _ := pCreateIconFromResourceEx.Call(uintptr(unsafe.Pointer(&data[0])), uintptr(size), 1, 0x00030000, want, want, 0)
	return h
}
