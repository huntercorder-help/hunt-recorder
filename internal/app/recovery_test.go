package app

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"huntrecorder/internal/analyze"
	"huntrecorder/internal/ffmpeg"
	"huntrecorder/internal/library"
)

func recoveryFixture(t *testing.T) (*App, *library.Session) {
	t.Helper()
	bin, e := exec.LookPath("ffmpeg")
	probe, f := exec.LookPath("ffprobe")
	if e != nil || f != nil {
		t.Skip("requires FFmpeg and ffprobe")
	}
	a := testApp(t, t.TempDir(), nil)
	a.tools = &ffmpeg.Tools{FFmpeg: bin, FFprobe: probe}
	s, err := a.store.New("wilds", "Wilds", "recorded", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	s.File = "recording.mkv"
	return a, s
}

func TestRecoveryShortAndUnindexed(t *testing.T) {
	for _, live := range []bool{false, true} {
		a, s := recoveryFixture(t)
		args := []string{"-v", "error", "-f", "lavfi", "-i", "color=s=64x64:r=15:d=2", "-f", "lavfi", "-i", "anullsrc=d=2", "-c:v", "mpeg4", "-c:a", "aac"}
		if live {
			args = append(args, "-live", "1")
		}
		if out, e := exec.Command(a.tools.FFmpeg, append(args, s.Video())...).CombinedOutput(); e != nil {
			t.Fatalf("%s %v", out, e)
		}
		m, e := a.tools.Inspect(a.ctx, s.Video())
		if e != nil || live != (m.Duration == 0) {
			t.Fatalf("unexpected fixture %+v %v", m, e)
		}
		a.finish(s.ID, true, false)
		got, ok := a.store.Get(s.ID)
		want := recoveryInterrupted
		if live {
			want = recoveryRepaired
		}
		if !ok || got.State != library.StateReady || got.Recovery != want || got.Duration < 1.9 || got.Audio != "track" || !there(s.Video()) {
			t.Fatalf("lost short recording: %+v", got)
		}
		if !live {
			if err := os.Rename(s.Video(), filepath.Join(s.Dir, "recording.fixed.mkv")); err != nil {
				t.Fatal(err)
			}
			if _, status, err := recoverMedia(a.ctx, a.tools, s); err != nil || status != recoveryRepaired || !there(s.Video()) {
				t.Fatalf("legacy repair: %s %v", status, err)
			}
		}
	}
}

func TestRecoveryBadFile(t *testing.T) {
	a, s := recoveryFixture(t)
	data := []byte("partial header")
	if err := os.WriteFile(s.Video(), data, 0600); err != nil {
		t.Fatal(err)
	}
	a.finish(s.ID, true, false)
	got, ok := a.store.Get(s.ID)
	if !ok || got.State != library.StateFailed || got.Recovery != recoveryPending {
		t.Fatalf("no retry: %+v", got)
	}
	if err := a.analyse(a.ctx, &job{id: s.ID}); err == nil {
		t.Fatal("bad file reported success")
	}
	if b, e := os.ReadFile(s.Video()); e != nil || !bytes.Equal(data, b) {
		t.Fatal("original lost")
	}
	if files, _ := filepath.Glob(filepath.Join(s.Dir, ".repair-*")); len(files) > 0 {
		t.Fatal("temporary copies left behind")
	}
	for _, change := range []func(*library.Session){func(x *library.Session) { x.Source = "imported" }, func(x *library.Session) { x.File = "../recording.mkv" }, func(x *library.Session) { x.VideoGone = true }} {
		x := *s
		change(&x)
		if _, _, e := recoverMedia(context.Background(), nil, &x); e == nil {
			t.Fatal("unexpected repair target")
		}
	}
}

func TestRecordingReserveAndReviewRetention(t *testing.T) {
	dir := t.TempDir()
	if checkSpace(dir, 0) != nil || checkSpace(dir, 1<<30) == nil || checkSpace(filepath.Join(dir, "gone"), 0) == nil {
		t.Fatal("storage guard")
	}
	a := testApp(t, dir, nil)
	a.set.KeepDays = 1
	a.tools = &ffmpeg.Tools{}
	for i, outcome := range []string{analyze.NeedsReview, analyze.Unfinished} {
		s, e := a.store.New("wilds", "Wilds", "recorded", time.Now().Add(time.Duration(-48-i)*time.Hour))
		if e != nil {
			t.Fatal(e)
		}
		path := put(t, filepath.Join(s.Dir, "recording.mkv"))
		_, e = a.store.Update(s.ID, func(x *library.Session) error {
			x.File = "recording.mkv"
			x.State = library.StateReady
			x.Hunts = []library.Hunt{{Outcome: outcome}}
			return nil
		})
		if e != nil {
			t.Fatal(e)
		}
		a.tidy()
		if !there(path) {
			t.Fatal("tidied unresolved footage")
		}
	}
}
