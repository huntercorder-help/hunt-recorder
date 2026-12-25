package recorder

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"huntrecorder/internal/audio"
	"huntrecorder/internal/ffmpeg"
)

// Recording is one running capture.
type Recording struct {
	File     string
	Began    time.Time // wall clock at time zero of the file
	Pipeline Pipeline
	Width    int
	Height   int

	clock  audio.Clock
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	tail   *ffmpeg.Tail
	cancel context.CancelFunc
	done   chan struct{}
	exit   error

	frames  atomic.Int64
	bytes   atomic.Int64
	outUs   atomic.Int64
	lastPic atomic.Int64 // unix ms of the last time the frame count moved

	mu     sync.Mutex
	warn   []string
	tracks []*audio.Track
	stop   sync.Once
}

// Config is everything needed to start.
type Config struct {
	Tools    *ffmpeg.Tools
	Pipeline Pipeline
	Target   Target
	Options  Options
	Sources  []audio.Source
	Gains    []float64
	File     string
	Log      func(string)
}

// ErrNoPicture means FFmpeg ran but no frames arrived.
var ErrNoPicture = errors.New("no picture arrived from the game")

// Start launches a capture and returns once pictures are being written.
func Start(ctx context.Context, c Config) (*Recording, error) {
	if c.Log == nil {
		c.Log = func(string) {}
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	defer ln.Close()

	run, cancel := context.WithCancel(context.Background())
	r := &Recording{File: c.File, Pipeline: c.Pipeline, cancel: cancel, done: make(chan struct{}), tail: &ffmpeg.Tail{}}
	r.clock = audio.Stamp()
	r.Began = r.clock.Start

	// Sound starts first so that nothing is missing when the picture begins.
	for i, s := range c.Sources {
		t := audio.NewTrack(20 * time.Second)
		if i < len(c.Gains) && c.Gains[i] > 0 {
			t.Gain = c.Gains[i]
		}
		r.tracks = append(r.tracks, t)
		go func() {
			if err := s.Capture(run, t, r.clock); err != nil && run.Err() == nil {
				r.addWarning(fmt.Sprintf("%s: %v", s.Name(), err))
				c.Log(fmt.Sprintf("sound source %s stopped: %v", s.Name(), err))
			}
		}()
	}

	args, w, h := Args(c.Pipeline, c.Target, c.Options, c.Tools.Filters, "tcp://"+ln.Addr().String(), r.clock.Unix(), c.File)
	r.Width, r.Height = w, h
	r.cmd = exec.Command(c.Tools.FFmpeg, args...)
	ffmpeg.Prepare(r.cmd, false)
	r.stdin, _ = r.cmd.StdinPipe()
	stdout, _ := r.cmd.StdoutPipe()
	stderr, _ := r.cmd.StderrPipe()
	c.Log("starting " + c.Pipeline.String() + ": " + strings.Join(r.cmd.Args, " "))
	if err := r.cmd.Start(); err != nil {
		cancel()
		return nil, err
	}
	Contain(r.cmd)

	var pipes sync.WaitGroup
	pipes.Add(2)
	go func() { defer pipes.Done(); r.tail.Scan(stderr, nil) }()
	go func() { defer pipes.Done(); r.readProgress(stdout) }()
	go func() {
		pipes.Wait()
		r.exit = r.cmd.Wait()
		cancel()
		close(r.done)
	}()
	go r.feed(run, ln)

	// Healthy means pictures are flowing.
	deadline := time.After(12 * time.Second)
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-r.done:
			os.Remove(c.File)
			return nil, fmt.Errorf("%s: %s", c.Pipeline, r.reason())
		case <-deadline:
			r.kill()
			os.Remove(c.File)
			return nil, fmt.Errorf("%s: %w", c.Pipeline, ErrNoPicture)
		case <-ctx.Done():
			r.kill()
			os.Remove(c.File)
			return nil, ctx.Err()
		case <-tick.C:
			if r.frames.Load() >= 3 {
				return r, nil
			}
		}
	}
}

// feed streams the mixed sound to FFmpeg over a local connection.
func (r *Recording) feed(ctx context.Context, ln net.Listener) {
	type deadliner interface{ SetDeadline(time.Time) error }
	ln.(deadliner).SetDeadline(time.Now().Add(15 * time.Second))
	conn, err := ln.Accept()
	if err != nil {
		if ctx.Err() == nil {
			r.addWarning("sound could not be connected")
		}
		return
	}
	defer conn.Close()
	tl := &audio.Timeline{Tracks: r.tracks, Now: r.clock.Since, Latency: 160 * time.Millisecond}
	tl.Run(ctx, conn)
}

func (r *Recording) readProgress(rd io.Reader) {
	sc := bufio.NewScanner(rd)
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), "=")
		if !ok {
			continue
		}
		n, _ := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		switch k {
		case "frame":
			if r.frames.Swap(n) != n {
				r.lastPic.Store(time.Now().UnixMilli())
			}
		case "total_size":
			r.bytes.Store(n)
		case "out_time_us":
			if n > 0 {
				r.outUs.Store(n)
			}
		}
	}
	io.Copy(io.Discard, rd)
}

func (r *Recording) reason() string {
	// The last few lines carry the actual cause; earlier ones are stream info.
	var keep []string
	for _, l := range strings.Split(r.tail.String(), "\n") {
		low := strings.ToLower(l)
		if strings.Contains(low, "error") || strings.Contains(low, "fail") || strings.Contains(low, "not ") ||
			strings.Contains(low, "invalid") || strings.Contains(low, "unable") || strings.Contains(low, "cannot") {
			keep = append(keep, l)
		}
	}
	if len(keep) > 3 {
		keep = keep[:3]
	}
	if len(keep) == 0 {
		return fmt.Sprintf("FFmpeg stopped (%v)", r.exit)
	}
	return strings.Join(keep, " / ")
}

// Log returns FFmpeg's last messages.
func (r *Recording) Log() string { return r.tail.String() }

// Done is closed when FFmpeg has exited.
func (r *Recording) Done() <-chan struct{} { return r.done }

// Elapsed is the current length of the recording.
func (r *Recording) Elapsed() time.Duration { return r.clock.Since() }

// Stats reports progress for the status display.
func (r *Recording) Stats() (frames, bytes int64, stalled time.Duration) {
	last := r.lastPic.Load()
	if last > 0 {
		stalled = time.Since(time.UnixMilli(last))
	}
	return r.frames.Load(), r.bytes.Load(), stalled
}

// Levels returns the current loudness of each sound source.
func (r *Recording) Levels() []float64 {
	out := make([]float64, len(r.tracks))
	for i, t := range r.tracks {
		out[i] = t.Peak()
	}
	return out
}

func (r *Recording) addWarning(s string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.warn = append(r.warn, s)
}

// Warnings lists problems that did not stop the recording.
func (r *Recording) Warnings() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.warn...)
}

// Stop finishes the file properly and waits for it to be written.
func (r *Recording) Stop() {
	r.stop.Do(func() {
		if r.stdin != nil {
			io.WriteString(r.stdin, "q\n")
		}
		select {
		case <-r.done:
			return
		case <-time.After(20 * time.Second):
		}
		r.cancel() // closing the sound input also makes FFmpeg finish
		if r.stdin != nil {
			r.stdin.Close()
		}
		select {
		case <-r.done:
		case <-time.After(8 * time.Second):
			r.kill()
		}
	})
	<-r.done
}

func (r *Recording) kill() {
	if r.cmd.Process != nil {
		r.cmd.Process.Kill()
	}
	r.cancel()
	<-r.done
}

// Contain ties a child process to this one so that it cannot keep recording if
// the app is ended from Task Manager. The platform package fills it in.
var Contain = func(cmd *exec.Cmd) {}

// TestEncoders runs each candidate encoder on a blank picture and returns the
// ones that work on this PC, best first.
func TestEncoders(ctx context.Context, t *ffmpeg.Tools) []string {
	var ok []string
	for _, e := range EncoderNames {
		if !t.Encoders[e] {
			continue
		}
		c, cancel := context.WithTimeout(ctx, 20*time.Second)
		args := []string{"-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "color=c=gray:s=1280x720:r=60,format=nv12", "-frames:v", "20"}
		args = append(args, encoderArgs(Pipeline{Encoder: e}, 1280, 720, Options{FPS: 60, Quality: "balanced"})...)
		args = append(args, "-f", "null", "-")
		cmd := t.Command(c, false, args...)
		if cmd.Run() == nil {
			ok = append(ok, e)
		}
		cancel()
	}
	return ok
}
