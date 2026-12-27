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

// Compute thickness in device pixels without rounding either the font or the
// radius. At 125% scaling sizes 29 and 30 give 1.45px and 1.50px.
func (dpi scale) strokeRadius(fontSize int32) float64 {
	return max(1.0, float64(fontSize)*0.04) * float64(dpi) / 96
}

// Box-filter the high-resolution white-on-black DIB. Even if the font driver
// returns a binary mask, angled edges retain fractional pixel coverage.
func downsample(src []pixel, width, height, samples int) []byte {
	dst := make([]byte, width*height)
	stride := width * samples
	count := samples * samples
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			sum := 0
			start := y*samples*stride + x*samples
			for dy := 0; dy < samples; dy++ {
				row := start + dy*stride
				for _, p := range src[row : row+samples] {
					sum += int(p.g)
				}
			}
			dst[y*width+x] = byte((sum + count/2) / count)
		}
	}
	return dst
}

// A circular dilation with a one-pixel coverage ramp. For a source edge
// with coverage a, a sample d pixels away covers clamp(a + radius - d, 0, 1).
// Precompute the distance terms once and only expand contour pixels.
func outline(mask []byte, width int, radius float64) []byte {
	type tap struct{ dx, dy, delta int }
	var kernel []tap
	limit := int(math.Ceil(radius))
	for dy := -limit; dy <= limit; dy++ {
		for dx := -limit; dx <= limit; dx++ {
			delta := int(math.Round(255 * (radius - math.Hypot(float64(dx), float64(dy)))))
			if delta > -255 && (dx != 0 || dy != 0) {
				kernel = append(kernel, tap{dx, dy, delta})
			}
		}
	}
	edge := append([]byte(nil), mask...)
	height := len(mask) / width
	for i, a := range mask {
		if a == 0 {
			continue
		}
		x, y := i%width, i/width
		if a == 255 && x > 0 && x+1 < width && y > 0 && y+1 < height &&
			mask[i-1] == 255 && mask[i+1] == 255 && mask[i-width] == 255 && mask[i+width] == 255 {
			continue
		}
		for _, offset := range kernel {
			col, row := x+offset.dx, y+offset.dy
			if uint(col) >= uint(width) || uint(row) >= uint(height) {
				continue
			}
			j := row*width + col
			if coverage := int(a) + offset.delta; coverage > int(edge[j]) {
				edge[j] = byte(min(255, coverage))
			}
		}
	}
	return edge
}

type lyricMask struct {
	fill, edge []byte
}

func changedBounds(previous, current []pixel, width int32) rect {
	r := rect{left: width, top: int32(len(current)) / width}
	for i, p := range current {
		if p != previous[i] {
			x, y := int32(i)%width, int32(i)/width
			r.left, r.top = min(r.left, x), min(r.top, y)
			r.right, r.bottom = max(r.right, x+1), max(r.bottom, y+1)
		}
	}
	return r
}

func fillRound(pixels []pixel, width int32, r rect, radius int32, ink pixel, alpha byte) {
	height := int32(len(pixels)) / width
	radius = max(0, min(radius, r.width()/2, r.height()/2))
	for y := max(0, r.top); y < min(height, r.bottom); y++ {
		dy := radius - min(y-r.top, r.bottom-1-y)
		for x := max(0, r.left); x < min(width, r.right); x++ {
			dx := radius - min(x-r.left, r.right-1-x)
			a := alpha
			if dx > 0 && dy > 0 {
				// Sample at pixel centers with a one-pixel coverage ramp.
				d := math.Hypot(float64(dx)-0.5, float64(dy)-0.5)
				coverage := min(1, max(0, float64(radius)+0.5-d))
				a = byte(math.Round(float64(alpha) * coverage))
			}
			pixels[y*width+x] = over(pixels[y*width+x], ink, a)
		}
	}
}

func compose(pixels []pixel, width int32, bar toolbar, glyphs lyricMask, opacity float64, stroke pixel, hover bool, highlight button) {
	start := min(len(pixels), int(width*bar.px(toolbarInset)))
	// Fully transparent layered pixels are skipped by Windows hit testing.
	// Keep the whole surface selectable even when no lyric is being shown.
	bg := pixel{a: max(1, byte(math.Round(opacity*255/100)))}
	for i := range pixels[start:] {
		pixels[start+i] = over(over(bg, stroke, glyphs.edge[i]), white, glyphs.fill[i])
	}
	mask := make([]byte, start)
	for i := range pixels[:start] {
		mask[i] = byte((uint32(pixels[i].g)*224 + 127) / 255)
		pixels[i] = pixel{a: 1}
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
		drawIcon(mask, width, box, b, b == highlight, bar.scale)
	}
	for i, a := range mask {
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
