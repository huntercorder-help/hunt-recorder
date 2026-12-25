package app

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func pack(names map[string]string) ([]byte, string) {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for n, c := range names {
		w, _ := z.Create(n)
		w.Write([]byte(c))
	}
	z.Close()
	h := sha256.Sum256(b.Bytes())
	return b.Bytes(), hex.EncodeToString(h[:])
}

func TestUnpack(t *testing.T) {
	b, h := pack(map[string]string{"HuntRecorder/HuntRecorder.exe": "program", "HuntRecorder/LICENSES.txt": "terms", "HuntRecorder/source/LICENSES.txt": "other", "../evil.exe": "x"})
	f, err := unpack(b, int64(len(b)), h)
	if err != nil || string(f[programFile]) != "program" || string(f["LICENSES.txt"]) != "terms" || len(f) != 2 {
		t.Fatalf("%v %v", f, err)
	}
	if _, err := unpack(b, int64(len(b)), h[1:]+"0"); err == nil {
		t.Error("wrong checksum accepted")
	}
	if _, err := unpack(b[:len(b)-1], int64(len(b)), h); err == nil {
		t.Error("short download accepted")
	}
	b, h = pack(map[string]string{"HuntRecorder/HuntRecorder.exe": "program"})
	if _, err := unpack(b, int64(len(b)), h); err == nil {
		t.Error("package without licences accepted")
	}
}

func TestStageAndSwap(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses shell scripts as programs")
	}
	dir := t.TempDir()
	exe := filepath.Join(dir, "HuntRecorder.exe")
	os.WriteFile(exe, []byte("old"), 0o755)
	files := func(script string) map[string][]byte {
		return map[string][]byte{programFile: []byte("#!/bin/sh\n" + script), "LICENSES.txt": []byte("terms")}
	}
	for _, bad := range []string{"echo 1.0.0", "exit 1"} {
		if _, err := stage(context.Background(), exe, "9.0.0", files(bad)); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if l, _ := os.ReadDir(dir); len(l) != 1 {
		t.Errorf("a refused version left files behind: %v", l)
	}
	fresh, err := stage(context.Background(), exe, "9.0.0", files("echo 9.0.0"))
	if err != nil {
		t.Fatal(err)
	}
	if err := swap(exe, fresh); err != nil {
		t.Fatal(err)
	}
	now, _ := os.ReadFile(exe)
	old, _ := os.ReadFile(oldName(exe))
	if !bytes.Contains(now, []byte("9.0.0")) || string(old) != "old" {
		t.Errorf("%q %q", now, old)
	}
	if err := swap(exe, filepath.Join(dir, "missing.exe")); err == nil {
		t.Error("missing program accepted")
	}
	if b, _ := os.ReadFile(exe); !bytes.Equal(b, now) {
		t.Error("the working version was not put back")
	}
}

func TestPrivateProject(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script")
	}
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	defer func(a string, f func() string) { releaseAPI, findTool = a, f }(releaseAPI, findTool)
	releaseAPI = srv.URL + "/"
	gh := filepath.Join(t.TempDir(), "gh")
	findTool = func() string { return gh }
	run := func(script string) Update {
		os.WriteFile(gh, []byte("#!/bin/sh\n"+script), 0o755)
		return lookUp(context.Background(), "me/hunt", false)
	}
	if u := run("echo 'To get started, please run:  gh auth login' >&2; exit 4"); u.Need != "login" {
		t.Errorf("not signed in: %+v", u)
	}
	if u := run("echo 'gh: Not Found (HTTP 404)' >&2; exit 1"); u.Need != "" || u.Error == "" {
		t.Errorf("no access: %+v", u)
	}
	u := run(`echo '{"tag_name":"v99.0.0","assets":[{"id":5,"name":"other.zip","size":1,"state":"uploaded","digest":"sha256:aa"}]}'`)
	if u.Version != "99.0.0" || u.file != 0 {
		t.Errorf("package still missing: %+v", u)
	}
	u = run(`echo '{"tag_name":"v99.0.0","assets":[{"id":7,"name":"HuntRecorder.zip","size":3,"state":"uploaded","digest":"sha256:ab"}]}'`)
	if u.file != 7 || u.size != 3 || u.hash != "ab" {
		t.Errorf("package not found: %+v", u)
	}
	findTool = func() string { return "" }
	if u := lookUp(context.Background(), "me/hunt", false); u.Need != "tool" {
		t.Errorf("no program: %+v", u)
	}
	if _, err := fetch(context.Background(), "x", "y", 1); !errors.Is(err, errNoTool) {
		t.Error(err)
	}
}
