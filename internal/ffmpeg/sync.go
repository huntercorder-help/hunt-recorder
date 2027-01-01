package ffmpeg

import (
	"context"
	"encoding/binary"
	"io"
	"math"
	"slices"
	"time"
)

// TestSync measures the recorded test bar and tone, never gameplay. Both
// decodes retain file timestamps, including silence before the first flash.
// A positive result means sound came first. Missing or ambiguous cues must
// not be reported as a successful sync check.
func (t *Tools) TestSync(ctx context.Context, path string) *int {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	const w, h = 320, 180
	cmd := t.Command(ctx, true, "-v", "error", "-nostdin", "-copyts", "-i", path,
		"-an", "-vf", "fps=60:start_time=0,scale=320:180:flags=fast_bilinear,format=rgb24",
		"-frames:v", "1200", "-f", "rawvideo", "-")
	rd, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return nil
	}
	frame := make([]byte, w*h*3)
	var flashes []int
	on := false
	for n := 0; ; n++ {
		if _, err := io.ReadFull(rd, frame); err != nil {
			break
		}
		lit := testBar(frame, w)
		// fps may extend an already lit first frame back to file zero.
		if n > 0 && lit && !on {
			flashes = append(flashes, (n*1000+30)/60)
		}
		on = lit
	}
	if cmd.Wait() != nil || len(flashes) < 3 {
		return nil
	}

	pcm, err := t.Command(ctx, true, "-v", "error", "-nostdin", "-copyts", "-i", path,
		"-vn", "-ac", "1", "-af", "aresample=8000:first_pts=0", "-t", "20", "-f", "s16le", "-").Output()
	if err != nil {
		return nil
	}
	return cueOffset(flashes, testBeeps(pcm))
}

// Look for a horizontal run of the test bar's turquoise, allowing for
// capture scaling and the encoder's colour conversion.
func testBar(rgb []byte, width int) bool {
	for len(rgb) >= width*3 {
		row := rgb[:width*3]
		rgb = rgb[width*3:]
		run := 0
		for len(row) > 0 {
			if row[0] < 100 && row[1] > 165 && row[2] > 140 && row[2] < 240 {
				run++
				if run >= 18 {
					return true
				}
			} else {
				run = 0
			}
			row = row[3:]
		}
	}
	return false
}

// Test for the 660 Hz tone in 10 ms blocks. A loud unrelated sound alone
// cannot trigger it. Require three consecutive blocks to count a beep.
func testBeeps(pcm []byte) []int {
	var beeps []int
	const block = 80
	coef := 2 * math.Cos(2*math.Pi*660/8000)
	run := 0
	for i := 0; len(pcm) >= block*2; i++ {
		var x, y, energy float64
		for j := 0; j < block; j++ {
			v := float64(int16(binary.LittleEndian.Uint16(pcm)))
			pcm = pcm[2:]
			x, y = v+coef*x-y, x
			energy += v * v
		}
		if energy > block*30*30 && 2*(x*x+y*y-coef*x*y) > 0.55*block*energy {
			run++
			if run == 3 {
				beeps = append(beeps, (i-2)*10)
			}
		} else {
			run = 0
		}
	}
	return beeps
}

// The test cues are 1.25 s apart. Match independent pairs within half a
// period, rejecting inconsistent timing rather than suggesting an offset.
func cueOffset(flashes, beeps []int) *int {
	var deltas []int
	last := -1
	for _, flash := range flashes {
		i, _ := slices.BinarySearch(beeps, flash)
		if i > 0 && (i == len(beeps) || flash-beeps[i-1] <= beeps[i]-flash) {
			i--
		}
		if i == len(beeps) || i == last || math.Abs(float64(flash-beeps[i])) > 550 {
			continue
		}
		if last >= 0 && math.Abs(float64(beeps[i]-beeps[last]-1250)) > 50 {
			return nil
		}
		last = i
		deltas = append(deltas, flash-beeps[i])
	}
	slices.Sort(deltas)
	if len(deltas) < 3 || deltas[len(deltas)-1]-deltas[0] > 80 {
		return nil
	}
	median := int(math.Round(float64(deltas[len(deltas)/2])/10)) * 10
	return &median
}
