package main

import (
	"fmt"
	"math"
	"syscall"
	"unsafe"

	"github.com/lxn/win"
)

var updateLayeredWindow = syscall.MustLoadDLL("user32.dll").MustFindProc("UpdateLayeredWindow")
var updateLayeredWindowIndirect = syscall.MustLoadDLL("user32.dll").MustFindProc("UpdateLayeredWindowIndirect")

// Win32 UPDATELAYEREDWINDOWINFO.
type layeredInfo struct {
	cbSize uint32
	destDC win.HDC
	dest   *win.POINT
	size   *win.SIZE
	srcDC  win.HDC
	src    *win.POINT
	key    uint32
	blend  *[4]byte
	flags  uint32
	dirty  *win.RECT
}

func drawMask(dc win.HDC, text string, size int32, box rect) {
	if text == "" || box.width() <= 0 || box.height() <= 0 {
		return
	}
	font := win.LOGFONT{
		LfHeight: -size, LfWeight: win.FW_MEDIUM, LfCharSet: win.DEFAULT_CHARSET,
		LfQuality: win.ANTIALIASED_QUALITY, LfOutPrecision: win.OUT_TT_ONLY_PRECIS,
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

// Both the window surface and the temporary glyph mask use top-down 32-bit DIBs.
type bitmap struct {
	dc     win.HDC
	handle win.HBITMAP
	old    win.HGDIOBJ
	pixels []pixel
}

func (b *bitmap) release() {
	win.SelectObject(b.dc, b.old)
	win.DeleteObject(win.HGDIOBJ(b.handle))
	win.DeleteDC(b.dc)
}

func newBitmap(width, height int32) *bitmap {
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
	handle := win.CreateDIBSection(dc, &header, win.DIB_RGB_COLORS, &bits, 0, 0)
	if handle == 0 {
		win.DeleteDC(dc)
		return nil
	}
	old := win.SelectObject(dc, win.HGDIOBJ(handle))

	pixels := unsafe.Slice((*pixel)(bits), int(width)*int(height))
	clear(pixels)
	win.SetBkMode(dc, win.TRANSPARENT)
	win.SetTextColor(dc, win.RGB(255, 255, 255))
	return &bitmap{dc: dc, handle: handle, old: old, pixels: pixels}
}

type glyphKey struct {
	text                    string
	width, height, fontSize int32
	dpi                     scale
}

// Reuse both masks when hovering, fading or changing opacity/color. Only a
// change to the text or its layout requires rasterizing and outlining again.
type glyphCache struct {
	key  glyphKey
	mask lyricMask
}

func (cache *glyphCache) get(key glyphKey) (lyricMask, bool) {
	if cache.key == key {
		return cache.mask, true
	}
	area := int(key.width) * int(key.height)
	if key.text == "" || area == 0 {
		empty := make([]byte, area)
		cache.key, cache.mask = key, lyricMask{fill: empty, edge: empty}
		return cache.mask, true
	}
	// Bound the supersampling buffer to 32 MiB for large high-DPI windows.
	// Keep a native-resolution fallback if a temporary allocation fails.
	for _, factor := range []int32{4, 2, 1} {
		if factor > 1 && area*int(factor*factor) > 8*1024*1024 {
			continue
		}
		w, h := key.width*factor, key.height*factor
		tmp := newBitmap(w, h)
		if tmp == nil {
			continue
		}
		padding := key.dpi.px(24 * factor)
		drawMask(tmp.dc, key.text, key.dpi.px(key.fontSize*factor), rect{padding, 0, w - padding, h})
		win.GdiFlush()
		fill := downsample(tmp.pixels, int(key.width), int(key.height), int(factor))
		tmp.release()
		cache.mask = lyricMask{fill, outline(fill, int(key.width), key.dpi.strokeRadius(key.fontSize))}
		cache.key = key
		return cache.mask, true
	}
	return lyricMask{}, false
}

// During a fade only the toolbar strip changes. Keep its unscaled pixels and
// the already rendered lyric DIB until the final tick or a content update.
type surface struct {
	*bitmap
	size            win.SIZE
	strip, original []pixel
}

func (cache *glyphCache) drawSurface(frame rect, bar toolbar, m model, hover bool, highlight button) *surface {
	width, height := frame.width(), frame.height()
	if width <= 0 || height <= 0 {
		return nil
	}
	inset := min(height, bar.px(toolbarInset))
	glyphs, ok := cache.get(glyphKey{m.lyric, width, height - inset, m.fontSize, bar.scale})
	if !ok {
		return nil
	}
	out := newBitmap(width, height)
	if out == nil {
		return nil
	}
	if hover && !bar.locked {
		drawToolbar(out.dc, bar, m.settings, m.labels)
		win.GdiFlush()
	}
	compose(out.pixels, width, bar, glyphs, m.settings.opacity, m.stroke, hover, highlight)
	return &surface{
		bitmap: out, size: win.SIZE{CX: width, CY: height},
		strip: out.pixels[:int(width*inset)],
	}
}

// A nil destination keeps the live window position while the user drags.
func (w *window) present(h win.HWND, s *surface, frame *rect) bool {
	src := win.POINT{}
	var dst *win.POINT
	if frame != nil {
		dst = &win.POINT{X: frame.left, Y: frame.top}
	}
	blend := [4]byte{0, 0, 255, 1} // AC_SRC_OVER, flags, constant alpha, AC_SRC_ALPHA
	const ulwAlpha = 2
	if w.lastSize == s.size && w.lastPixels != nil {
		// Timer ticks only touch the strip. A new surface may also change
		// the lyrics, so compare against the last successful submission.
		current := s.pixels
		if frame == nil {
			current = s.strip
		}
		r := changedBounds(w.lastPixels, current, s.size.CX)
		if r.width() <= 0 {
			return true
		}
		dirty := win.RECT{Left: r.left, Top: r.top, Right: r.right, Bottom: r.bottom}
		info := layeredInfo{dest: dst, size: &s.size, srcDC: s.dc, src: &src, blend: &blend, flags: ulwAlpha, dirty: &dirty}
		info.cbSize = uint32(unsafe.Sizeof(info))
		ok, _, _ := updateLayeredWindowIndirect.Call(uintptr(h), uintptr(unsafe.Pointer(&info)))
		if ok != 0 {
			copy(w.lastPixels, current)
			return true
		}
	}
	// Full update for first display, resizing, or a failed partial update.
	ok, _, _ := updateLayeredWindow.Call(uintptr(h), 0, uintptr(unsafe.Pointer(dst)),
		uintptr(unsafe.Pointer(&s.size)), uintptr(s.dc), uintptr(unsafe.Pointer(&src)), 0,
		uintptr(unsafe.Pointer(&blend)), ulwAlpha)
	if ok != 0 {
		w.lastSize = s.size
		w.lastPixels = append(w.lastPixels[:0], s.pixels...)
	}
	return ok != 0
}
