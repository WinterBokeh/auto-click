package engine

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
	"time"

	"auto-click/internal/applog"
	"auto-click/internal/config"
	"auto-click/internal/window"
)

func randomRGBA(w, h int, seed int64) *image.RGBA {
	r := rand.New(rand.NewSource(seed))
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(r.Intn(256)), G: uint8(r.Intn(256)), B: uint8(r.Intn(256)), A: 255})
		}
	}
	return img
}

func subRGBA(src *image.RGBA, x0, y0, w, h int) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		copy(out.Pix[y*out.Stride:(y+1)*out.Stride], src.Pix[(y0+y)*src.Stride+x0*4:(y0+y)*src.Stride+(x0+w)*4])
	}
	return out
}

func writeTemplatePNG(t *testing.T, path string, logical *image.RGBA, scale int) {
	t.Helper()
	w, h := logical.Bounds().Dx()*scale, logical.Bounds().Dy()*scale
	up := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < logical.Bounds().Dy(); y++ {
		for x := 0; x < logical.Bounds().Dx(); x++ {
			c := logical.RGBAAt(x, y)
			for dy := 0; dy < scale; dy++ {
				for dx := 0; dx < scale; dx++ {
					up.SetRGBA(x*scale+dx, y*scale+dy, c)
				}
			}
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, up); err != nil {
		t.Fatal(err)
	}
}

type fakeEnv struct {
	frame   *image.RGBA
	windows []window.Info
	clicks  []image.Point
	now     time.Time
}

func (f *fakeEnv) deps() Deps {
	return Deps{
		ListWindows: func() ([]window.Info, error) { return f.windows, nil },
		DisplayBounds: func(uint32) (window.Rect, error) {
			return window.Rect{X: 0, Y: 0, W: f.frame.Bounds().Dx(), H: f.frame.Bounds().Dy()}, nil
		},
		CaptureDisplay: func(uint32) (image.Image, error) { return f.frame, nil },
		Click:          func(x, y int) { f.clicks = append(f.clicks, image.Pt(x, y)) },
		Activate:       func(int) {},
		Now:            func() time.Time { return f.now },
	}
}

func setupRuleEnv(t *testing.T, cooldown time.Duration) (*Engine, *fakeEnv, image.Rectangle) {
	t.Helper()
	dir := t.TempDir()
	frame := randomRGBA(240, 160, 42)
	const tx, ty, tw, th = 120, 60, 40, 24
	patch := subRGBA(frame, tx, ty, tw, th)
	writeTemplatePNG(t, filepath.Join(dir, "a.png"), patch, 2)

	cfg := config.Default()
	cfg.App.Name = "TestApp"
	cfg.TemplatesDir = dir
	cfg.RefreshInterval = config.Duration(10 * time.Millisecond)
	cfg.Threshold = 0.8
	cfg.Rules = []config.Rule{{Name: "A", Templates: []string{"a.png"}, Cooldown: config.Duration(cooldown)}}

	env := &fakeEnv{
		frame:   frame,
		now:     time.Unix(1000, 0),
		windows: []window.Info{{PID: 1, Owner: "TestApp", Title: "Game", Bounds: window.Rect{X: 0, Y: 0, W: 240, H: 160}, DisplayID: 1}},
	}
	eng, err := New(cfg, applog.New("error"), env.deps(), false, false)
	if err != nil {
		t.Fatal(err)
	}
	return eng, env, image.Rect(tx, ty, tx+tw, ty+th)
}

func TestTickClicksInsideTemplate(t *testing.T) {
	eng, env, box := setupRuleEnv(t, 0)
	clicked, err := eng.tick(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !clicked {
		t.Fatal("expected a click")
	}
	if len(env.clicks) != 1 {
		t.Fatalf("clicks = %d, want 1", len(env.clicks))
	}
	p := env.clicks[0]
	if !image.Pt(p.X, p.Y).In(box) {
		t.Fatalf("click %v outside template box %v", p, box)
	}
}

func TestCooldownSuppressesRepeatClick(t *testing.T) {
	eng, env, _ := setupRuleEnv(t, time.Second)
	ctx := context.Background()

	if clicked, err := eng.tick(ctx); err != nil || !clicked {
		t.Fatalf("first tick clicked=%v err=%v", clicked, err)
	}
	env.now = env.now.Add(100 * time.Millisecond)
	if clicked, err := eng.tick(ctx); err != nil || clicked {
		t.Fatalf("second tick clicked=%v err=%v, want cooldown skip", clicked, err)
	}
	env.now = env.now.Add(2 * time.Second)
	if clicked, err := eng.tick(ctx); err != nil || !clicked {
		t.Fatalf("third tick clicked=%v err=%v", clicked, err)
	}
	if len(env.clicks) != 2 {
		t.Fatalf("clicks = %d, want 2", len(env.clicks))
	}
}

func TestForegroundGuard(t *testing.T) {
	eng, env, _ := setupRuleEnv(t, 0)
	env.windows = []window.Info{
		{PID: 2, Owner: "Other", Title: "Front", Bounds: window.Rect{W: 50, H: 50}, DisplayID: 1},
		{PID: 1, Owner: "TestApp", Title: "Game", Bounds: window.Rect{W: 240, H: 160}, DisplayID: 1},
	}
	clicked, err := eng.tick(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if clicked || len(env.clicks) != 0 {
		t.Fatalf("expected skip when target in background, clicked=%v", clicked)
	}
}

func TestDryRunDoesNotClick(t *testing.T) {
	dir := t.TempDir()
	frame := randomRGBA(120, 80, 7)
	writeTemplatePNG(t, filepath.Join(dir, "a.png"), subRGBA(frame, 20, 20, 30, 20), 2)

	cfg := config.Default()
	cfg.App.Name = "TestApp"
	cfg.TemplatesDir = dir
	cfg.RefreshInterval = config.Duration(10 * time.Millisecond)
	cfg.Threshold = 0.8

	env := &fakeEnv{frame: frame, now: time.Unix(1000, 0), windows: []window.Info{
		{PID: 1, Owner: "TestApp", Bounds: window.Rect{W: 120, H: 80}, DisplayID: 1},
	}}
	eng, err := New(cfg, applog.New("error"), env.deps(), true, false)
	if err != nil {
		t.Fatal(err)
	}
	clicked, err := eng.tick(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !clicked {
		t.Fatal("expected match in dry-run")
	}
	if len(env.clicks) != 0 {
		t.Fatalf("dry-run clicked %d times", len(env.clicks))
	}
}

func TestScenarioClick(t *testing.T) {
	dir := t.TempDir()
	frame := randomRGBA(200, 120, 9)
	writeTemplatePNG(t, filepath.Join(dir, "a.png"), subRGBA(frame, 80, 40, 36, 22), 2)

	cfg := config.Default()
	cfg.App.Name = "TestApp"
	cfg.TemplatesDir = dir
	cfg.RefreshInterval = config.Duration(10 * time.Millisecond)
	cfg.Threshold = 0.8
	cfg.Scenario = &config.Scenario{
		Name: "test",
		Steps: []config.Step{{
			Click: &config.ClickStep{Template: "a.png", Timeout: config.Duration(2 * time.Second)},
		}},
	}
	env := &fakeEnv{frame: frame, now: time.Unix(1000, 0), windows: []window.Info{
		{PID: 1, Owner: "TestApp", Bounds: window.Rect{W: 200, H: 120}, DisplayID: 1},
	}}
	eng, err := New(cfg, applog.New("error"), env.deps(), false, false)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := eng.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if len(env.clicks) != 1 {
		t.Fatalf("clicks = %d, want 1", len(env.clicks))
	}
}
