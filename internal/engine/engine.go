// Package engine 负责主循环：定位窗口、截屏、按规则匹配、执行点击。
package engine

import (
	"context"
	"fmt"
	"image"
	"image/draw"
	"time"

	"auto-click/internal/applog"
	"auto-click/internal/click"
	"auto-click/internal/config"
	"auto-click/internal/matcher"
	"auto-click/internal/window"
)

// Deps 是引擎依赖的外部动作，便于在测试中替换。
type Deps struct {
	ListWindows    func() ([]window.Info, error)
	DisplayBounds  func(displayID uint32) (window.Rect, error)
	CaptureDisplay func(displayID uint32) (image.Image, error)
	Click          func(x, y int)
	Activate       func(pid int)
	Now            func() time.Time
}

type resolvedRule struct {
	cfg       config.Rule
	templates []*matcher.Template
	threshold float64
	lastClick time.Time
}

type Engine struct {
	cfg     *config.Config
	log     *applog.Logger
	deps    Deps
	rules   []resolvedRule
	cache   map[string]*matcher.Template
	dryRun  bool
	once    bool
	lastGap time.Time
}

func New(cfg *config.Config, log *applog.Logger, deps Deps, dryRun, once bool) (*Engine, error) {
	if deps.Now == nil {
		deps.Now = time.Now
	}
	e := &Engine{cfg: cfg, log: log, deps: deps, cache: make(map[string]*matcher.Template), dryRun: dryRun, once: once}

	rawRules, err := cfg.EffectiveRules()
	if err != nil {
		return nil, err
	}
	for _, rule := range rawRules {
		threshold := cfg.Threshold
		if rule.Threshold != nil {
			threshold = *rule.Threshold
		}
		rr := resolvedRule{cfg: rule, threshold: threshold}
		for _, name := range rule.Templates {
			tpl, err := e.loadTemplate(name)
			if err != nil {
				return nil, err
			}
			rr.templates = append(rr.templates, tpl)
		}
		e.rules = append(e.rules, rr)
	}
	if cfg.Scenario != nil {
		for _, step := range cfg.Scenario.Steps {
			var name string
			switch step.Kind() {
			case "wait":
				name = step.Wait.Template
			case "click":
				name = step.Click.Template
			}
			if name == "" {
				continue
			}
			if _, err := e.loadTemplate(name); err != nil {
				return nil, err
			}
		}
	}
	return e, nil
}

func (e *Engine) loadTemplate(name string) (*matcher.Template, error) {
	path := e.cfg.TemplatePath(name)
	if tpl, ok := e.cache[path]; ok {
		return tpl, nil
	}
	tpl, err := matcher.LoadTemplate(path, e.cfg.TemplateScale)
	if err != nil {
		return nil, err
	}
	e.cache[path] = tpl
	return tpl, nil
}

func (e *Engine) Run(ctx context.Context) error {
	if e.cfg.Scenario != nil {
		return e.runScenario(ctx)
	}
	return e.runRules(ctx)
}

func (e *Engine) runRules(ctx context.Context) error {
	for {
		if err := ctx.Err(); err != nil {
			return nil
		}
		clicked, err := e.tick(ctx)
		if err != nil {
			return err
		}
		if e.once {
			if !clicked {
				e.log.Infof("未匹配到任何规则")
			}
			return nil
		}
		if err := sleepCtx(ctx, e.cfg.RefreshInterval.Duration()); err != nil {
			return nil
		}
	}
}

func (e *Engine) tick(ctx context.Context) (bool, error) {
	start := time.Now()
	obs, err := e.observe()
	if err != nil {
		return false, err
	}
	if obs == nil {
		return false, nil
	}
	e.log.Debugf("截屏+预处理耗时 %s", time.Since(start))

	now := e.deps.Now()
	for i := range e.rules {
		rule := &e.rules[i]
		if rule.cfg.Cooldown.Duration() > 0 && !rule.lastClick.IsZero() &&
			now.Sub(rule.lastClick) < rule.cfg.Cooldown.Duration() {
			continue
		}
		for _, tpl := range rule.templates {
			res := obs.frame.Match(tpl, rule.threshold)
			if !res.Found {
				e.log.Debugf("规则 %s 模板 %s 未命中（相似度 %.3f）", rule.cfg.Name, tpl.Name, res.Score)
				continue
			}
			px, py := click.RandomPoint(
				obs.info.Bounds.X+res.X,
				obs.info.Bounds.Y+res.Y,
				res.W, res.H,
				e.cfg.Click.Sigma,
			)
			e.log.Infof("规则 %s 命中 %s（相似度 %.3f），点击 (%d, %d)", rule.cfg.Name, tpl.Name, res.Score, px, py)
			if !e.dryRun {
				e.deps.Click(px, py)
			}
			rule.lastClick = now
			return true, nil
		}
	}
	return false, nil
}

type observation struct {
	info  window.Info
	frame *matcher.Frame
}

// observe 完成窗口定位、前台检查、截屏和灰度金字塔构建。
// 返回 (nil, nil) 表示本轮应跳过（例如目标不在前台）。
func (e *Engine) observe() (*observation, error) {
	infos, err := e.deps.ListWindows()
	if err != nil {
		return nil, fmt.Errorf("枚举窗口: %w", err)
	}
	if len(infos) == 0 {
		return nil, fmt.Errorf("没有可见窗口（请检查屏幕录制权限）")
	}
	candidates := window.Filter(infos, e.cfg.App.Name, e.cfg.App.WindowTitle)
	if len(candidates) == 0 {
		return nil, fmt.Errorf("未找到应用 %q 的窗口，可用 `auto-click windows` 查看候选", e.cfg.App.Name)
	}
	info := candidates[0]

	if e.cfg.App.ForegroundRequired() && infos[0].PID != info.PID {
		if e.cfg.App.Activate {
			if e.deps.Activate != nil {
				e.deps.Activate(info.PID)
			}
			return nil, nil
		}
		if time.Since(e.lastGap) > 5*time.Second {
			e.lastGap = time.Now()
			e.log.Warnf("目标窗口不在前台，已暂停（切换到游戏，或在配置中开启 app.activate）")
		}
		return nil, nil
	}

	img, err := e.deps.CaptureDisplay(info.DisplayID)
	if err != nil {
		return nil, err
	}
	disp, err := e.deps.DisplayBounds(info.DisplayID)
	if err != nil {
		return nil, err
	}
	rel := image.Rect(
		info.Bounds.X-disp.X,
		info.Bounds.Y-disp.Y,
		info.Bounds.X-disp.X+info.Bounds.W,
		info.Bounds.Y-disp.Y+info.Bounds.H,
	)
	if rel.Min.X < 0 || rel.Min.Y < 0 || rel.Max.X > img.Bounds().Dx() || rel.Max.Y > img.Bounds().Dy() {
		return nil, fmt.Errorf("窗口不完全位于显示器内，请移动窗口后重试")
	}
	cropped := crop(img, rel)
	frame := matcher.NewFrame(cropped, info.Bounds.W, info.Bounds.H)
	return &observation{info: info, frame: frame}, nil
}

func crop(img image.Image, r image.Rectangle) image.Image {
	if rgba, ok := img.(*image.RGBA); ok {
		return rgba.SubImage(r)
	}
	dst := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(dst, dst.Bounds(), img, r.Min, draw.Src)
	return dst
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
