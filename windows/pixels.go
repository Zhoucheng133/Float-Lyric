package main

import (
	"math"
	"time"
)

// A top-down, premultiplied BGRA pixel for UpdateLayeredWindow.
type pixel struct{ b, g, r, a byte }

func rgb(r, g, b int32) pixel {
	channel := func(v int32) byte { return byte(min(255, max(0, v))) }
	return pixel{channel(b), channel(g), channel(r), 255}
}

var white = rgb(255, 255, 255)

// GDI paints white on black. Its grayscale coverage is independent of the
// desired ink color, including pure black. Apply it exactly once.
func over(dst, ink pixel, coverage byte) pixel {
	if coverage == 0 {
		return dst
	}
	if coverage == 255 {
		return ink
	}
	mix := func(a, b byte) byte {
		return byte((uint32(a)*uint32(255-coverage) + uint32(b)*uint32(coverage) + 127) / 255)
	}
	return pixel{mix(dst.b, ink.b), mix(dst.g, ink.g), mix(dst.r, ink.r), mix(dst.a, ink.a)}
}

// Grow the glyph mask in two passes. Unlike repeated offset text draws this
// also fills the space between the glyph and the edge at large font sizes.
func outline(mask []byte, width, radius int) []byte {
	horizontal := make([]byte, len(mask))
	result := make([]byte, len(mask))
	for i, a := range mask {
		if a == 0 {
			continue
		}
		x := i % width
		for j := i - min(x, radius); j <= i+min(width-1-x, radius); j++ {
			horizontal[j] = max(horizontal[j], a)
		}
	}
	for i, a := range horizontal {
		if a == 0 {
			continue
		}
		for j := i - radius*width; j <= i+radius*width; j += width {
			if j >= 0 && j < len(mask) {
				result[j] = max(result[j], a)
			}
		}
	}
	return result
}

func fillRound(pixels []pixel, width int32, r rect, radius int32, ink pixel, alpha byte) {
	height := int32(len(pixels)) / width
	for y := max(0, r.top); y < min(height, r.bottom); y++ {
		dy := max(0, r.top+radius-y-1, y-(r.bottom-radius))
		for x := max(0, r.left); x < min(width, r.right); x++ {
			dx := max(0, r.left+radius-x-1, x-(r.right-radius))
			if dx*dx+dy*dy <= radius*radius {
				pixels[y*width+x] = over(pixels[y*width+x], ink, alpha)
			}
		}
	}
}

func compose(pixels []pixel, width int32, bar toolbar, s settings, stroke pixel, hover bool, highlight button) {
	start := min(len(pixels), int(width*bar.px(toolbarInset)))
	mask := make([]byte, len(pixels))
	for i, p := range pixels {
		mask[i] = p.g
	}
	// Fully transparent layered pixels are skipped by Windows hit testing.
	// Keep the whole surface selectable even when no lyric is being shown.
	bg := pixel{a: max(1, byte(math.Round(s.opacity*255/100)))}
	radius := max(1, int(math.Round(float64(bar.px(s.fontSize))*0.04)))
	edge := outline(mask[start:], int(width), radius)
	for i, a := range edge {
		pixels[start+i] = over(over(bg, stroke, a), white, mask[start+i])
	}
	for i := range pixels[:start] {
		pixels[i] = pixel{a: 1}
		mask[i] = byte((uint32(mask[i])*224 + 127) / 255)
	}
	if !hover {
		return
	}
	background := bar.box(0, 0, toolbarWidth, 48)
	if bar.locked {
		background = bar.box(int32(unlockButton)-2, 8, 32, 32)
	}
	fillRound(pixels, width, background, bar.px(10), rgb(32, 34, 40), 173)
	if !bar.locked {
		for _, x := range []int32{117, 247} {
			fillRound(pixels, width, bar.box(x, 8, 1, 32), 0, white, 56)
		}
	}
	for _, b := range bar.controls() {
		box := bar.buttonRect(b)
		if b == highlight {
			ink, alpha := white, byte(41)
			if b == closeButton {
				ink, alpha = rgb(255, 59, 48), 204
			}
			fillRound(pixels, width, box, bar.px(7), ink, alpha)
		}
		drawIcon(mask[:start], width, box, b, b == highlight, bar.scale)
	}
	for i, a := range mask[:start] {
		pixels[i] = over(pixels[i], white, a)
	}
}

func fadeAlpha(from, target byte, elapsed time.Duration) byte {
	t := min(1.0, max(0.0, float64(elapsed)/float64(180*time.Millisecond)))
	return byte(math.Round(float64(target) + (float64(from)-float64(target))*(1-t)*(1-t)))
}

// Interpolate premultiplied colors and alpha together, preserving hit testing.
func fadeStrip(dst, original []pixel, alpha byte) {
	for i, p := range original {
		dst[i] = over(pixel{a: 1}, p, alpha)
	}
}
