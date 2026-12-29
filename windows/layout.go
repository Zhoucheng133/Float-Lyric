package main

import "math"

// All dimensions are logical points at 96 DPI. See macos/main.swift.
type scale int32

func (dpi scale) px(n int32) int32 {
	return (n*int32(dpi) + 48) / 96
}

type rect struct{ left, top, right, bottom int32 }

type placement struct {
	locked       bool
	centerX, top int32
}

func (r rect) placement(locked bool) placement {
	return placement{locked, r.left + r.width()/2, r.top}
}

// The top center is invariant under a font size change, unless clamped.
func (p placement) anchor() rect {
	return rect{p.centerX, p.top, p.centerX + 1, p.top + 1}
}

func (r rect) width() int32  { return r.right - r.left }
func (r rect) height() int32 { return r.bottom - r.top }

func (r rect) centered(work rect) rect {
	x := work.left + (work.width()-r.width())/2
	return rect{x, r.top, x + r.width(), r.bottom}
}

func (dpi scale) frame(size int32, work, previous rect) rect {
	w := min(work.width(), dpi.px(max(toolbarWidth+8, 25*size+48)))
	h := min(work.height(), dpi.px(2*size+70))
	cx, top := work.left+work.width()/2, work.bottom-dpi.px(40)-h
	if previous.width() > 0 {
		cx, top = previous.left+previous.width()/2, previous.top
	}
	x := min(max(work.left, cx-w/2), work.right-w)
	y := min(max(work.top, top), work.bottom-h)
	return rect{x, y, x + w, y + h}
}

type button int32

const (
	none         button = 0
	smaller      button = 4
	larger       button = 86
	dimmer       button = 122
	darker       button = 216
	centerButton button = 252
	lockButton   button = 282
	closeButton  button = 312
	unlockButton button = 158
)

var buttons = []button{smaller, larger, dimmer, darker, centerButton, lockButton, closeButton}

type toolbar struct {
	scale
	x, y   int32
	locked bool
}

const toolbarInset = 56
const toolbarWidth = 344

type labels struct {
	font, opacity string
}

func (dpi scale) bar(w int32, locked bool) toolbar {
	return toolbar{dpi, (w - dpi.px(toolbarWidth)) / 2, dpi.px(4), locked}
}

func (bar toolbar) controls() []button {
	if bar.locked {
		return []button{unlockButton}
	}
	return buttons
}

func (bar toolbar) box(x, y, w, h int32) rect {
	return rect{bar.x + bar.px(x), bar.y + bar.px(y), bar.x + bar.px(x+w), bar.y + bar.px(y+h)}
}

func (bar toolbar) buttonRect(b button) rect {
	switch b {
	case smaller, larger, dimmer, darker:
		return bar.box(int32(b), 18, 28, 28)
	default:
		return bar.box(int32(b), 10, 28, 28)
	}
}

func (bar toolbar) hit(x, y int32) button {
	for _, b := range bar.controls() {
		r := bar.buttonRect(b)
		if x >= r.left && x < r.right && y >= r.top && y < r.bottom {
			return b
		}
	}
	return none
}

type settings struct {
	fontSize int32
	opacity  float64
}

func (s *settings) setSize(size int32) { s.fontSize = min(120, max(12, size)) }
func (s *settings) setOpacity(op float64) {
	if math.IsNaN(op) {
		op = 0
	}
	s.opacity = min(100, max(0, op))
}

func (s *settings) adjust(b button) {
	switch b {
	case smaller:
		s.setSize(s.fontSize - 1)
	case larger:
		s.setSize(s.fontSize + 1)
	case dimmer:
		s.setOpacity(math.Round(s.opacity) - 5)
	case darker:
		s.setOpacity(math.Round(s.opacity) + 5)
	}
}
