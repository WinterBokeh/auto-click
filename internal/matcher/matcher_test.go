package matcher

import (
	"image"
	"image/color"
	"image/png"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
)

func randomGray(w, h int, seed int64) *Gray {
	r := rand.New(rand.NewSource(seed))
	g := NewGray(w, h)
	for i := range g.Px {
		g.Px[i] = uint8(r.Intn(256))
	}
	return g
}

func patch(g *Gray, x0, y0, w, h int) *Gray {
	out := NewGray(w, h)
	for y := 0; y < h; y++ {
		copy(out.Px[y*w:(y+1)*w], g.Px[(y0+y)*g.W+x0:(y0+y)*g.W+x0+w])
	}
	return out
}

func TestMatchFindsPosition(t *testing.T) {
	frameGray := randomGray(400, 300, 1)
	const tx, ty, tw, th = 173, 91, 60, 32
	tpl := newTemplate("tpl.png", patch(frameGray, tx, ty, tw, th))
	frame := NewFrameFromGray(frameGray)

	res := frame.Match(tpl, 0.9)
	if !res.Found {
		t.Fatalf("expected match, score=%v", res.Score)
	}
	if res.X != tx || res.Y != ty {
		t.Fatalf("position = (%d,%d), want (%d,%d)", res.X, res.Y, tx, ty)
	}
	if res.Score < 0.99 {
		t.Fatalf("score = %v, want >= 0.99", res.Score)
	}
	if res.W != tw || res.H != th {
		t.Fatalf("size = (%d,%d), want (%d,%d)", res.W, res.H, tw, th)
	}
}

func TestMatchInvariantToBrightness(t *testing.T) {
	frameGray := randomGray(500, 320, 2)
	const tx, ty, tw, th = 231, 57, 48, 40
	tpl := newTemplate("tpl.png", patch(frameGray, tx, ty, tw, th))

	shifted := NewGray(frameGray.W, frameGray.H)
	for i, v := range frameGray.Px {
		n := int(v) + 30
		if n > 255 {
			n = 255
		}
		shifted.Px[i] = uint8(n)
	}

	res := NewFrameFromGray(shifted).Match(tpl, 0.9)
	if !res.Found {
		t.Fatalf("expected match under brightness shift, score=%v", res.Score)
	}
	if res.X != tx || res.Y != ty {
		t.Fatalf("position = (%d,%d), want (%d,%d)", res.X, res.Y, tx, ty)
	}
}

func TestMatchRejectsAbsentTemplate(t *testing.T) {
	frameGray := randomGray(320, 240, 3)
	other := randomGray(50, 30, 4)
	tpl := newTemplate("tpl.png", other)

	res := NewFrameFromGray(frameGray).Match(tpl, 0.7)
	if res.Found {
		t.Fatalf("unexpected match, score=%v at (%d,%d)", res.Score, res.X, res.Y)
	}
	if res.Score > 0.7 {
		t.Fatalf("score = %v, want <= 0.7", res.Score)
	}
}

func TestMatchSmallTemplateFallback(t *testing.T) {
	frameGray := randomGray(160, 120, 5)
	const tx, ty = 77, 43
	tpl := newTemplate("tiny.png", patch(frameGray, tx, ty, 6, 6))
	frame := NewFrameFromGray(frameGray)
	if frame.l2 != nil && tpl.coarse != nil {
		t.Fatalf("expected no coarse level for 6x6 template")
	}
	res := frame.Match(tpl, 0.95)
	if !res.Found || res.X != tx || res.Y != ty {
		t.Fatalf("got found=%v pos=(%d,%d) score=%v, want (%d,%d)", res.Found, res.X, res.Y, res.Score, tx, ty)
	}
}

func TestLoadTemplateScalesToLogicalSize(t *testing.T) {
	src := randomGray(120, 80, 6)
	img := image.NewRGBA(image.Rect(0, 0, src.W, src.H))
	for y := 0; y < src.H; y++ {
		for x := 0; x < src.W; x++ {
			v := src.At(x, y)
			img.SetRGBA(x, y, color.RGBA{R: v, G: v, B: v, A: 255})
		}
	}
	path := filepath.Join(t.TempDir(), "tpl.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	f.Close()

	tpl, err := LoadTemplate(path, 2)
	if err != nil {
		t.Fatal(err)
	}
	if tpl.W != 60 || tpl.H != 40 {
		t.Fatalf("logical size = %dx%d, want 60x40", tpl.W, tpl.H)
	}
}

func BenchmarkMatch(b *testing.B) {
	frameGray := randomGray(1600, 900, 7)
	templates := make([]*Template, 3)
	for i := range templates {
		templates[i] = newTemplate("t", patch(frameGray, 103+i*300, 203+i*100, 64, 36))
	}
	frame := NewFrameFromGray(frameGray)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, tpl := range templates {
			frame.Match(tpl, 0.7)
		}
	}
}
