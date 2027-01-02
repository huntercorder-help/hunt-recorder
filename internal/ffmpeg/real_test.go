package ffmpeg

import (
	"context"
	"os"
	"testing"
	"time"
)

// Downloads the FFmpeg that players get into WR_FFMPEG_DIR.
func TestDownloadForReal(t *testing.T) {
	dir := os.Getenv("WR_FFMPEG_DIR")
	if dir == "" {
		t.Skip("WR_FFMPEG_DIR not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if err := Install(ctx, dir, func(done, total int64) {}); err != nil {
		t.Fatal(err)
	}
	tools, err := Find(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%s %s, gfxcapture %v", tools.FFmpeg, tools.Version, tools.Filters["gfxcapture"])
}
