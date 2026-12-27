//go:build windows

package main

import "C"
import (
	"math"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/lxn/win"
)

type model struct {
	settings
	labels
	lyric   string
	stroke  pixel
	visible bool
	restore *placement
}

// FFI callers publish state only. All window and GDI operations run on the
// message thread, which takes one consistent snapshot per frame.
var (
	mu                              sync.Mutex
	hwnd                            win.HWND
	state                           model
	closeCallback, settingsCallback uintptr
	windowStateCallback             uintptr
	onceInit                        sync.Once
)

const refresh = win.WM_APP + 1

func update(change func(*model)) {
	mu.Lock()
	change(&state)
	h := hwnd
	mu.Unlock()
	if h != 0 {
		win.PostMessage(h, refresh, 0, 0)
	}
}

func singleLine(lyr *C.char) string {
	return strings.NewReplacer("\r", " ", "\n", " ").Replace(C.GoString(lyr))
}

//export SetFloatLyricLabels
func SetFloatLyricLabels(font, opacity *C.char) {
	// Copy both UTF-8 buffers before the host frees its FFI arena.
	text := labels{singleLine(font), singleLine(opacity)}
	update(func(m *model) { m.labels = text })
}

//export ShowFloatLyric
func ShowFloatLyric(lyr *C.char, op float64, fs, r, g, b int32) {
	text := singleLine(lyr)
	update(func(m *model) {
		m.visible = true
		m.lyric = text
		m.setSize(fs)
		m.setOpacity(op)
		m.stroke = rgb(r, g, b)
	})
	onceInit.Do(func() { go startWindowLoop() })
}

//export HideFloatLyric
func HideFloatLyric() {
	update(func(m *model) { m.visible = false })
}

//export UpdateLyric
func UpdateLyric(lyr *C.char) {
	text := singleLine(lyr)
	update(func(m *model) { m.lyric = text })
}

//export UpdateOpacity
func UpdateOpacity(op float64) {
	update(func(m *model) { m.setOpacity(op) })
}

//export UpdateFontSize
func UpdateFontSize(fs int32) {
	update(func(m *model) { m.setSize(fs) })
}

//export UpdateStrokeColor
func UpdateStrokeColor(r, g, b int32) {
	update(func(m *model) { m.stroke = rgb(r, g, b) })
}

//export RegisterCloseCallback
func RegisterCloseCallback(cb uintptr) {
	mu.Lock()
	closeCallback = cb
	mu.Unlock()
}

//export RegisterSettingsCallback
func RegisterSettingsCallback(cb uintptr) {
	mu.Lock()
	settingsCallback = cb
	mu.Unlock()
}

//export RegisterWindowStateCallback
func RegisterWindowStateCallback(cb uintptr) {
	mu.Lock()
	windowStateCallback = cb
	mu.Unlock()
}

//export RestoreFloatLyricWindow
func RestoreFloatLyricWindow(locked, centerX, top int32) {
	// Consumed by the window thread on the next show.
	mu.Lock()
	state.restore = &placement{locked != 0, centerX, top}
	mu.Unlock()
}

func (w *window) saveWindowState(h win.HWND) {
	mu.Lock()
	cb := windowStateCallback
	mu.Unlock()
	if cb == 0 || !w.shown {
		return
	}
	p := windowRect(h).placement(w.locked)
	var locked uintptr
	if p.locked {
		locked = 1
	}
	syscall.SyscallN(cb, locked, uintptr(p.centerX), uintptr(p.top))
}

func press(b button) {
	mu.Lock()
	closeFn, settingsFn := closeCallback, settingsCallback
	if b == closeButton {
		state.visible = false
	} else {
		state.adjust(b)
	}
	s := state.settings
	mu.Unlock()
	if b == closeButton {
		if closeFn != 0 {
			syscall.SyscallN(closeFn)
		}
	} else if settingsFn != 0 {
		syscall.SyscallN(settingsFn, uintptr(s.fontSize), uintptr(math.Round(s.opacity)))
	}
}

// Owned exclusively by the window thread.
type window struct {
	lastSize                         win.SIZE
	lastPixels                       []pixel
	glyphs                           glyphCache
	shown, positioned, hover, locked bool
	highlight                        button
	dpi                              scale
	fontSize                         int32
	hand                             win.HCURSOR
	fadeStart                        time.Time
	alpha, fadeFrom, fadeTarget      byte
	fading                           *surface
}

var overlay window

func startWindowLoop() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	var wc win.WNDCLASSEX
	wc.CbSize = uint32(unsafe.Sizeof(wc))
	wc.LpfnWndProc = syscall.NewCallback(wndProc)
	wc.HInstance = win.GetModuleHandle(nil)
	wc.HCursor = win.LoadCursor(0, win.MAKEINTRESOURCE(win.IDC_ARROW))
	overlay.hand = win.LoadCursor(0, win.MAKEINTRESOURCE(win.IDC_HAND))
	wc.LpszClassName = syscall.StringToUTF16Ptr("FloatLyricWindow")
	if win.RegisterClassEx(&wc) == 0 {
		return
	}

	h := win.CreateWindowEx(
		win.WS_EX_LAYERED|win.WS_EX_TOPMOST|win.WS_EX_TOOLWINDOW|win.WS_EX_NOACTIVATE,
		wc.LpszClassName, syscall.StringToUTF16Ptr("Float Lyric"), win.WS_POPUP,
		0, 0, 1, 1, 0, 0, wc.HInstance, nil,
	)
	if h == 0 {
		return
	}
	mu.Lock()
	hwnd = h
	mu.Unlock()
	overlay.render(h)

	var msg win.MSG
	for win.GetMessage(&msg, 0, 0, 0) > 0 {
		win.TranslateMessage(&msg)
		win.DispatchMessage(&msg)
	}
}

func windowRect(h win.HWND) rect {
	var r win.RECT
	win.GetWindowRect(h, &r)
	return rect{r.Left, r.Top, r.Right, r.Bottom}
}

func workArea(h win.HWND) rect {
	var info win.MONITORINFO
	info.CbSize = uint32(unsafe.Sizeof(info))
	if win.GetMonitorInfo(win.MonitorFromWindow(h, win.MONITOR_DEFAULTTONEAREST), &info) {
		r := info.RcWork
		return rect{r.Left, r.Top, r.Right, r.Bottom}
	}
	return rect{0, 0, win.GetSystemMetrics(win.SM_CXSCREEN), win.GetSystemMetrics(win.SM_CYSCREEN)}
}

func (w *window) render(h win.HWND) {
	mu.Lock()
	m := state
	if m.visible {
		state.restore = nil
	}
	mu.Unlock()
	if w.fading != nil {
		w.fading.release()
		w.fading = nil
	}
	if !m.visible {
		w.lastPixels = nil
		w.stopFade(h)
		w.alpha = 0
		if w.shown {
			win.ShowWindow(h, win.SW_HIDE)
		}
		w.shown, w.hover, w.highlight = false, false, none
		return
	}
	frame := windowRect(h)
	if !w.positioned {
		frame = rect{}
	}
	if p := m.restore; p != nil {
		w.locked = p.locked
		// Move the hidden 1px window first so Windows selects the saved
		// monitor's DPI before we calculate the actual lyric size.
		win.SetWindowPos(h, 0, p.centerX, p.top, 1, 1, win.SWP_NOZORDER|win.SWP_NOACTIVATE)
		frame = p.anchor()
		if win.MonitorFromWindow(h, win.MONITOR_DEFAULTTONULL) == 0 {
			frame = rect{}
		}
	}
	dpi := scale(win.GetDpiForWindow(h))
	if dpi == 0 {
		dpi = 96
	}
	if m.restore != nil || !w.shown || w.fontSize != m.fontSize || w.dpi != dpi {
		frame = dpi.frame(m.fontSize, workArea(h), frame)
		// A placement change must be submitted even if all pixels match.
		w.lastPixels = nil
	}
	// Keep the toolbar in the source bitmap until the last fade-out frame.
	s := w.glyphs.drawSurface(frame, dpi.bar(frame.width(), w.locked), m, w.hover || w.alpha > 0, w.highlight)
	if s == nil {
		w.stopFade(h)
		return
	}
	if !w.fadeStart.IsZero() {
		w.fading = s
		s.original = append([]pixel(nil), s.strip...)
		w.tickFade(h, &frame)
	} else {
		ok := w.present(h, s, &frame)
		s.release()
		if !ok {
			return
		}
	}
	w.positioned, w.fontSize, w.dpi = true, m.fontSize, dpi
	if !w.shown {
		win.ShowWindow(h, win.SW_SHOWNOACTIVATE)
		w.shown = true
	}
}

const fadeTimer = 1

func (w *window) setHover(h win.HWND, inside bool) {
	if w.hover == inside {
		return
	}
	w.hover = inside
	w.fadeFrom, w.fadeTarget = w.alpha, 0
	if inside {
		w.fadeTarget = 255
	}
	if w.alpha == w.fadeTarget || win.SetTimer(h, fadeTimer, 16, 0) == 0 {
		w.stopFade(h)
		w.alpha = w.fadeTarget
		return
	}
	w.fadeStart = time.Now()
}

func (w *window) stopFade(h win.HWND) {
	if !w.fadeStart.IsZero() {
		win.KillTimer(h, fadeTimer)
		w.fadeStart = time.Time{}
	}
	if w.fading != nil {
		w.fading.release()
		w.fading = nil
	}
}

func (w *window) tickFade(h win.HWND, frame *rect) {
	if w.fading == nil {
		return
	}
	w.alpha = fadeAlpha(w.fadeFrom, w.fadeTarget, time.Since(w.fadeStart))
	fadeStrip(w.fading.strip, w.fading.original, w.alpha)
	w.present(h, w.fading, frame)
	if w.alpha == w.fadeTarget {
		w.stopFade(h)
	}
}

func (w *window) hit(h win.HWND) button {
	var pt win.POINT
	win.GetCursorPos(&pt)
	win.ScreenToClient(h, &pt)
	r := windowRect(h)
	return w.dpi.bar(r.width(), w.locked).hit(pt.X, pt.Y)
}

func wndProc(h win.HWND, msg uint32, wParam, lParam uintptr) uintptr {
	w := &overlay
	switch msg {
	case refresh:
		w.render(h)
	case win.WM_TIMER:
		if wParam != fadeTimer {
			return win.DefWindowProc(h, msg, wParam, lParam)
		}
		w.tickFade(h, nil)
	case win.WM_EXITSIZEMOVE:
		w.saveWindowState(h)
	case win.WM_DPICHANGED, win.WM_DISPLAYCHANGE, win.WM_SETTINGCHANGE:
		w.fontSize = 0
		win.PostMessage(h, refresh, 0, 0)
	case win.WM_ERASEBKGND:
		return 1
	case win.WM_PAINT:
		// The layered surface persists until the next UpdateLayeredWindow.
		var ps win.PAINTSTRUCT
		win.BeginPaint(h, &ps)
		win.EndPaint(h, &ps)
	case win.WM_MOUSEMOVE:
		b := w.hit(h)
		if !w.hover {
			var track win.TRACKMOUSEEVENT
			track.CbSize = uint32(unsafe.Sizeof(track))
			track.DwFlags, track.HwndTrack = win.TME_LEAVE, h
			win.TrackMouseEvent(&track)
		}
		if !w.hover || w.highlight != b {
			w.setHover(h, true)
			w.highlight = b
			w.render(h)
		}
	case win.WM_MOUSELEAVE:
		w.setHover(h, false)
		w.highlight = none
		w.render(h)
	case win.WM_SETCURSOR:
		if win.LOWORD(uint32(lParam)) == win.HTCLIENT && w.hit(h) != none {
			win.SetCursor(w.hand)
			return 1
		}
		return win.DefWindowProc(h, msg, wParam, lParam)
	case win.WM_LBUTTONDOWN:
		b := w.hit(h)
		switch b {
		case lockButton, unlockButton:
			w.locked = b == lockButton
			w.highlight = none
		case centerButton:
			frame := windowRect(h).centered(workArea(h))
			win.SetWindowPos(h, 0, frame.left, frame.top, 0, 0, win.SWP_NOSIZE|win.SWP_NOZORDER|win.SWP_NOACTIVATE)
			var pt win.POINT
			win.GetCursorPos(&pt)
			w.setHover(h, pt.X >= frame.left && pt.X < frame.right && pt.Y >= frame.top && pt.Y < frame.bottom)
			w.highlight = w.hit(h)
		case none:
			if w.locked {
				return 0
			}
			var pt win.POINT
			win.GetCursorPos(&pt)
			win.ReleaseCapture()
			return win.SendMessage(h, win.WM_NCLBUTTONDOWN, win.HTCAPTION, uintptr(uint16(pt.X))|uintptr(uint16(pt.Y))<<16)
		default:
			press(b)
		}
		w.render(h)
		if b != dimmer && b != darker && b != closeButton {
			w.saveWindowState(h)
		}
	case win.WM_CLOSE:
		press(closeButton)
		w.render(h)
	case win.WM_DESTROY:
		w.stopFade(h)
		win.PostQuitMessage(0)
	default:
		return win.DefWindowProc(h, msg, wParam, lParam)
	}
	return 0
}

func main() {}
