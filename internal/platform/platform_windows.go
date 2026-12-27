//go:build windows

package platform

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"huntrecorder/internal/ffmpeg"
	"huntrecorder/internal/i18n"
	"huntrecorder/internal/recorder"
	"huntrecorder/internal/winlib"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	ole32    = syscall.NewLazyDLL("ole32.dll")
	ntdll    = syscall.NewLazyDLL("ntdll.dll")

	pEnumWindows              = user32.NewProc("EnumWindows")
	pIsWindowVisible          = user32.NewProc("IsWindowVisible")
	pIsWindow                 = user32.NewProc("IsWindow")
	pIsIconic                 = user32.NewProc("IsIconic")
	pGetClientRect            = user32.NewProc("GetClientRect")
	pGetWindowThreadProcessID = user32.NewProc("GetWindowThreadProcessId")
	pGetWindowTextW           = user32.NewProc("GetWindowTextW")
	pGetClassNameW            = user32.NewProc("GetClassNameW")
	pMonitorFromWindow        = user32.NewProc("MonitorFromWindow")
	pShowWindow               = user32.NewProc("ShowWindow")
	pSetForegroundWindow      = user32.NewProc("SetForegroundWindow")
	pFindWindowExW            = user32.NewProc("FindWindowExW")
	pAllowSetForeground       = user32.NewProc("AllowSetForegroundWindow")
	pSetDpiAwareness          = user32.NewProc("SetProcessDpiAwarenessContext")

	pGetDiskFreeSpaceExW      = kernel32.NewProc("GetDiskFreeSpaceExW")
	pCreateMutexW             = kernel32.NewProc("CreateMutexW")
	pCreateJobObjectW         = kernel32.NewProc("CreateJobObjectW")
	pSetInformationJobObject  = kernel32.NewProc("SetInformationJobObject")
	pAssignProcessToJobObject = kernel32.NewProc("AssignProcessToJobObject")

	pSHGetKnownFolderPath = shell32.NewProc("SHGetKnownFolderPath")
	pSHFileOperationW     = shell32.NewProc("SHFileOperationW")
	pShellExecuteW        = shell32.NewProc("ShellExecuteW")

	pCoInitializeEx   = ole32.NewProc("CoInitializeEx")
	pCoUninitialize   = ole32.NewProc("CoUninitialize")
	pCoCreateInstance = ole32.NewProc("CoCreateInstance")
	pCoTaskMemFree    = ole32.NewProc("CoTaskMemFree")

	pRtlGetVersion      = ntdll.NewProc("RtlGetVersion")
	pCreateDXGIFactory1 = winlib.New("dxgi.dll", "CreateDXGIFactory1")
)

type guid struct {
	A    uint32
	B, C uint16
	D    [8]byte
}

type rect struct{ L, T, R, B int32 }

// vcall calls method number slot of a COM object.
//
//go:uintptrescapes
func vcall(obj unsafe.Pointer, slot uintptr, args ...uintptr) uintptr {
	table := *(*unsafe.Pointer)(obj)
	fn := *(*uintptr)(unsafe.Add(table, slot*unsafe.Sizeof(uintptr(0))))
	all := make([]uintptr, 0, 8)
	all = append(all, uintptr(obj))
	all = append(all, args...)
	r, _, _ := syscall.SyscallN(fn, all...)
	runtime.KeepAlive(args)
	return r
}

func failed(hr uintptr) bool { return int32(hr) < 0 }

func release(p *unsafe.Pointer) {
	if *p != nil {
		vcall(*p, 2)
		*p = nil
	}
}

func wstr(s string) *uint16 {
	p, err := syscall.UTF16PtrFromString(s)
	if err != nil {
		p, _ = syscall.UTF16PtrFromString("")
	}
	return p
}

func goString(p unsafe.Pointer) string {
	if p == nil {
		return ""
	}
	u := unsafe.Slice((*uint16)(p), 32768)
	for i, c := range u {
		if c == 0 {
			return syscall.UTF16ToString(u[:i])
		}
	}
	return ""
}

func init() {
	ffmpeg.Prepare = func(cmd *exec.Cmd, background bool) {
		const noWindow, belowNormal = 0x08000000, 0x00004000
		f := uint32(noWindow)
		if background {
			f |= belowNormal
		}
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: f}
	}
	recorder.Contain = containProcess
}

// Setup must run before any window is created.
func Setup() {
	if pSetDpiAwareness.Find() == nil {
		pSetDpiAwareness.Call(^uintptr(3)) // per-monitor aware, version 2 (-4)
	}
}

var osBuild = sync.OnceValue(func() int {
	var v struct {
		Size, Major, Minor, Build, Platform uint32
		CSD                                 [128]uint16
	}
	v.Size = uint32(unsafe.Sizeof(v))
	pRtlGetVersion.Call(uintptr(unsafe.Pointer(&v)))
	return int(v.Build)
})

// IsWindows11 reports whether window capture can be done without Windows
// drawing a coloured frame around the game.
func IsWindows11() bool { return osBuild() >= 22000 }

// OSName describes the system for the diagnostics report.
func OSName() string {
	n := "Windows 10"
	if IsWindows11() {
		n = "Windows 11"
	}
	return fmt.Sprintf("%s (build %d)", n, osBuild())
}

// Processes lists running programs.
func Processes() ([]Process, error) {
	h, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer syscall.CloseHandle(h)
	var e syscall.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	var out []Process
	for err = syscall.Process32First(h, &e); err == nil; err = syscall.Process32Next(h, &e) {
		out = append(out, Process{PID: e.ProcessID, Exe: syscall.UTF16ToString(e.ExeFile[:])})
	}
	return out, nil
}

// readUser reads one value from the player's part of the registry.
func readUser(path, name string) (kind uint32, data []byte) {
	var k syscall.Handle
	if syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, wstr(path), 0, syscall.KEY_READ, &k) != nil {
		return 0, nil
	}
	defer syscall.RegCloseKey(k)
	buf := make([]byte, 2048)
	n := uint32(len(buf))
	if syscall.RegQueryValueEx(k, wstr(name), nil, &kind, &buf[0], &n) != nil {
		return 0, nil
	}
	return kind, buf[:n]
}

const steamKey = `Software\Valve\Steam`

// SteamGame is the id of the game that Steam says is running, and the folder
// Steam is installed in. Both come from Steam's own notes in the registry, so
// the game does not have to be asked. known lists ids worth checking one by one.
func SteamGame(known []string) (app, dir string) {
	number := func(path, name string) uint32 {
		if kind, b := readUser(path, name); kind == syscall.REG_DWORD && len(b) == 4 {
			return binary.LittleEndian.Uint32(b)
		}
		return 0
	}
	if kind, b := readUser(steamKey, "SteamPath"); kind == syscall.REG_SZ {
		u := make([]uint16, len(b)/2)
		for i := range u {
			u[i] = binary.LittleEndian.Uint16(b[i*2:])
		}
		dir = filepath.FromSlash(syscall.UTF16ToString(u))
	}
	last := ""
	if id := number(steamKey, "RunningAppID"); id != 0 { // the one started last
		last = strconv.Itoa(int(id))
	}
	if slices.Contains(known, last) {
		return last, dir
	}
	for _, id := range known {
		if number(steamKey+`\Apps\`+id, "Running") == 1 {
			return id, dir
		}
	}
	return last, dir
}

// enumWindows visits every top-level window. Windows callbacks cannot be freed,
// so one is made and shared.
var (
	enumMu sync.Mutex
	enumFn func(h uintptr) bool
	enumCB = sync.OnceValue(func() uintptr {
		return syscall.NewCallback(func(h, _ uintptr) uintptr {
			if enumFn(h) {
				return 1
			}
			return 0
		})
	})
)

func enumWindows(fn func(h uintptr) bool) {
	enumMu.Lock()
	defer enumMu.Unlock()
	enumFn = fn
	pEnumWindows.Call(enumCB(), 0)
	enumFn = nil
}

func isTrue(p *syscall.LazyProc, h uintptr) bool {
	r, _, _ := p.Call(h)
	return r != 0
}

// GameWindow finds the largest visible window of a program.
func GameWindow(pid uint32) (Window, bool) {
	var best Window
	enumWindows(func(h uintptr) bool {
		var owner uint32
		pGetWindowThreadProcessID.Call(h, uintptr(unsafe.Pointer(&owner)))
		if owner != pid || !isTrue(pIsWindowVisible, h) {
			return true
		}
		if isTrue(pIsIconic, h) {
			if best.Handle == 0 {
				best = Window{Handle: uint64(h), Minimized: true}
			}
			return true
		}
		var rc rect
		pGetClientRect.Call(h, uintptr(unsafe.Pointer(&rc)))
		if w, ht := int(rc.R-rc.L), int(rc.B-rc.T); w*ht > best.W*best.H {
			best = Window{Handle: uint64(h), W: w, H: ht}
		}
		return true
	})
	if best.Handle == 0 {
		return best, false
	}
	const nearest = 2
	mon, _, _ := pMonitorFromWindow.Call(uintptr(best.Handle), nearest)
	for _, o := range outputs() {
		if o.monitor == mon {
			best.MonAdapter, best.Monitor, best.MonW, best.MonH = o.adapter, o.index, o.w, o.h
		}
	}
	return best, true
}

// WindowAlive reports whether a window still exists.
func WindowAlive(h uint64) bool { return isTrue(pIsWindow, uintptr(h)) }

type outputDesc struct { // DXGI_OUTPUT_DESC
	Name     [32]uint16
	Desktop  rect
	Attached int32
	Rotation uint32
	Monitor  uintptr
}

type adapterDesc struct { // DXGI_ADAPTER_DESC1
	Name                             [128]uint16
	Vendor, Device, SubSys, Revision uint32
	VideoMem, SystemMem, SharedMem   uintptr
	LUIDLow                          uint32
	LUIDHigh                         int32
	Flags                            uint32
}

type fileOp struct { // SHFILEOPSTRUCTW
	Wnd     uintptr
	Func    uint32
	From    *uint16
	To      *uint16
	Flags   uint16
	Aborted int32
	Map     uintptr
	Title   *uint16
}

type jobLimits struct { // JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	PerProcessTime, PerJobTime int64
	LimitFlags                 uint32
	MinWS, MaxWS               uintptr
	ActiveProcesses            uint32
	Affinity                   uintptr
	Priority, Scheduling       uint32
	IO                         [6]uint64
	ProcMem, JobMem            uintptr
	PeakProc, PeakJob          uintptr
}

type output struct {
	adapter, index int
	monitor        uintptr
	w, h           int
}

var iidFactory1 = guid{0x770aae78, 0xf26f, 0x4dba, [8]byte{0xa8, 0x29, 0x25, 0x3c, 0x83, 0xd1, 0xb3, 0x87}}

// eachAdapter walks graphics cards in DXGI order, the order FFmpeg uses.
func eachAdapter(fn func(i int, ad unsafe.Pointer)) {
	if pCreateDXGIFactory1.Find() != nil {
		return
	}
	var fac unsafe.Pointer
	if hr, _, _ := pCreateDXGIFactory1.Call(uintptr(unsafe.Pointer(&iidFactory1)), uintptr(unsafe.Pointer(&fac))); failed(hr) || fac == nil {
		return
	}
	defer release(&fac)
	for i := 0; i < 16; i++ {
		var ad unsafe.Pointer
		if failed(vcall(fac, 12, uintptr(i), uintptr(unsafe.Pointer(&ad)))) || ad == nil {
			return
		}
		fn(i, ad)
		release(&ad)
	}
}

func outputs() (out []output) {
	eachAdapter(func(i int, ad unsafe.Pointer) {
		for j := 0; j < 16; j++ {
			var o unsafe.Pointer
			if failed(vcall(ad, 7, uintptr(j), uintptr(unsafe.Pointer(&o)))) || o == nil {
				return
			}
			var d outputDesc
			if !failed(vcall(o, 7, uintptr(unsafe.Pointer(&d)))) {
				out = append(out, output{i, j, d.Monitor, int(d.Desktop.R - d.Desktop.L), int(d.Desktop.B - d.Desktop.T)})
			}
			release(&o)
		}
	})
	return
}

// PrimaryMonitor describes the first screen, for test recordings.
func PrimaryMonitor() Window {
	for _, o := range outputs() {
		return Window{MonAdapter: o.adapter, Monitor: o.index, MonW: o.w, MonH: o.h, W: o.w, H: o.h}
	}
	return Window{MonW: 1920, MonH: 1080, W: 1920, H: 1080}
}

// Adapters lists graphics cards.
func Adapters() (list []recorder.Adapter) {
	eachAdapter(func(i int, ad unsafe.Pointer) {
		var d adapterDesc
		if failed(vcall(ad, 10, uintptr(unsafe.Pointer(&d)))) || d.Flags&2 != 0 { // skip the software renderer
			return
		}
		list = append(list, recorder.Adapter{Index: i, Name: syscall.UTF16ToString(d.Name[:]), Vendor: d.Vendor})
	})
	return
}

var (
	folderVideos = guid{0x18989B1D, 0x99B5, 0x455B, [8]byte{0x84, 0x1C, 0xAB, 0x7C, 0x74, 0xE4, 0xDD, 0xFC}}
)

// VideosDir is the player's Videos folder, wherever they have moved it.
func VideosDir() string {
	var p unsafe.Pointer
	if hr, _, _ := pSHGetKnownFolderPath.Call(uintptr(unsafe.Pointer(&folderVideos)), 0, 0, uintptr(unsafe.Pointer(&p))); !failed(hr) && p != nil {
		s := goString(p)
		pCoTaskMemFree.Call(uintptr(p))
		if s != "" {
			return s
		}
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Videos")
}

// DataDir holds settings, logs and the FFmpeg tools.
func DataDir() string {
	if d := os.Getenv("LOCALAPPDATA"); d != "" {
		return filepath.Join(d, "HuntRecorder")
	}
	d, _ := os.UserConfigDir()
	return filepath.Join(d, "HuntRecorder")
}

// FreeSpace returns the bytes available to the player on a drive.
func FreeSpace(path string) (uint64, error) {
	var free uint64
	r, _, err := pGetDiskFreeSpaceExW.Call(uintptr(unsafe.Pointer(wstr(path))), uintptr(unsafe.Pointer(&free)), 0, 0)
	if r == 0 {
		return 0, err
	}
	return free, nil
}

// FirstInstance is false when the app is already running.
func FirstInstance() bool {
	const alreadyExists = syscall.Errno(183)
	h, _, err := pCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(wstr("Local\\HuntRecorderSingleInstance"))))
	if err == alreadyExists {
		// Let go of it, or a copy that is only showing a message would keep the
		// next one from starting after the first has quit.
		syscall.CloseHandle(syscall.Handle(h))
		return false
	}
	return true
}

// YieldForeground lets the copy that is already running bring its window to the
// front. Windows only allows that to the program the player just started.
func YieldForeground() { pAllowSetForeground.Call(0xFFFFFFFF) }

func browser() (string, bool) {
	var roots []string
	for _, e := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
		if d := os.Getenv(e); d != "" {
			roots = append(roots, d)
		}
	}
	for _, rel := range []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`} {
		for _, r := range roots {
			p := filepath.Join(r, rel)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p, true
			}
		}
	}
	return "", false
}

// uiProfile is the folder in which the browser keeps the data of the app's own
// window. The player's browser uses another one.
var uiProfile struct {
	sync.Mutex
	dir string
}

// uiBrowser is the browser process that runs with the app's own folder, or 0.
// Chrome and Edge keep a hidden window for each folder in use, which has the
// folder as its name.
func uiBrowser() (pid uint32) {
	uiProfile.Lock()
	dir := uiProfile.dir
	uiProfile.Unlock()
	if dir == "" {
		dir = filepath.Join(DataDir(), "window")
	}
	messageOnly := ^uintptr(2) // HWND_MESSAGE, -3
	h, _, _ := pFindWindowExW.Call(messageOnly, 0, uintptr(unsafe.Pointer(wstr("Chrome_MessageWindow"))), uintptr(unsafe.Pointer(wstr(dir))))
	if h != 0 {
		pGetWindowThreadProcessID.Call(h, uintptr(unsafe.Pointer(&pid)))
	}
	return
}

// uiWindow finds the app's own window if it is open. The title alone does not
// tell: a page in the player's browser may be called Hunt Recorder as well.
func uiWindow() (found uintptr) {
	own := uiBrowser()
	enumWindows(func(h uintptr) bool {
		if !isTrue(pIsWindowVisible, h) {
			return true
		}
		var cls, txt [256]uint16
		pGetClassNameW.Call(h, uintptr(unsafe.Pointer(&cls[0])), 256)
		if !strings.HasPrefix(syscall.UTF16ToString(cls[:]), "Chrome_WidgetWin") {
			return true
		}
		pGetWindowTextW.Call(h, uintptr(unsafe.Pointer(&txt[0])), 256)
		title := syscall.UTF16ToString(txt[:])
		if own != 0 {
			var pid uint32
			pGetWindowThreadProcessID.Call(h, uintptr(unsafe.Pointer(&pid)))
			if pid != own || !strings.HasPrefix(title, "Hunt Recorder") {
				return true
			}
		} else if title != "Hunt Recorder" && title != "Hunt Recorder, recording" {
			return true // tabs have the name of the browser behind their title
		}
		found = h
		return false
	})
	return
}

// UIProcess is the program that shows the app's own window.
func UIProcess() (pid uint32) {
	if h := uiWindow(); h != 0 {
		pGetWindowThreadProcessID.Call(h, uintptr(unsafe.Pointer(&pid)))
	}
	return
}

// UIWindow describes the app's own window, used for test recordings.
func UIWindow() Window {
	h := uiWindow()
	if h == 0 {
		return Window{}
	}
	var rc rect
	pGetClientRect.Call(h, uintptr(unsafe.Pointer(&rc)))
	return Window{Handle: uint64(h), W: int(rc.R - rc.L), H: int(rc.B - rc.T)}
}

// OpenUI shows the app window, or brings it forward if it is already open.
func OpenUI(url, profile string) error {
	uiProfile.Lock()
	uiProfile.dir = profile
	uiProfile.Unlock()
	return ui.open(time.Now(), uiWindow, func(h uintptr) {
		if isTrue(pIsIconic, h) {
			pShowWindow.Call(h, 9) // restore
		}
		pSetForegroundWindow.Call(h)
	}, func() error {
		err := launchUI(url, profile)
		if err == nil {
			go ui.again(uiWindow, func() { launchUI(url, profile) })
		}
		return err
	})
}

var ui opener

// CloseUI closes the app's own window and waits for it and its browser to go. A
// browser that is still on its way out would swallow the next window.
func CloseUI() {
	for i := 0; i < 50; i++ {
		h := uiWindow()
		if h == 0 && uiBrowser() == 0 {
			return
		}
		if i == 0 && h != 0 {
			pPostMessageW.Call(h, 0x0010, 0, 0) // WM_CLOSE
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func launchUI(url, profile string) error {
	if b, ok := browser(); ok {
		cmd := exec.Command(b, "--app="+url, "--user-data-dir="+profile, "--window-size=1320,880",
			"--no-first-run", "--no-default-browser-check", "--disable-sync", "--disable-background-mode",
			"--disable-features=Translate,msEdgeSidebarV2,msHubApps", "--autoplay-policy=no-user-gesture-required")
		if err := cmd.Start(); err == nil {
			go cmd.Wait()
			return nil
		}
	}
	return shellOpen(url)
}

func shellOpen(target string) error {
	if r, _, _ := pShellExecuteW.Call(0, uintptr(unsafe.Pointer(wstr("open"))), uintptr(unsafe.Pointer(wstr(target))), 0, 0, 1); r <= 32 {
		return fmt.Errorf("Windows could not open %s (code %d)", target, r)
	}
	return nil
}

// Alert shows a plain message box, for problems before the window can open.
func Alert(title, text string) {
	title, text = i18n.T(title), i18n.T(text)
	user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(wstr(text))), uintptr(unsafe.Pointer(wstr(title))), 0x30)
}

// OpenFolder shows a folder in Explorer.
//
// The backslash at the end keeps Windows from starting a program that has the
// folder's name and lies next to it.
func OpenFolder(dir string) error { return shellOpen(strings.TrimRight(dir, `\/`) + `\`) }

// OpenLink shows a web page in the player's browser.
func OpenLink(url string) error { return shellOpen(url) }

// Reveal shows a file selected in Explorer.
func Reveal(path string) error {
	if strings.Contains(path, `"`) { // no real file has one, and it would end the name early
		return errors.New("this is not the name of a file")
	}
	cmd := exec.Command(filepath.Join(winlib.Windows(), "explorer.exe"))
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer.exe /select,"` + path + `"`}
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait() // Explorer reports failure even when it worked
	return nil
}

// Recycle moves a file or folder to the Recycle Bin.
func Recycle(path string) error {
	from, err := syscall.UTF16FromString(path)
	if err != nil {
		return err
	}
	from = append(from, 0) // the list ends with a second zero
	op := fileOp{Func: 3, From: &from[0]}
	// Undoable, quiet, but warn if something is too big for the Recycle Bin.
	op.Flags = 0x40 | 0x10 | 0x4 | 0x400 | 0x4000
	r, _, _ := pSHFileOperationW.Call(uintptr(unsafe.Pointer(&op)))
	runtime.KeepAlive(from)
	if r != 0 {
		return fmt.Errorf("Windows could not move it to the Recycle Bin (code %d)", r)
	}
	if op.Aborted != 0 {
		return errors.New("cancelled")
	}
	return nil
}

var job = sync.OnceValue(func() uintptr {
	h, _, _ := pCreateJobObjectW.Call(0, 0)
	if h == 0 {
		return 0
	}
	var info jobLimits
	info.LimitFlags = 0x2000 // end children when the app ends
	const extendedLimit = 9
	if r, _, _ := pSetInformationJobObject.Call(h, extendedLimit, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info)); r == 0 {
		return 0
	}
	return h
})

func containProcess(cmd *exec.Cmd) {
	j := job()
	if j == 0 || cmd.Process == nil {
		return
	}
	const setQuotaTerminate = 0x0100 | 0x0001
	h, err := syscall.OpenProcess(setQuotaTerminate, false, uint32(cmd.Process.Pid))
	if err != nil {
		return
	}
	defer syscall.CloseHandle(h)
	pAssignProcessToJobObject.Call(j, uintptr(h))
}

var (
	clsidFileOpenDialog = guid{0xDC1C5A9C, 0xE88A, 0x4DDE, [8]byte{0xA5, 0xA1, 0x60, 0xF8, 0x2A, 0x20, 0xAE, 0xF7}}
	iidIFileOpenDialog  = guid{0xD57C7288, 0xD4AD, 0x4768, [8]byte{0xBE, 0x02, 0x9D, 0x96, 0x95, 0x32, 0xD9, 0x60}}
)

// PickPath shows a Windows open dialog. An empty result means cancelled.
func PickPath(kind FileKind, title string) (string, error) {
	type res struct {
		path string
		err  error
	}
	ch := make(chan res, 1)
	go func() { // dialogs need a thread of their own
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		p, err := pickPath(kind, title)
		ch <- res{p, err}
	}()
	r := <-ch
	return r.path, r.err
}

func pickPath(kind FileKind, title string) (string, error) {
	pCoInitializeEx.Call(0, 2) // single-threaded apartment
	defer pCoUninitialize.Call()
	var dlg unsafe.Pointer
	if hr, _, _ := pCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidFileOpenDialog)), 0, 1,
		uintptr(unsafe.Pointer(&iidIFileOpenDialog)), uintptr(unsafe.Pointer(&dlg))); failed(hr) || dlg == nil {
		return "", fmt.Errorf("the file dialog could not be opened (0x%08X)", uint32(hr))
	}
	defer release(&dlg)
	var opts uint32
	vcall(dlg, 10, uintptr(unsafe.Pointer(&opts)))
	opts |= 0x40 // real files only
	if kind == PickFolder {
		opts |= 0x20
	}
	vcall(dlg, 9, uintptr(opts))
	t := wstr(title)
	vcall(dlg, 17, uintptr(unsafe.Pointer(t)))
	if kind != PickFolder {
		name, spec := wstr("Videos"), wstr("*.mp4;*.mkv;*.mov;*.webm;*.avi;*.ts;*.flv")
		if kind == PickProgram {
			name, spec = wstr("Programs"), wstr("*.exe")
		}
		if kind == PickBackup {
			name, spec = wstr("Hunt Recorder backup"), wstr("*.zip")
		}
		types := [1]struct{ name, spec *uint16 }{{name, spec}}
		vcall(dlg, 4, 1, uintptr(unsafe.Pointer(&types)))
		runtime.KeepAlive(name)
		runtime.KeepAlive(spec)
	}
	if hr := vcall(dlg, 3, uiWindow()); failed(hr) {
		return "", nil // cancelled
	}
	var item, name unsafe.Pointer
	if hr := vcall(dlg, 20, uintptr(unsafe.Pointer(&item))); failed(hr) || item == nil {
		return "", nil
	}
	defer release(&item)
	const fileSystemPath = 0x80058000
	if failed(vcall(item, 5, fileSystemPath, uintptr(unsafe.Pointer(&name)))) || name == nil {
		return "", errors.New("that item is not a file on this PC")
	}
	defer pCoTaskMemFree.Call(uintptr(name))
	return goString(name), nil
}

// Compile-time checks that these structures have the size Windows expects.
// A mismatch makes one of the array lengths negative and stops the build.
var (
	_ [976 - unsafe.Sizeof(notifyIconData{})]byte
	_ [unsafe.Sizeof(notifyIconData{}) - 976]byte
	_ [80 - unsafe.Sizeof(wndClassEx{})]byte
	_ [unsafe.Sizeof(wndClassEx{}) - 80]byte
	_ [48 - unsafe.Sizeof(message{})]byte
	_ [unsafe.Sizeof(message{}) - 48]byte
	_ [96 - unsafe.Sizeof(outputDesc{})]byte
	_ [unsafe.Sizeof(outputDesc{}) - 96]byte
	_ [312 - unsafe.Sizeof(adapterDesc{})]byte
	_ [unsafe.Sizeof(adapterDesc{}) - 312]byte
	_ [56 - unsafe.Sizeof(fileOp{})]byte
	_ [unsafe.Sizeof(fileOp{}) - 56]byte
	_ [144 - unsafe.Sizeof(jobLimits{})]byte
	_ [unsafe.Sizeof(jobLimits{}) - 144]byte
)
