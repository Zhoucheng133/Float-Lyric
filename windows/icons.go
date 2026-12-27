package main

import "math"

// Stroke the same centered paths as AppKit into the toolbar's coverage mask.
// Use the distance to each segment for a one-pixel antialiasing transition.
func drawIcon(mask []byte, width int32, box rect, b button, highlighted bool, dpi scale) {
	cx, cy := float64(box.left+box.right)/2, float64(box.top+box.bottom)/2
	scale := float64(dpi) / 96
	opacity := 224.0
	if highlighted {
		opacity = 255
	}
	height := int32(len(mask)) / width
	line := func(x1, y1, x2, y2 float64) {
		x1, y1 = cx+x1*scale, cy+y1*scale
		x2, y2 = cx+x2*scale, cy+y2*scale
		dx, dy := x2-x1, y2-y1
		lengthSquared := dx*dx + dy*dy
		r := 0.85*scale + 0.5
		left, right := max(0, int32(min(x1, x2)-r)), min(width, int32(math.Ceil(max(x1, x2)+r)))
		top, bottom := max(0, int32(min(y1, y2)-r)), min(height, int32(math.Ceil(max(y1, y2)+r)))
		for y := top; y < bottom; y++ {
			for x := left; x < right; x++ {
				px, py := float64(x)+0.5-x1, float64(y)+0.5-y1
				t := min(1, max(0, (px*dx+py*dy)/lengthSquared))
				coverage := min(1, max(0, r-math.Hypot(px-t*dx, py-t*dy)))
				i := y*width + x
				mask[i] = max(mask[i], byte(math.Round(coverage*opacity)))
			}
		}
	}
	switch b {
	case larger, darker:
		line(0, -5.5, 0, 5.5)
		fallthrough
	case smaller, dimmer:
		line(-5.5, 0, 5.5, 0)
	case closeButton:
		line(-4.5, -4.5, 4.5, 4.5)
		line(-4.5, 4.5, 4.5, -4.5)
	case centerButton:
		line(0, -7, 0, 7)
		for _, s := range []float64{-1, 1} {
			line(9*s, 0, 3*s, 0)
			line(6*s, -3, 3*s, 0)
			line(6*s, 3, 3*s, 0)
		}
	case lockButton, unlockButton:
		arc := func(x, y, r, from, to float64) {
			point := func(deg float64) (float64, float64) {
				s, c := math.Sincos(deg * math.Pi / 180)
				return x + r*c, y + r*s
			}
			x1, y1 := point(from)
			for a := from; a < to; a += 10 {
				x2, y2 := point(a + 10)
				line(x1, y1, x2, y2)
				x1, y1 = x2, y2
			}
		}
		line(-4, -1, 4, -1)
		line(-4, 7, 4, 7)
		line(-6, 1, -6, 5)
		line(6, 1, 6, 5)
		arc(-4, 1, 2, 180, 270)
		arc(4, 1, 2, 270, 360)
		arc(-4, 5, 2, 90, 180)
		arc(4, 5, 2, 0, 90)
		line(0, 2.5, 0, 3.5)
		line(-3.5, -1, -3.5, -3.5)
		if b == lockButton {
			arc(0, -3.5, 3.5, 180, 360)
			line(3.5, -3.5, 3.5, -1)
		} else {
			arc(0, -3.5, 3.5, 180, 340)
		}
	}
}
