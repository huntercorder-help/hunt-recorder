package platform

import (
	"os"
	"strings"
	"syscall"
	"unsafe"
)

const (
	runKey     = `Software\Microsoft\Windows\CurrentVersion\Run`
	allowedKey = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`
)

// autoStartName is how Windows lists the app under Settings, Apps, Startup. The
// uninstaller removes it by this name.
var autoStartName = "Hunt Recorder"

var (
	advapi32            = syscall.NewLazyDLL("advapi32.dll")
	pRegSetKeyValueW    = advapi32.NewProc("RegSetKeyValueW")
	pRegDeleteKeyValueW = advapi32.NewProc("RegDeleteKeyValueW")
)

const errNotFound = syscall.Errno(2)

func autoStartCommand() (string, error) {
	exe, err := os.Executable()
	return `"` + exe + `" --background`, err
}

// AutoStart tells whether Windows opens this copy of the app after sign-in. It
// only looks. The player can also switch it off in Windows itself.
func AutoStart() AutoStartState {
	kind, b := readUser(runKey, autoStartName)
	if kind != syscall.REG_SZ || len(b) < 2 {
		return AutoStartOff
	}
	text := unsafe.Slice((*uint16)(unsafe.Pointer(&b[0])), len(b)/2)
	if want, err := autoStartCommand(); err != nil || !strings.EqualFold(syscall.UTF16ToString(text), want) {
		return AutoStartOff // left by a copy that was moved or deleted
	}
	if _, f := readUser(allowedKey, autoStartName); len(f) > 0 && f[0]&1 == 1 {
		return AutoStartBlocked
	}
	return AutoStartOn
}

// SetAutoStart is called only when the player uses the switch in Settings or resets them.
func SetAutoStart(on bool) error {
	key, name := uintptr(unsafe.Pointer(wstr(runKey))), uintptr(unsafe.Pointer(wstr(autoStartName)))
	if !on {
		if r, _, _ := pRegDeleteKeyValueW.Call(uintptr(syscall.HKEY_CURRENT_USER), key, name); r != 0 && syscall.Errno(r) != errNotFound {
			return syscall.Errno(r)
		}
		return nil
	}
	cmd, err := autoStartCommand()
	if err != nil {
		return err
	}
	w, err := syscall.UTF16FromString(cmd)
	if err != nil {
		return err
	}
	if r, _, _ := pRegSetKeyValueW.Call(uintptr(syscall.HKEY_CURRENT_USER), key, name, syscall.REG_SZ, uintptr(unsafe.Pointer(&w[0])), uintptr(len(w)*2)); r != 0 {
		return syscall.Errno(r)
	}
	return nil
}
