package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"huntrecorder/internal/analyze"
	"huntrecorder/internal/ffmpeg"
	"huntrecorder/internal/library"
	"huntrecorder/internal/platform"
)

const (
	recoveryPending     = "pending"
	recoveryRepaired    = "repaired"
	recoveryInterrupted = "interrupted"
)

// Use the same reserve as the running recorder. Recheck on each automatic
// retry, so making space doesn't require restarting the game.
func checkSpace(folder string, minGB int) error {
	free, err := platform.FreeSpace(folder)
	if err != nil {
		return errors.New("The recording drive is unavailable. Check the folder in Settings.")
	}
	if free>>30 < uint64(max(minGB, 0)) {
		return fmt.Errorf("Less than %d GB is free on the recording drive. Free some space or change the folder in Settings.", minGB)
	}
	return nil
}

// A usable index needs no rewrite. When a recording lost its index, remux
// alongside the original, check the result, then replace in a single rename.
// Never open an imported file or a caller-selected path for replacement.
func recoverMedia(ctx context.Context, t *ffmpeg.Tools, s *library.Session) (ffmpeg.Media, string, error) {
	var zero ffmpeg.Media
	if s.Source != "recorded" || s.File != "recording.mkv" || s.VideoGone {
		return zero, recoveryPending, errors.New("This video cannot be repaired automatically.")
	}
	video := s.Video()
	info, err := os.Lstat(video)
	if errors.Is(err, os.ErrNotExist) {
		// Earlier releases could stop between removing the old file and
		// installing the new one. Rescue that copy only if it is playable.
		fixed := filepath.Join(s.Dir, "recording.fixed.mkv")
		if f, e := os.Lstat(fixed); e == nil && f.Mode().IsRegular() {
			if m, e := t.Inspect(ctx, fixed); e == nil && m.Duration > 0 && ctx.Err() == nil {
				if e = os.Rename(fixed, video); e != nil {
					return zero, recoveryPending, e
				}
				return m, recoveryRepaired, nil
			}
		}
	}
	if err != nil {
		return zero, recoveryPending, err
	}
	if !info.Mode().IsRegular() {
		return zero, recoveryPending, errors.New("The recording is not a regular file.")
	}
	original, probeErr := t.Inspect(ctx, video)
	if probeErr == nil && original.Duration > 0 {
		return original, recoveryInterrupted, nil
	}
	if err := ctx.Err(); err != nil {
		return zero, recoveryPending, err
	}
	if free, e := platform.FreeSpace(s.Dir); e == nil && free <= uint64(info.Size()) {
		return zero, recoveryPending, errors.New("Free enough space for a temporary copy, then retry recovery.")
	}
	f, err := os.CreateTemp(s.Dir, ".repair-*.mkv")
	if err != nil {
		return zero, recoveryPending, err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err := f.Close(); err != nil {
		return zero, recoveryPending, err
	}
	cmd := t.Command(ctx, true, "-nostdin", "-hide_banner", "-loglevel", "error", "-xerror", "-y", "-i", video, "-map", "0", "-c", "copy", "-f", "matroska", tmp)
	if out, err := cmd.CombinedOutput(); err != nil {
		return zero, recoveryPending, fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	m, err := t.Inspect(ctx, tmp)
	if err != nil {
		return zero, recoveryPending, err
	}
	if m.Duration <= 0 || m.Size <= 0 || original.HasAudio && !m.HasAudio || original.Width > 0 && (m.Width != original.Width || m.Height != original.Height) {
		return zero, recoveryPending, errors.New("The repaired copy could not be verified.")
	}
	if err := ctx.Err(); err != nil {
		return zero, recoveryPending, err
	}
	if err := os.Rename(tmp, video); err != nil {
		return zero, recoveryPending, err
	}
	return m, recoveryRepaired, nil
}

// Keep unreviewed footage available even when timed cleanup is enabled.
func pendingReview(s *library.Session) bool {
	for _, h := range s.Hunts {
		if h.Outcome == analyze.Unfinished || h.Outcome == analyze.NeedsReview {
			return true
		}
	}
	return false
}
