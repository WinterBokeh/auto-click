package engine

import (
	"context"
	"fmt"
	"time"

	"auto-click/internal/click"
	"auto-click/internal/matcher"
)

const (
	defaultWaitTimeout  = 30 * time.Second
	defaultClickTimeout = 15 * time.Second
)

func (e *Engine) runScenario(ctx context.Context) error {
	sc := e.cfg.Scenario
	e.log.Infof("开始情景 %q，共 %d 步（循环=%v）", sc.Name, len(sc.Steps), sc.Loop)
	for {
		for i, step := range sc.Steps {
			if err := ctx.Err(); err != nil {
				return nil
			}
			idx := fmt.Sprintf("%d/%d", i+1, len(sc.Steps))
			switch step.Kind() {
			case "sleep":
				d := step.Sleep.Duration()
				e.log.Infof("步骤 %s: 等待 %s", idx, d)
				if err := sleepCtx(ctx, d); err != nil {
					return nil
				}
			case "wait":
				name := step.Wait.Template
				e.log.Infof("步骤 %s: 等待出现 %s", idx, name)
				if _, _, _, err := e.waitFor(ctx, name, step.Wait.Threshold,
					timeoutOr(step.Wait.Timeout.Duration(), defaultWaitTimeout)); err != nil {
					return err
				}
			case "click":
				name := step.Click.Template
				e.log.Infof("步骤 %s: 等待并点击 %s", idx, name)
				obs, tpl, res, err := e.waitFor(ctx, name, step.Click.Threshold,
					timeoutOr(step.Click.Timeout.Duration(), defaultClickTimeout))
				if err != nil {
					return err
				}
				e.clickResult(obs, tpl, res)
			}
		}
		if !sc.Loop {
			e.log.Infof("情景 %q 执行完成", sc.Name)
			return nil
		}
	}
}

func (e *Engine) waitFor(ctx context.Context, name string, thresholdOverride *float64, timeout time.Duration) (*observation, *matcher.Template, matcher.Result, error) {
	tpl, err := e.loadTemplate(name)
	if err != nil {
		return nil, nil, matcher.Result{}, err
	}
	threshold := e.cfg.Threshold
	if thresholdOverride != nil {
		threshold = *thresholdOverride
	}
	deadline := time.Now().Add(timeout)
	for {
		if err := ctx.Err(); err != nil {
			return nil, nil, matcher.Result{}, err
		}
		obs, err := e.observe()
		if err != nil {
			return nil, nil, matcher.Result{}, err
		}
		if obs != nil {
			res := obs.frame.Match(tpl, threshold)
			if res.Found {
				return obs, tpl, res, nil
			}
			e.log.Debugf("等待 %s 中（相似度 %.3f）", name, res.Score)
		}
		if time.Now().After(deadline) {
			return nil, nil, matcher.Result{}, fmt.Errorf("等待模板 %s 超时（%s）", name, timeout)
		}
		if err := sleepCtx(ctx, e.cfg.RefreshInterval.Duration()); err != nil {
			return nil, nil, matcher.Result{}, err
		}
	}
}

func (e *Engine) clickResult(obs *observation, tpl *matcher.Template, res matcher.Result) {
	px, py := click.RandomPoint(
		obs.info.Bounds.X+res.X,
		obs.info.Bounds.Y+res.Y,
		res.W, res.H,
		e.cfg.Click.Sigma,
	)
	e.log.Infof("命中 %s（相似度 %.3f），点击 (%d, %d)", tpl.Name, res.Score, px, py)
	if !e.dryRun {
		e.deps.Click(px, py)
	}
}

func timeoutOr(d, def time.Duration) time.Duration {
	if d <= 0 {
		return def
	}
	return d
}
