package winlib

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"unsafe"
)

func pathOf(module uintptr) string {
	b := make([]uint16, 1024)
	syscall.NewLazyDLL("kernel32.dll").NewProc("GetModuleFileNameW").Call(module, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	return syscall.UTF16ToString(b)
}

// A library with the name of a Windows one lies next to the program. The app
// must take the one of Windows. The stand-in is a harmless copy of another.
func TestSystemLibrary(t *testing.T) {
	system := filepath.Join(os.Getenv("SystemRoot"), "System32")
	libs := []struct{ lib, name string }{{"dxgi.dll", "CreateDXGIFactory1"}, {"mmdevapi.dll", "ActivateAudioInterfaceAsync"}}
	switch os.Getenv("WINLIB_CHILD") {
	case "fixed":
		for _, l := range libs {
			p := New(l.lib, l.name)
			if err := p.Find(); err != nil {
				t.Fatalf("%s: %v", l.lib, err)
			}
			t.Logf("LOADED %s", pathOf(p.module))
		}
		return
	case "by name":
		for _, l := range libs {
			d, err := syscall.LoadDLL(l.lib)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("LOADED %s", pathOf(uintptr(d.Handle)))
		}
		return
	}
	dir := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	put := func(from, to string) {
		b, err := os.ReadFile(from)
		if err == nil {
			err = os.WriteFile(to, b, 0o755)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	put(exe, filepath.Join(dir, "probe.exe"))
	for _, l := range libs {
		put(filepath.Join(system, "version.dll"), filepath.Join(dir, l.lib))
	}
	run := func(how string) []string {
		c := exec.Command(filepath.Join(dir, "probe.exe"), "-test.run=TestSystemLibrary", "-test.v")
		c.Env = append(os.Environ(), "WINLIB_CHILD="+how)
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", how, err, out)
		}
		var got []string
		for _, l := range strings.Split(string(out), "\n") {
			if _, p, ok := strings.Cut(l, "LOADED "); ok {
				got = append(got, strings.TrimSpace(p))
			}
		}
		return got
	}
	t.Logf("asked for by name only: %q", run("by name"))
	got := run("fixed")
	t.Logf("now: %q", got)
	if len(got) != len(libs) {
		t.Fatal("not all were loaded")
	}
	for i, p := range got {
		if !strings.EqualFold(p, filepath.Join(system, libs[i].lib)) {
			t.Errorf("%s came from %s", libs[i].lib, p)
		}
	}
}
