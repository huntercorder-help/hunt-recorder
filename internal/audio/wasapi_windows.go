//go:build windows

package audio

import (
	"context"
	"fmt"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

var (
	modole32    = syscall.NewLazyDLL("ole32.dll")
	modkernel32 = syscall.NewLazyDLL("kernel32.dll")

	procCoInitializeEx   = modole32.NewProc("CoInitializeEx")
	procCoUninitialize   = modole32.NewProc("CoUninitialize")
	procCoCreateInstance = modole32.NewProc("CoCreateInstance")
	procCoTaskMemFree    = modole32.NewProc("CoTaskMemFree")
	procPropVariantClear = modole32.NewProc("PropVariantClear")
	procQPC              = modkernel32.NewProc("QueryPerformanceCounter")
	procQPF              = modkernel32.NewProc("QueryPerformanceFrequency")
	procPreciseTime      = modkernel32.NewProc("GetSystemTimePreciseAsFileTime")
)

var qpf = func() int64 {
	var f int64
	procQPF.Call(uintptr(unsafe.Pointer(&f)))
	if f <= 0 {
		f = 10_000_000
	}
	return f
}()

// Ticks reads the performance counter in 100 ns units, the same scale Windows
// uses to stamp sound packets.
func Ticks() int64 {
	var c int64
	procQPC.Call(uintptr(unsafe.Pointer(&c)))
	return c/qpf*10_000_000 + c%qpf*10_000_000/qpf
}

// Stamp marks time zero of a recording using the precise system clock.
func Stamp() Clock {
	start := time.Now()
	if procPreciseTime.Find() == nil {
		var ft syscall.Filetime
		procPreciseTime.Call(uintptr(unsafe.Pointer(&ft)))
		start = time.Unix(0, ft.Nanoseconds())
	}
	return Clock{Start: start, Ticks: Ticks()}
}

type guid struct {
	A    uint32
	B, C uint16
	D    [8]byte
}

var (
	_ [18 - unsafe.Offsetof(waveFormat{}.Extra) - 2]byte
	_ [24 - unsafe.Sizeof(propVariant{})]byte
	_ [unsafe.Sizeof(propVariant{}) - 24]byte
)

var (
	clsidMMDeviceEnumerator = guid{0xBCDE0395, 0xE52F, 0x467C, [8]byte{0x8E, 0x3D, 0xC4, 0x57, 0x92, 0x91, 0x69, 0x2E}}
	iidIMMDeviceEnumerator  = guid{0xA95664D2, 0x9614, 0x4F35, [8]byte{0xA7, 0x46, 0xDE, 0x8D, 0xB6, 0x36, 0x17, 0xE6}}
	iidIAudioClient         = guid{0x1CB9AD4C, 0xDBFA, 0x4C32, [8]byte{0xB1, 0x78, 0xC2, 0xF5, 0x68, 0xA7, 0x03, 0xB2}}
	iidIAudioCaptureClient  = guid{0xC8ADBD64, 0xE71E, 0x48A0, [8]byte{0xA4, 0xDE, 0x18, 0x5C, 0x39, 0x5C, 0xD3, 0x17}}
)

const (
	clsctxAll = 23

	eRender  = 0
	eCapture = 1
	eConsole = 0

	streamLoopback    = 0x00020000
	streamAutoConvert = 0x80000000
	streamGoodQuality = 0x08000000

	bufSilent         = 0x2
	bufTimestampError = 0x4
)

type waveFormat struct {
	Tag        uint16
	Channels   uint16
	Rate       uint32
	BytesPerS  uint32
	BlockAlign uint16
	Bits       uint16
	Extra      uint16
}

// vcall calls method number slot of a COM object.
//
//go:uintptrescapes
func vcall(obj unsafe.Pointer, slot uintptr, args ...uintptr) uintptr {
	table := *(*unsafe.Pointer)(obj)
	fn := *(*uintptr)(unsafe.Add(table, slot*unsafe.Sizeof(uintptr(0))))
	all := make([]uintptr, 0, 8)
	all = append(all, uintptr(obj))
	all = append(all, args...)
	r, _, _ := syscall.SyscallN(fn, all...)
	runtime.KeepAlive(args)
	return r
}

func failed(hr uintptr) bool { return int32(hr) < 0 }

func release(p *unsafe.Pointer) {
	if *p != nil {
		vcall(*p, 2)
		*p = nil
	}
}

func hrErr(what string, hr uintptr) error {
	switch uint32(hr) {
	case 0x80070490: // ERROR_NOT_FOUND
		return fmt.Errorf("%s: no such sound device", what)
	case 0x80070005:
		return fmt.Errorf("%s: Windows denied access (check Privacy settings)", what)
	case 0x8889000A:
		return fmt.Errorf("%s: another program has exclusive use of the device", what)
	}
	return fmt.Errorf("%s failed (0x%08X)", what, uint32(hr))
}

type wasapi struct {
	flow   uintptr
	name   string
	device string // endpoint id, or "" to follow the Windows default
}

// GameSound records whatever plays on an output device.
func GameSound(device string) Source { return &wasapi{eRender, "game sound", device} }

// Microphone records an input device.
func Microphone(device string) Source { return &wasapi{eCapture, "microphone", device} }

func newEnumerator() (unsafe.Pointer, error) {
	var enum unsafe.Pointer
	if hr, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidMMDeviceEnumerator)), 0, clsctxAll,
		uintptr(unsafe.Pointer(&iidIMMDeviceEnumerator)), uintptr(unsafe.Pointer(&enum))); failed(hr) || enum == nil {
		return nil, hrErr("opening the sound system", hr)
	}
	return enum, nil
}

type propVariant struct { // only the string form is used
	Type uint16
	_    [6]byte
	Ptr  unsafe.Pointer
	_    uintptr
}

type propertyKey struct {
	Set guid
	ID  uint32
}

var friendlyName = propertyKey{guid{0xA45C254E, 0xDF1C, 0x4EFD, [8]byte{0x80, 0x20, 0x67, 0xD1, 0x46, 0xA8, 0x50, 0xE0}}, 14}

// Devices lists outputs (or inputs when input is true).
func Devices(input bool) (list []Device) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	procCoInitializeEx.Call(0, 0)
	defer procCoUninitialize.Call()
	enum, err := newEnumerator()
	if err != nil {
		return nil
	}
	defer release(&enum)
	flow := uintptr(eRender)
	if input {
		flow = eCapture
	}
	def := ""
	var d unsafe.Pointer
	if !failed(vcall(enum, 4, flow, eConsole, uintptr(unsafe.Pointer(&d)))) && d != nil {
		def = deviceID(d)
		release(&d)
	}
	var coll unsafe.Pointer
	const active = 1
	if failed(vcall(enum, 3, flow, active, uintptr(unsafe.Pointer(&coll)))) || coll == nil {
		return nil
	}
	defer release(&coll)
	var n uint32
	vcall(coll, 3, uintptr(unsafe.Pointer(&n)))
	for i := uint32(0); i < n && i < 64; i++ {
		var dev, store unsafe.Pointer
		if failed(vcall(coll, 4, uintptr(i), uintptr(unsafe.Pointer(&dev)))) || dev == nil {
			continue
		}
		id, name := deviceID(dev), ""
		if !failed(vcall(dev, 4, 0, uintptr(unsafe.Pointer(&store)))) && store != nil {
			var v propVariant
			if !failed(vcall(store, 5, uintptr(unsafe.Pointer(&friendlyName)), uintptr(unsafe.Pointer(&v)))) && v.Type == 31 {
				name = wide(v.Ptr)
			}
			procPropVariantClear.Call(uintptr(unsafe.Pointer(&v)))
			release(&store)
		}
		release(&dev)
		if id != "" && name != "" {
			list = append(list, Device{ID: id, Name: name, Default: id == def})
		}
	}
	return
}

func wide(p unsafe.Pointer) string {
	if p == nil {
		return ""
	}
	u := unsafe.Slice((*uint16)(p), 1024)
	for i, c := range u {
		if c == 0 {
			return syscall.UTF16ToString(u[:i])
		}
	}
	return ""
}

func (s *wasapi) Name() string { return s.name }

func (s *wasapi) Capture(ctx context.Context, t *Track, clock Clock) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	procCoInitializeEx.Call(0, 0) // multithreaded apartment
	defer procCoUninitialize.Call()

	enum, err := newEnumerator()
	if err != nil {
		return err
	}
	defer release(&enum)

	// Reopen when the device disappears or the player switches output, for
	// example when a headset is plugged in halfway through a hunt.
	first := true
	for ctx.Err() == nil {
		err := s.session(ctx, enum, t, clock)
		if err != nil && first {
			return err
		}
		first = false
		select {
		case <-ctx.Done():
		case <-time.After(700 * time.Millisecond):
		}
	}
	return nil
}

func deviceID(dev unsafe.Pointer) string {
	var p unsafe.Pointer
	if failed(vcall(dev, 5, uintptr(unsafe.Pointer(&p)))) || p == nil {
		return ""
	}
	defer procCoTaskMemFree.Call(uintptr(p))
	return wide(p)
}

// open finds the chosen device, or the Windows default when it is unplugged.
func (s *wasapi) open(enum unsafe.Pointer) (dev unsafe.Pointer, fixed bool, err error) {
	if s.device != "" {
		id, _ := syscall.UTF16PtrFromString(s.device)
		if hr := vcall(enum, 5, uintptr(unsafe.Pointer(id)), uintptr(unsafe.Pointer(&dev))); !failed(hr) && dev != nil {
			var state uint32
			if !failed(vcall(dev, 6, uintptr(unsafe.Pointer(&state)))) && state == 1 {
				return dev, true, nil
			}
			release(&dev)
		}
	}
	if hr := vcall(enum, 4, s.flow, eConsole, uintptr(unsafe.Pointer(&dev))); failed(hr) || dev == nil {
		return nil, false, hrErr("finding the default device", hr)
	}
	return dev, false, nil
}

func (s *wasapi) session(ctx context.Context, enum unsafe.Pointer, t *Track, clock Clock) error {
	var client, capt unsafe.Pointer
	dev, fixed, err := s.open(enum)
	if err != nil {
		return err
	}
	defer release(&dev)
	id := deviceID(dev)
	if hr := vcall(dev, 3, uintptr(unsafe.Pointer(&iidIAudioClient)), clsctxAll, 0, uintptr(unsafe.Pointer(&client))); failed(hr) || client == nil {
		return hrErr("opening the device", hr)
	}
	defer release(&client)
	wf := waveFormat{Tag: 1, Channels: Channels, Rate: Rate, BytesPerS: Rate * Channels * 2, BlockAlign: Channels * 2, Bits: 16}
	flags := uintptr(streamAutoConvert | streamGoodQuality)
	if s.flow == eRender {
		flags |= streamLoopback
	}
	const buffer = 2_000_000 // 200 ms
	var conv *Converter
	frameBytes := Channels * 2
	if hr := vcall(client, 3, 0, flags, buffer, 0, uintptr(unsafe.Pointer(&wf)), 0); failed(hr) {
		// Some drivers refuse Windows' own conversion. Take the device's format
		// on a fresh client and convert here instead.
		release(&client)
		if hr := vcall(dev, 3, uintptr(unsafe.Pointer(&iidIAudioClient)), clsctxAll, 0, uintptr(unsafe.Pointer(&client))); failed(hr) || client == nil {
			return hrErr("opening the device", hr)
		}
		var mix unsafe.Pointer
		if hr := vcall(client, 8, uintptr(unsafe.Pointer(&mix))); failed(hr) || mix == nil {
			return hrErr("reading the device format", hr)
		}
		m := *(*waveFormat)(mix)
		f := Format{Rate: int(m.Rate), Channels: int(m.Channels), Bits: int(m.Bits), Float: m.Tag == 3}
		if m.Tag == 0xFFFE && m.Extra >= 22 { // extensible: the real type follows
			f.Float = *(*uint16)(unsafe.Add(mix, 24)) == 3
		}
		hr2 := vcall(client, 3, 0, flags&streamLoopback, buffer, 0, uintptr(mix), 0)
		procCoTaskMemFree.Call(uintptr(mix))
		if failed(hr2) {
			return hrErr("starting capture", hr2)
		}
		conv, frameBytes = &Converter{F: f}, int(m.BlockAlign)
	}
	if hr := vcall(client, 14, uintptr(unsafe.Pointer(&iidIAudioCaptureClient)), uintptr(unsafe.Pointer(&capt))); failed(hr) || capt == nil {
		return hrErr("starting capture", hr)
	}
	defer release(&capt)
	if hr := vcall(client, 10); failed(hr) {
		return hrErr("starting capture", hr)
	}
	defer vcall(client, 11)

	var pcm []int16
	lastCheck := time.Now()
	for ctx.Err() == nil {
		time.Sleep(8 * time.Millisecond)
		for {
			var next uint32
			if hr := vcall(capt, 5, uintptr(unsafe.Pointer(&next))); failed(hr) {
				return hrErr("reading sound", hr)
			}
			if next == 0 {
				break
			}
			var data unsafe.Pointer
			var frames, fl uint32
			var pos, stamp uint64
			if hr := vcall(capt, 3, uintptr(unsafe.Pointer(&data)), uintptr(unsafe.Pointer(&frames)), uintptr(unsafe.Pointer(&fl)),
				uintptr(unsafe.Pointer(&pos)), uintptr(unsafe.Pointer(&stamp))); failed(hr) {
				return hrErr("reading sound", hr)
			}
			if frames > 0 && data != nil {
				raw := unsafe.Slice((*byte)(data), int(frames)*frameBytes)
				if fl&bufSilent != 0 {
					raw = make([]byte, len(raw))
				}
				if conv != nil {
					pcm = conv.Convert(raw)
				} else {
					n := int(frames) * Channels
					if cap(pcm) < n {
						pcm = make([]int16, n)
					}
					pcm = pcm[:n]
					for i := range pcm {
						pcm[i] = int16(uint16(raw[i*2]) | uint16(raw[i*2+1])<<8)
					}
				}
				at := clock.At(int64(stamp))
				if fl&bufTimestampError != 0 || stamp == 0 {
					at = clock.Since() - time.Duration(len(pcm)/Channels)*time.Second/Rate
				}
				t.Write(at, pcm)
			}
			vcall(capt, 4, uintptr(frames))
		}
		if !fixed && time.Since(lastCheck) > 2*time.Second {
			lastCheck = time.Now()
			var now unsafe.Pointer
			if !failed(vcall(enum, 4, s.flow, eConsole, uintptr(unsafe.Pointer(&now)))) && now != nil {
				changed := deviceID(now) != id
				release(&now)
				if changed {
					return nil
				}
			}
		}
	}
	return nil
}
