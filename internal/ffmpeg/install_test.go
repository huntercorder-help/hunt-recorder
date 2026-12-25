package ffmpeg

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestInstall(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for n, b := range map[string]string{
		"ffmpeg-9.1-essentials_build/bin/ffmpeg.exe": "FF", "ffmpeg-9.1-essentials_build/bin/ffprobe.exe": "FP",
		"ffmpeg-9.1-essentials_build/bin/ffplay.exe": "no", "../../evil.exe": "no", "ffmpeg-9.1-essentials_build/README.txt": "x",
	} {
		w, _ := zw.Create(n)
		w.Write([]byte(b))
	}
	zw.Close()
	sum := sha256.Sum256(buf.Bytes())
	good := hex.EncodeToString(sum[:])
	reply := good
	hang := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".sha256") {
			w.Write([]byte(reply + "\n"))
			return
		}
		if hang { // half a file, then silence
			w.Header().Set("Content-Length", "99999")
			w.Write(buf.Bytes()[:20])
			w.(http.Flusher).Flush()
			<-r.Context().Done()
			return
		}
		w.Write(buf.Bytes())
	}))
	defer srv.Close()
	old := DownloadURL
	DownloadURL = srv.URL + "/ffmpeg.zip"
	defer func() { DownloadURL = old }()

	dir := filepath.Join(t.TempDir(), "bin")
	var last int64
	if err := Install(context.Background(), dir, func(d, _ int64) { last = d }); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "ffmpeg.exe")); string(b) != "FF" {
		t.Error("ffmpeg.exe not unpacked")
	}
	if last != int64(buf.Len()) {
		t.Errorf("progress ended at %d of %d", last, buf.Len())
	}
	left, _ := filepath.Glob(filepath.Join(dir, "*"))
	if len(left) != 2 {
		t.Errorf("left behind: %v", left)
	}

	reply = strings.Repeat("0", 64) // a damaged or tampered download
	dir2 := filepath.Join(t.TempDir(), "bin")
	if err := Install(context.Background(), dir2, nil); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Errorf("bad checksum accepted: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir2, "ffmpeg.exe")); err == nil {
		t.Error("unpacked a file that failed its check")
	}

	reply, hang, stallTime = good, true, 300*time.Millisecond
	defer func() { stallTime = 45 * time.Second }()
	dir3 := filepath.Join(t.TempDir(), "bin")
	if err := Install(context.Background(), dir3, nil); err == nil || !strings.Contains(err.Error(), "stopped") {
		t.Errorf("a stalled download should be given up: %v", err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir3, "*")); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}
