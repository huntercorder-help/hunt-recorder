// Package winlib finds the parts of Windows the app uses in the folders of
// Windows itself. Asked for by name only, a file that somebody put next to the
// program under the same name could be taken instead of the real one.
package winlib

import (
	"path/filepath"
	"sync"
	"syscall"
	"unsafe"
)

// folder asks Windows for one of its own folders.
func folder(fn string) string {
	b := make([]uint16, 1024)
	n, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc(fn).Call(uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	if n == 0 || n >= uintptr(len(b)) {
		return ""
	}
	return syscall.UTF16ToString(b)
}

// Windows is the Windows folder.
func Windows() string { return folder("GetSystemWindowsDirectoryW") }

// System is the full name of a file in Windows' system folder.
func System(name string) string { return filepath.Join(folder("GetSystemDirectoryW"), name) }

const searchSystem32 = 0x800 // LOAD_LIBRARY_SEARCH_SYSTEM32, also for what the library needs itself

var loadLibraryEx = syscall.NewLazyDLL("kernel32.dll").NewProc("LoadLibraryExW")

// Proc is a function of a library in the Windows system folder. The library is
// loaded when the function is first needed.
type Proc struct {
	lib, name string
	once      sync.Once
	module    uintptr
	addr      uintptr
	err       error
}

func New(lib, name string) *Proc { return &Proc{lib: lib, name: name} }

// Find loads the library and tells whether the function is there.
func (p *Proc) Find() error {
	p.once.Do(func() {
		n, err := syscall.UTF16PtrFromString(p.lib)
		if err != nil {
			p.err = err
			return
		}
		h, _, e := loadLibraryEx.Call(uintptr(unsafe.Pointer(n)), 0, searchSystem32)
		if h == 0 {
			p.err = e
			return
		}
		p.module = h
		p.addr, p.err = syscall.GetProcAddress(syscall.Handle(h), p.name)
	})
	return p.err
}

// Call calls the function. Like the one in package syscall, it panics if the
// function does not exist, so call Find first where that is possible.
//
//go:uintptrescapes
func (p *Proc) Call(a ...uintptr) (uintptr, uintptr, error) {
	if err := p.Find(); err != nil {
		panic("cannot use " + p.name + " of " + p.lib + ": " + err.Error())
	}
	r1, r2, e := syscall.SyscallN(p.addr, a...)
	return r1, r2, e
}
