package main

import (
	"math"
	"testing"
	"time"
)

func TestRestorePlacement(t *testing.T) {
	work := rect{-1920, -300, 0, 780}
	for _, dpi := range []scale{96, 120, 144, 192} {
		saved := placement{true, -953, -120}
		frame := dpi.frame(30, work, saved.anchor())
		if got := frame.placement(saved.locked); got != saved {
			t.Fatalf("dpi %d: got %+v, want %+v", dpi, got, saved)
		}
		edge := placement{false, -10, 750}
		clamped := dpi.frame(30, work, edge.anchor())
		if clamped.right != work.right || clamped.bottom != work.bottom {
			t.Fatal(clamped)
		}
	}
}

func TestFade(t *testing.T) {
	original := []pixel{{a: 1}, {b: 27, g: 23, r: 22, a: 174}, white}
	dst := make([]pixel, len(original))
	for _, test := range []struct {
		ms    time.Duration
		alpha byte
	}{{0, 0}, {90, 191}, {180, 255}, {500, 255}} {
		alpha := fadeAlpha(0, 255, test.ms*time.Millisecond)
		if alpha != test.alpha {
			t.Fatal(test, alpha)
		}
		fadeStrip(dst, original, alpha)
		for i, p := range dst {
			if p.a == 0 || max(p.b, p.g, p.r) > p.a {
				t.Fatal("invalid alpha", p)
			}
			if alpha == 0 && p != (pixel{a: 1}) {
				t.Fatal("not hidden", p)
			}
			if alpha == 255 && p != original[i] {
				t.Fatal("not fully visible", p)
			}
		}
	}
}

func TestFadeOutAndReentry(t *testing.T) {
	if fadeAlpha(255, 0, 90*time.Millisecond) != 64 || fadeAlpha(255, 0, 180*time.Millisecond) != 0 {
		t.Fatal("fade-out must reach zero over 180ms")
	}
	partial := fadeAlpha(0, 255, 60*time.Millisecond)
	if fadeAlpha(partial, 0, 0) != partial {
		t.Fatal("exit reset the current alpha")
	}
	dimmed := fadeAlpha(partial, 0, 50*time.Millisecond)
	if dimmed == 0 || dimmed >= partial || fadeAlpha(dimmed, 255, 0) != dimmed {
		t.Fatal("re-entry must continue at the last displayed alpha")
	}
	if fadeAlpha(dimmed, 255, 180*time.Millisecond) != 255 {
		t.Fatal("re-entry failed")
	}
}

func TestFrame(t *testing.T) {
	work := rect{-1920, 0, 0, 1080}
	dpi := scale(96)
	frame := dpi.frame(30, work, rect{})
	if frame != (rect{-1359, 910, -561, 1040}) {
		t.Fatal(frame)
	}
	// A drag to a secondary monitor must survive subsequent resizes.
	dragged := rect{-1575, 350, -777, 480}
	next := dpi.frame(31, work, dragged)
	if next != (rect{-1587, 350, -764, 482}) {
		t.Fatal(next)
	}
	if got := dragged.centered(work); got != (rect{-1359, 350, -561, 480}) {
		t.Fatal(got)
	}
	if got := dpi.frame(120, work, rect{-400, -80, 248, 40}); got != (rect{-1920, 0, 0, 310}) {
		t.Fatal(got)
	}
	large := scale(144).frame(30, work, rect{})
	if large.width() != 1197 || large.height() != 195 {
		t.Fatal(large)
	}
}

func TestControls(t *testing.T) {
	for _, dpi := range []scale{96, 120, 144, 192} {
		frame := dpi.frame(12, rect{0, 0, 1920, 1080}, rect{})
		bar := dpi.bar(frame.width(), false)
		locked := dpi.bar(frame.width(), true)
		for _, b := range buttons {
			x, y := bar.x+dpi.px(int32(b)+14), bar.y+dpi.px(32)
			if got := bar.hit(x, y); got != b {
				t.Fatalf("dpi=%d want %d got %d", dpi, b, got)
			}
			if bar.hit(x, bar.y+dpi.px(8)) != none {
				t.Fatal("localized label must not act as a button")
			}
			if locked.hit(x, y) != none {
				t.Fatal("locked toolbar still responds to", b)
			}
		}
		if locked.hit(frame.width()/2, dpi.px(28)) != unlockButton {
			t.Fatal("missing unlock button")
		}
		if bar.hit(frame.width()/2, dpi.px(66)) != none {
			t.Fatal("lyric area must allow dragging")
		}
	}
	s := settings{30, 50}
	s.adjust(larger)
	s.adjust(dimmer)
	if s != (settings{31, 45}) {
		t.Fatal(s)
	}
	for range 150 {
		s.adjust(larger)
		s.adjust(darker)
	}
	if s != (settings{120, 100}) {
		t.Fatal(s)
	}
	for range 150 {
		s.adjust(smaller)
		s.adjust(dimmer)
	}
	if s != (settings{12, 0}) {
		t.Fatal(s)
	}
}

func TestCoverage(t *testing.T) {
	if got := over(pixel{}, white, 128); got != (pixel{128, 128, 128, 128}) {
		t.Fatal(got)
	}
	if got := over(pixel{a: 128}, rgb(0, 0, 0), 255); got != (pixel{a: 255}) {
		t.Fatal(got)
	}
	if got := over(pixel{a: 128}, rgb(24, 144, 255), 128); got != (pixel{128, 72, 12, 192}) {
		t.Fatal(got)
	}
}

func TestLayeredSurface(t *testing.T) {
	const w, h = 648, 120
	for _, op := range []float64{0, 50, 100} {
		for _, hover := range []bool{false, true} {
			pixels := make([]pixel, w*h)
			center := 88*w + w/2
			fill := make([]byte, w*(h-toolbarInset))
			fill[center-w*toolbarInset] = 255
			fill[center-w*toolbarInset+1] = 128
			glyphs := lyricMask{fill, outline(fill, w, scale(96).strokeRadius(30))}
			compose(pixels, w, scale(96).bar(w, false), glyphs, op, rgb(0, 0, 0), hover, closeButton)
			if pixels[toolbarInset*w].a != map[float64]byte{0: 1, 50: 128, 100: 255}[op] {
				t.Fatalf("opacity %v: %v", op, pixels[toolbarInset*w])
			}
			if pixels[center-1] != (pixel{a: 255}) || pixels[center] != white || pixels[center+1] != (pixel{128, 128, 128, 255}) {
				t.Fatal("incorrect stroke or fill")
			}
			for i, p := range pixels {
				if p.a == 0 || max(p.b, p.g, p.r) > p.a {
					t.Fatalf("invalid layer pixel %d: %v", i, p)
				}
			}
		}
	}
}

func TestRoundedCoverage(t *testing.T) {
	for _, dpi := range []scale{96, 120, 144, 192} {
		n := dpi.px(32)
		p := make([]pixel, n*n)
		fillRound(p, n, rect{0, 0, n, n}, dpi.px(10), white, 173)
		partial := false
		for i, v := range p {
			if v != p[len(p)-1-i] || v != p[(int32(i)%n)*n+int32(i)/n] || v.r != v.a {
				t.Fatalf("asymmetric or invalid corner at %d dpi, pixel %d", dpi, i)
			}
			partial = partial || v.a > 0 && v.a < 173
		}
		if !partial || p[0].a != 0 || p[n/2].a != 173 {
			t.Fatalf("missing rounded coverage at %d dpi", dpi)
		}
	}
}

func TestFadeDirtyBounds(t *testing.T) {
	const w, h = 648, 120
	bar := scale(96).bar(w, false)
	p := make([]pixel, w*h)
	mask := make([]byte, w*(h-toolbarInset))
	compose(p, w, bar, lyricMask{mask, mask}, 50, white, true, none)
	strip := p[:w*toolbarInset]
	original := append([]pixel(nil), strip...)
	prev := append([]pixel(nil), p...)
	for _, a := range []byte{128, 0, 64, 255} {
		fadeStrip(strip, original, a)
		r := changedBounds(prev, p, w)
		if r.width() <= 0 || r.bottom > toolbarInset || r != changedBounds(prev, strip, w) {
			t.Fatalf("unexpected fade bounds %+v", r)
		}
		copy(prev, p)
	}
	if changedBounds(prev, p, w).width() > 0 {
		t.Fatal("unchanged frame marked dirty")
	}
}

func TestToolbarPixels(t *testing.T) {
	const w, h = 648, 120
	for _, locked := range []bool{false, true} {
		bar := scale(96).bar(w, locked)
		pixels := make([]pixel, w*h)
		empty := make([]byte, w*(h-toolbarInset))
		compose(pixels, w, bar, lyricMask{empty, empty}, 0, white, true, none)
		if locked {
			for i, p := range pixels {
				x, y := i%w, i/w
				if (x < w/2-16 || x >= w/2+16 || y < 12 || y >= 44) && p.a != 1 {
					t.Fatalf("unexpected pixel outside unlock button at %d,%d", x, y)
				}
			}
		} else if a := pixels[12*w+bar.x+10].a; a < 172 || a > 175 {
			t.Fatalf("toolbar alpha %d", a)
		}
		for _, b := range bar.controls() {
			box := bar.buttonRect(b)
			first, last := box.bottom, box.top
			for y := box.top; y < box.bottom; y++ {
				for x := box.left; x < box.right; x++ {
					if pixels[y*w+x].a > 210 {
						first = min(first, y)
						last = max(last, y)
					}
				}
			}
			if first > last || first+last+1 != box.top+box.bottom {
				t.Fatalf("missing or misaligned icon %d: %d..%d", b, first, last)
			}
		}
	}
}

func TestOutlineDoesNotWrapRows(t *testing.T) {
	mask := make([]byte, 15)
	mask[4] = 255
	out := outline(mask, 5, 2)
	for i, a := range out {
		if i%5 < 2 && a != 0 {
			t.Fatal(out)
		}
	}
	if out[2] != 255 || out[14] != 255 || out[12] == 0 || out[12] >= out[13] || out[13] == 255 {
		t.Fatalf("expected rounded antialiased corner, got %v", out)
	}
}

func TestFractionalStroke(t *testing.T) {
	// Measure the extra ink across a straight edge, independent of the font
	// installed on the machine running the test.
	const width = 40
	mask := make([]byte, width)
	mask[0] = 255
	for _, dpi := range []scale{96, 120, 144, 168, 192, 240, 288} {
		previous := 0.0
		for size := int32(12); size <= 120; size++ {
			edge := outline(mask, width, dpi.strokeRadius(size))
			thickness := 0.0
			for _, value := range edge[1:] {
				thickness += float64(value) / 255
			}
			want := float64(max(size, 25)) * float64(dpi) / 2400
			if math.Abs(thickness-want) > 0.5/255+1e-9 {
				t.Fatalf("dpi=%d size=%d thickness=%f want=%f", dpi, size, thickness, want)
			}
			if size > 12 && (thickness < previous || thickness-previous > float64(dpi)/2400+1.0/255) {
				t.Fatalf("stroke jumped at dpi=%d size=%d: %f -> %f", dpi, size, previous, thickness)
			}
			if dpi == 120 && (size == 29 || size == 30) {
				t.Logf("125%%, size %d: %.3fpx of stroke coverage", size, thickness)
			}
			previous = thickness
		}
	}
}

func TestDownsampleDiagonal(t *testing.T) {
	// Deliberately use a binary source to simulate system font smoothing off.
	const width, height, samples = 3, 2, 4
	src := make([]pixel, width*height*samples*samples)
	for y := 0; y < height*samples; y++ {
		for x := 0; x < width*samples; x++ {
			if x > y {
				src[y*width*samples+x] = white
			}
		}
	}
	got := downsample(src, width, height, samples)
	want := []byte{96, 255, 255, 0, 96, 255}
	for i, v := range got {
		if v != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
}
