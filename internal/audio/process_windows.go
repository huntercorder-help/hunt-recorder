//go:build windows

package audio

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"huntrecorder/internal/winlib"
)

// Recording one program's sound uses the Windows feature made for it ("process
// loopback", Windows 10 build 20348 and Windows 11). Windows is given the
// number of the program and does the rest; the program itself is not opened.

var (
	procActivateAudio     = winlib.New("mmdevapi.dll", "ActivateAudioInterfaceAsync")
	procCreateEvent       = modkernel32.NewProc("CreateEventW")
	iidIUnknown           = guid{0, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidIAgileObject       = guid{0x94EA2B94, 0xE9CC, 0x49E0, [8]byte{0xC0, 0xFF, 0xEE, 0x64, 0xCA, 0x8F, 0x5B, 0x90}}
	iidIActivateCompleted = guid{0x41D949AB, 0x9862, 0x444A, [8]byte{0x80, 0xF6, 0xC2, 0x61, 0x33, 0x4D, 0xA5, 0xEB}}
)

type activationParams struct { // AUDIOCLIENT_ACTIVATION_PARAMS
	Type, PID, Mode uint32
}

type blobVariant struct { // PROPVARIANT holding a block of bytes
	Type uint16
	_    [6]byte
	Size uint32
	_    uint32
	Data unsafe.Pointer
}

var (
	_ [12 - unsafe.Sizeof(activationParams{})]byte
	_ [unsafe.Sizeof(activationParams{}) - 12]byte
	_ [24 - unsafe.Sizeof(blobVariant{})]byte
	_ [unsafe.Sizeof(blobVariant{}) - 24]byte
)

// completion is the small object Windows calls when the sound stream is ready.
// Its first field must be the method table.
type completion struct {
	table *[4]uintptr
	ready chan struct{}
}

var (
	completions   sync.Map // unsafe.Pointer -> *completion; also keeps them alive
	completionFns = sync.OnceValue(func() *[4]uintptr {
		return &[4]uintptr{
			syscall.NewCallback(func(this unsafe.Pointer, iid *guid, out *unsafe.Pointer) uintptr {
				if *iid == iidIUnknown || *iid == iidIAgileObject || *iid == iidIActivateCompleted {
					*out = this
					return 0
				}
				*out = nil
				return 0x80004002 // no such interface
			}),
			// The object lives as long as the app, so nothing is counted.
			syscall.NewCallback(func(this unsafe.Pointer) uintptr { return 2 }),
			syscall.NewCallback(func(this unsafe.Pointer) uintptr { return 1 }),
			syscall.NewCallback(func(this, op unsafe.Pointer) uintptr {
				if c, ok := completions.Load(this); ok {
					select {
					case c.(*completion).ready <- struct{}{}:
					default:
					}
				}
				return 0
			}),
		}
	})
)

type gameOnly struct{ pid uint32 }

// GameOnly records the sound of one program and nothing else.
func GameOnly(pid uint32) Source { return gameOnly{pid} }

func (gameOnly) Name() string { return "the game's own sound" }

func (g gameOnly) Capture(ctx context.Context, t *Track, clock Clock) error {
	if g.pid == 0 {
		return errors.New("the program was not found")
	}
	if procActivateAudio.Find() != nil {
		return errors.New("this version of Windows cannot do it")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	procCoInitializeEx.Call(0, 0)
	defer procCoUninitialize.Call()
	started := false
	for ctx.Err() == nil {
		err := g.session(ctx, t, clock, &started)
		if err != nil && !started {
			return err
		}
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
		}
	}
	return nil
}

func (g gameOnly) activate(ctx context.Context) (client unsafe.Pointer, err error) {
	c := &completion{table: completionFns(), ready: make(chan struct{}, 1)}
	completions.Store(unsafe.Pointer(c), c)
	p := &activationParams{Type: 1, PID: g.pid, Mode: 0} // this program and its children
	const blob = 65
	v := &blobVariant{Type: blob, Size: uint32(unsafe.Sizeof(*p)), Data: unsafe.Pointer(p)}
	path, _ := syscall.UTF16PtrFromString(`VAD\Process_Loopback`)
	var op unsafe.Pointer
	hr, _, _ := procActivateAudio.Call(uintptr(unsafe.Pointer(path)), uintptr(unsafe.Pointer(&iidIAudioClient)), uintptr(unsafe.Pointer(v)),
		uintptr(unsafe.Pointer(c)), uintptr(unsafe.Pointer(&op)))
	if failed(hr) || op == nil {
		return nil, hrErr("asking Windows for it", hr)
	}
	defer release(&op)
	select {
	case <-c.ready:
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(5 * time.Second):
		return nil, errors.New("Windows did not answer")
	}
	runtime.KeepAlive(p)
	runtime.KeepAlive(v)
	var result uint32
	var unk unsafe.Pointer
	if hr := vcall(op, 3, uintptr(unsafe.Pointer(&result)), uintptr(unsafe.Pointer(&unk))); failed(hr) {
		return nil, hrErr("asking Windows for it", hr)
	}
	defer release(&unk)
	if failed(uintptr(result)) || unk == nil {
		return nil, hrErr("asking Windows for it", uintptr(result))
	}
	if hr := vcall(unk, 0, uintptr(unsafe.Pointer(&iidIAudioClient)), uintptr(unsafe.Pointer(&client))); failed(hr) || client == nil {
		return nil, hrErr("asking Windows for it", hr)
	}
	return client, nil
}

func (g gameOnly) session(ctx context.Context, t *Track, clock Clock, started *bool) error {
	client, err := g.activate(ctx)
	if err != nil {
		return err
	}
	defer release(&client)
	wf := waveFormat{Tag: 1, Channels: Channels, Rate: Rate, BytesPerS: Rate * Channels * 2, BlockAlign: Channels * 2, Bits: 16}
	const eventCallback, buffer = 0x00040000, 2_000_000
	if hr := vcall(client, 3, 0, streamLoopback|eventCallback|streamAutoConvert, buffer, 0, uintptr(unsafe.Pointer(&wf)), 0); failed(hr) {
		return hrErr("starting capture", hr)
	}
	ev, _, _ := procCreateEvent.Call(0, 0, 0, 0)
	if ev == 0 {
		return errors.New("Windows is out of resources")
	}
	defer syscall.CloseHandle(syscall.Handle(ev))
	if hr := vcall(client, 13, ev); failed(hr) {
		return hrErr("starting capture", hr)
	}
	var capt unsafe.Pointer
	if hr := vcall(client, 14, uintptr(unsafe.Pointer(&iidIAudioCaptureClient)), uintptr(unsafe.Pointer(&capt))); failed(hr) || capt == nil {
		return hrErr("starting capture", hr)
	}
	defer release(&capt)
	if hr := vcall(client, 10); failed(hr) {
		return hrErr("starting capture", hr)
	}
	defer vcall(client, 11)
	*started = true

	var pcm []int16
	var place Placer
	for ctx.Err() == nil {
		syscall.WaitForSingleObject(syscall.Handle(ev), 20)
		for {
			var next uint32
			if hr := vcall(capt, 5, uintptr(unsafe.Pointer(&next))); failed(hr) {
				return hrErr("reading sound", hr)
			}
			if next == 0 {
				place.flush(t, clock.Since())
				break
			}
			var data unsafe.Pointer
			var frames, fl uint32
			var pos, stamp uint64
			if hr := vcall(capt, 3, uintptr(unsafe.Pointer(&data)), uintptr(unsafe.Pointer(&frames)), uintptr(unsafe.Pointer(&fl)),
				uintptr(unsafe.Pointer(&pos)), uintptr(unsafe.Pointer(&stamp))); failed(hr) {
				return hrErr("reading sound", hr)
			}
			if n := int(frames) * Channels; n > 0 && (data != nil || fl&bufSilent != 0) {
				if cap(pcm) < n {
					pcm = make([]int16, n)
				}
				pcm = pcm[:n]
				if fl&bufSilent != 0 {
					clear(pcm)
				} else {
					copy(pcm, unsafe.Slice((*int16)(data), n))
				}
				at, ok := clock.At(int64(stamp)), stamp != 0 && fl&bufTimestampError == 0
				place.packet(t, at, ok, clock.Since(), pcm)
			}
			vcall(capt, 4, uintptr(frames))
		}
	}
	return nil
}
