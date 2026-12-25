//go:build windows

package platform

import (
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"huntrecorder/internal/i18n"
)

var (
	gdi32                       = syscall.NewLazyDLL("gdi32.dll")
	pCreateSolidBrush           = gdi32.NewProc("CreateSolidBrush")
	pCreateFontW                = gdi32.NewProc("CreateFontW")
	pSelectObject               = gdi32.NewProc("SelectObject")
	pDeleteObject               = gdi32.NewProc("DeleteObject")
	pSetBkMode                  = gdi32.NewProc("SetBkMode")
	pSetTextColor               = gdi32.NewProc("SetTextColor")
	pBeginPaint                 = user32.NewProc("BeginPaint")
	pEndPaint                   = user32.NewProc("EndPaint")
	pFillRect                   = user32.NewProc("FillRect")
	pDrawTextW                  = user32.NewProc("DrawTextW")
	pGetClientRectPopup         = user32.NewProc("GetClientRect")
	pInvalidateRect             = user32.NewProc("InvalidateRect")
	pSetWindowPos               = user32.NewProc("SetWindowPos")
	pSetTimer                   = user32.NewProc("SetTimer")
	pKillTimer                  = user32.NewProc("KillTimer")
	pSetLayeredWindowAttributes = user32.NewProc("SetLayeredWindowAttributes")
	pGetForegroundWindow        = user32.NewProc("GetForegroundWindow")
	pGetMonitorInfoPopup        = user32.NewProc("GetMonitorInfoW")
	pGetDpiForWindow            = user32.NewProc("GetDpiForWindow")
	pGetUserDefaultUILanguage   = kernel32.NewProc("GetUserDefaultUILanguage")
)

type rect32 struct{ Left, Top, Right, Bottom int32 }

type paintStruct struct {
	DC        uintptr
	Erase     int32
	Paint     rect32
	Restore   int32
	IncUpdate int32
	Reserved  [32]byte
}

// The popup is an ordinary small Windows window that stays on top for a few
// seconds. It takes no clicks and no keyboard, and it has nothing to do with
// the game's own window or program.
type popupWindow struct {
	mu          sync.Mutex
	once        sync.Once
	ready       chan struct{}
	wnd         uintptr
	title, text string
	scale       float64
}

var popup = popupWindow{ready: make(chan struct{}), scale: 1}

const (
	wmPopupShow = 0x8000 + 20
	popupTime   = 4500 // milliseconds
)

// Popup shows a short message in the corner of the screen being used.
func Popup(title, text string) {
	popup.mu.Lock()
	popup.title, popup.text = i18n.T(title), i18n.T(text)
	popup.mu.Unlock()
	popup.once.Do(func() { go popup.run() })
	<-popup.ready
	if popup.wnd != 0 {
		pPostMessageW.Call(popup.wnd, wmPopupShow, 0, 0)
	}
}

func (p *popupWindow) run() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	inst, _, _ := pGetModuleHandleW.Call(0)
	cls := wstr("HuntRecorderPopup")
	wc := wndClassEx{Proc: syscall.NewCallback(p.proc), Instance: inst, Class: cls}
	wc.Size = uint32(unsafe.Sizeof(wc))
	if r, _, _ := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r != 0 {
		const topmost, clickThrough, toolWindow, layered, noActivate = 0x8, 0x20, 0x80, 0x80000, 0x8000000
		const popupStyle = 0x80000000
		p.wnd, _, _ = pCreateWindowExW.Call(topmost|clickThrough|toolWindow|layered|noActivate, uintptr(unsafe.Pointer(cls)), 0, popupStyle, 0, 0, 10, 10, 0, 0, inst, 0)
	}
	if p.wnd != 0 {
		pSetLayeredWindowAttributes.Call(p.wnd, 0, 242, 2)
	}
	close(p.ready)
	if p.wnd == 0 {
		return
	}
	var m message
	for {
		if r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 {
			return
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func (p *popupWindow) proc(wnd, msg, wp, lp uintptr) uintptr {
	switch uint32(msg) {
	case wmPopupShow:
		p.show(wnd)
		return 0
	case 0x0113: // timer
		pKillTimer.Call(wnd, 1)
		pShowWindow.Call(wnd, 0)
		return 0
	case 0x000F: // paint
		p.paint(wnd)
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(wnd, msg, wp, lp)
	return r
}

func (p *popupWindow) show(wnd uintptr) {
	front, _, _ := pGetForegroundWindow.Call()
	const nearest = 2
	mon, _, _ := pMonitorFromWindow.Call(front, nearest)
	info := struct {
		Size          uint32
		Monitor, Work rect32
		Flags         uint32
	}{}
	info.Size = uint32(unsafe.Sizeof(info))
	if r, _, _ := pGetMonitorInfoPopup.Call(mon, uintptr(unsafe.Pointer(&info))); r == 0 {
		return
	}
	p.scale = 1
	if front != 0 && pGetDpiForWindow.Find() == nil {
		if d, _, _ := pGetDpiForWindow.Call(front); d >= 96 && d <= 480 {
			p.scale = float64(d) / 96
		}
	}
	w, h, gap := p.px(380), p.px(74), p.px(24)
	const top, noActivate, show = ^uintptr(0), 0x10, 0x40
	pSetWindowPos.Call(wnd, top, uintptr(info.Monitor.Right-w-gap), uintptr(info.Monitor.Top+gap), uintptr(w), uintptr(h), noActivate|show)
	pInvalidateRect.Call(wnd, 0, 1)
	pSetTimer.Call(wnd, 1, popupTime, 0)
}

func (p *popupWindow) px(v float64) int32 { return int32(v*p.scale + 0.5) }

func (p *popupWindow) paint(wnd uintptr) {
	var ps paintStruct
	dc, _, _ := pBeginPaint.Call(wnd, uintptr(unsafe.Pointer(&ps)))
	if dc == 0 {
		return
	}
	defer pEndPaint.Call(wnd, uintptr(unsafe.Pointer(&ps)))
	var r rect32
	pGetClientRectPopup.Call(wnd, uintptr(unsafe.Pointer(&r)))
	fill := func(r rect32, colour uintptr) {
		b, _, _ := pCreateSolidBrush.Call(colour)
		pFillRect.Call(dc, uintptr(unsafe.Pointer(&r)), b)
		pDeleteObject.Call(b)
	}
	// Colours are written blue, green, red.
	fill(r, 0x26281E)
	fill(rect32{r.Left, r.Top, r.Left + p.px(4), r.Bottom}, 0x1A91C0)
	pSetBkMode.Call(dc, 1)
	p.mu.Lock()
	title, text := p.title, p.text
	p.mu.Unlock()
	line := func(s string, size float64, weight, colour uintptr, y float64) {
		if s == "" {
			return
		}
		f, _, _ := pCreateFontW.Call(uintptr(-p.px(size)), 0, 0, 0, weight, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(wstr("Segoe UI"))))
		old, _, _ := pSelectObject.Call(dc, f)
		pSetTextColor.Call(dc, colour)
		at := rect32{p.px(20), p.px(y), r.Right - p.px(16), p.px(y + size*1.6)}
		u, _ := syscall.UTF16FromString(s)
		const single, ellipsis, noPrefix = 0x20, 0x8000, 0x800
		pDrawTextW.Call(dc, uintptr(unsafe.Pointer(&u[0])), ^uintptr(0), uintptr(unsafe.Pointer(&at)), single|ellipsis|noPrefix)
		pSelectObject.Call(dc, old)
		pDeleteObject.Call(f)
	}
	line(title, 16, 600, 0xEAF1ED, 13)
	line(text, 13, 400, 0xAEB5A7, 40)
}

// UILanguage is the language Windows is shown in, as far as this app knows it.
func UILanguage() string {
	id, _, _ := pGetUserDefaultUILanguage.Call()
	switch id & 0x3FF {
	case 0x11:
		return "ja"
	case 0x04:
		if id == 0x0404 || id == 0x0C04 || id == 0x1404 { // Taiwan, Hong Kong, Macau
			return "zh-Hant"
		}
	}
	return "en"
}
