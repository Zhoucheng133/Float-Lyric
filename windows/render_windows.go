package main

import (
	"fmt"
	"math"
	"syscall"
	"unsafe"

	"github.com/lxn/win"
)

var updateLayeredWindow = syscall.MustLoadDLL("user32.dll").MustFindProc("UpdateLayeredWindow")

func drawMask(dc win.HDC, text string, size int32, box rect) {
	if text == "" || box.width() <= 0 || box.height() <= 0 {
		return
	}
	font := win.LOGFONT{
		LfHeight: -size, LfWeight: win.FW_MEDIUM, LfCharSet: win.DEFAULT_CHARSET,
		LfQuality: win.ANTIALIASED_QUALITY,
	}
	copy(font.LfFaceName[:], syscall.StringToUTF16("Microsoft YaHei UI"))
	hf := win.CreateFontIndirect(&font)
	if hf == 0 {
		return
	}
	defer win.DeleteObject(win.HGDIOBJ(hf))
	old := win.SelectObject(dc, win.HGDIOBJ(hf))
	defer win.SelectObject(dc, old)
	r := win.RECT{Left: box.left, Top: box.top, Right: box.right, Bottom: box.bottom}
	chars := syscall.StringToUTF16(text)
	win.DrawTextEx(dc, &chars[0], int32(len(chars)-1), &r,
		win.DT_CENTER|win.DT_VCENTER|win.DT_SINGLELINE|win.DT_END_ELLIPSIS|win.DT_NOPREFIX, nil)
}

func drawToolbar(dc win.HDC, bar toolbar, s settings, text labels) {
	if text.font == "" {
		text.font = "A"
	}
	if text.opacity == "" {
		text.opacity = "◐"
	}
	drawMask(dc, text.font, bar.px(12), bar.box(3, 2, 112, 18))
	drawMask(dc, text.opacity, bar.px(12), bar.box(122, 2, 122, 18))
	drawMask(dc, fmt.Sprintf("%d", s.fontSize), bar.px(13), bar.box(32, 16, 54, 32))
	drawMask(dc, fmt.Sprintf("%d%%", int(math.Round(s.opacity))), bar.px(13), bar.box(150, 16, 66, 32))
}

// During a fade only the toolbar strip changes. Keep its unscaled pixels and
// the already rendered lyric DIB until the final tick or a content update.
type surface struct {
	dc              win.HDC
	bitmap          win.HBITMAP
	old             win.HGDIOBJ
	size            win.SIZE
	strip, original []pixel
}

func (s *surface) release() {
	win.SelectObject(s.dc, s.old)
	win.DeleteObject(win.HGDIOBJ(s.bitmap))
	win.DeleteDC(s.dc)
}

func drawSurface(frame rect, bar toolbar, m model, hover bool, highlight button) *surface {
	width, height := frame.width(), frame.height()
	dpi := bar.scale
	if width <= 0 || height <= 0 {
		return nil
	}
	dc := win.CreateCompatibleDC(0)
	if dc == 0 {
		return nil
	}
	var header win.BITMAPINFOHEADER
	header.BiSize = uint32(unsafe.Sizeof(header))
	header.BiWidth, header.BiHeight = width, -height
	header.BiPlanes, header.BiBitCount = 1, 32
	header.BiCompression = win.BI_RGB
	var bits unsafe.Pointer
	bitmap := win.CreateDIBSection(dc, &header, win.DIB_RGB_COLORS, &bits, 0, 0)
	if bitmap == 0 {
		win.DeleteDC(dc)
		return nil
	}
	old := win.SelectObject(dc, win.HGDIOBJ(bitmap))

	pixels := unsafe.Slice((*pixel)(bits), int(width)*int(height))
	clear(pixels)
	win.SetBkMode(dc, win.TRANSPARENT)
	win.SetTextColor(dc, win.RGB(255, 255, 255))
	drawMask(dc, m.lyric, dpi.px(m.fontSize), rect{dpi.px(24), dpi.px(toolbarInset), width - dpi.px(24), height})
	if hover && !bar.locked {
		drawToolbar(dc, bar, m.settings, m.labels)
	}
	win.GdiFlush()
	compose(pixels, width, bar, m.settings, m.stroke, hover, highlight)

	return &surface{
		dc: dc, bitmap: bitmap, old: old, size: win.SIZE{CX: width, CY: height},
		strip: pixels[:min(len(pixels), int(width*dpi.px(toolbarInset)))],
	}
}

// A nil destination keeps the live window position while the user drags.
func (s *surface) present(h win.HWND, frame *rect) bool {
	src := win.POINT{}
	var dst *win.POINT
	if frame != nil {
		dst = &win.POINT{X: frame.left, Y: frame.top}
	}
	blend := [4]byte{0, 0, 255, 1} // AC_SRC_OVER, flags, constant alpha, AC_SRC_ALPHA
	const ulwAlpha = 2
	ok, _, _ := updateLayeredWindow.Call(uintptr(h), 0, uintptr(unsafe.Pointer(dst)),
		uintptr(unsafe.Pointer(&s.size)), uintptr(s.dc), uintptr(unsafe.Pointer(&src)), 0,
		uintptr(unsafe.Pointer(&blend)), ulwAlpha)
	return ok != 0
}
