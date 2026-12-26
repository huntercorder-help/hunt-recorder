package platform

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
	"unsafe"
)

// The player has a page about Hunt Recorder open in their own browser. The app
// must neither take it for its own window nor close it.
func TestOwnWindow(t *testing.T) {
	if os.Getenv("WR_DESKTOP") == "" {
		t.Skip("opens windows")
	}
	b, ok := browser()
	if !ok {
		t.Skip("no browser")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := "Hunt Recorder"
		if r.URL.Path == "/other" {
			name = "Hunt Recorder 1.8.1 is out"
		}
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte("<!doctype html><title>" + name + "</title><p>test"))
	}))
	defer srv.Close()
	until := func(what string, ok func() bool) {
		t.Helper()
		for i := 0; i < 150; i++ {
			if ok() {
				return
			}
			time.Sleep(200 * time.Millisecond)
		}
		t.Fatal("never happened: " + what)
	}
	pages := func() (n int) {
		enumWindows(func(h uintptr) bool {
			var txt [256]uint16
			pGetWindowTextW.Call(h, uintptr(unsafe.Pointer(&txt[0])), 256)
			if isTrue(pIsWindowVisible, h) && len(txt) > 0 && txt[0] == 'H' && txt[14] == '1' {
				n++
			}
			return true
		})
		return
	}
	other := exec.Command(b, "--user-data-dir="+t.TempDir(), "--no-first-run", "--no-default-browser-check", "--new-window", srv.URL+"/other")
	if err := other.Start(); err != nil {
		t.Fatal(err)
	}
	defer other.Process.Kill()
	until("the player's page is open", func() bool { return pages() == 1 })

	own := filepath.Join(t.TempDir(), "window")
	if h := uiWindow(); h != 0 {
		t.Fatal("the player's page was taken for the app's window")
	}
	for round := 1; round <= 2; round++ { // the second time as after an update
		ui = opener{}
		if err := OpenUI(srv.URL, own); err != nil {
			t.Fatal(err)
		}
		until("the app's window is open", func() bool { return uiWindow() != 0 })
		if uiBrowser() == 0 {
			t.Error("its browser was not recognised by the folder")
		}
		if err := OpenUI(srv.URL, own); err != nil {
			t.Fatal(err)
		}
		began := time.Now()
		CloseUI()
		if uiWindow() != 0 || uiBrowser() != 0 {
			t.Errorf("round %d: still there after %v", round, time.Since(began))
		}
		if pages() != 1 {
			t.Fatal("the player's page was closed")
		}
		t.Logf("round %d: closed in %v", round, time.Since(began))
	}
}
