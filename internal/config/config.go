// Package config 定义运行的配置结构、默认值和校验规则。
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type AppConfig struct {
	// Name 是目标应用的进程名（kCGWindowOwnerName），精确匹配优先，否则按包含匹配。
	Name string `yaml:"name"`
	// WindowTitle 可选，用于同一个进程有多个窗口时按标题包含匹配。
	WindowTitle string `yaml:"window_title"`
	// Activate 为目标不在前台时是否自动激活，默认 false。
	Activate bool `yaml:"activate"`
	// RequireForeground 默认 true：目标不在前台时跳过本轮，避免点击误投到其他应用。
	RequireForeground *bool `yaml:"require_foreground"`
}

func (a AppConfig) ForegroundRequired() bool {
	return a.RequireForeground == nil || *a.RequireForeground
}

type ClickConfig struct {
	// Sigma 为正态分布标准差（逻辑像素），0 表示点击中心点。
	Sigma float64 `yaml:"sigma"`
	// MoveSleepMS 为移动鼠标后的等待毫秒数。
	MoveSleepMS int `yaml:"move_sleep_ms"`
}

type Rule struct {
	Name      string   `yaml:"name"`
	Templates []string `yaml:"templates"`
	// Threshold 为空时使用全局阈值。
	Threshold *float64 `yaml:"threshold"`
	Cooldown  Duration `yaml:"cooldown"`
}

type WaitStep struct {
	Template  string   `yaml:"template"`
	Timeout   Duration `yaml:"timeout"`
	Threshold *float64 `yaml:"threshold"`
}

type ClickStep struct {
	Template  string   `yaml:"template"`
	Timeout   Duration `yaml:"timeout"`
	Threshold *float64 `yaml:"threshold"`
}

type Step struct {
	Wait  *WaitStep  `yaml:"wait"`
	Click *ClickStep `yaml:"click"`
	Sleep *Duration  `yaml:"sleep"`
}

func (s Step) Kind() string {
	switch {
	case s.Wait != nil:
		return "wait"
	case s.Click != nil:
		return "click"
	case s.Sleep != nil:
		return "sleep"
	default:
		return ""
	}
}

type Scenario struct {
	Name  string `yaml:"name"`
	Loop  bool   `yaml:"loop"`
	Steps []Step `yaml:"steps"`
}

type LogConfig struct {
	Level string `yaml:"level"`
}

type Config struct {
	App             AppConfig   `yaml:"app"`
	RefreshInterval Duration    `yaml:"refresh_interval"`
	TemplateScale   float64     `yaml:"template_scale"`
	TemplatesDir    string      `yaml:"templates_dir"`
	Threshold       float64     `yaml:"threshold"`
	Click           ClickConfig `yaml:"click"`
	Log             LogConfig   `yaml:"log"`
	// Rules 为空时，templates_dir 下的所有图片按文件名字典序组成一条隐式规则。
	Rules    []Rule    `yaml:"rules"`
	Scenario *Scenario `yaml:"scenario"`
}

func Default() *Config {
	requireForeground := true
	return &Config{
		App: AppConfig{
			RequireForeground: &requireForeground,
		},
		RefreshInterval: Duration(500 * time.Millisecond),
		TemplateScale:   2, // macOS QQ 截图默认是 Retina 2x
		TemplatesDir:    "img",
		Threshold:       0.7,
		Click: ClickConfig{
			Sigma:       10,
			MoveSleepMS: 10,
		},
		Log: LogConfig{Level: "info"},
	}
}

// Load 读取配置；path 为空时返回默认配置。allowMissing 为 true 时文件不存在也返回默认配置。
func Load(path string, allowMissing bool) (*Config, error) {
	cfg := Default()
	if path == "" {
		return cfg, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if allowMissing && os.IsNotExist(err) {
			return cfg, nil
		}
		return nil, fmt.Errorf("读取配置文件 %s: %w", path, err)
	}
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("解析配置文件 %s: %w", path, err)
	}
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("配置 %s 无效: %w", path, err)
	}
	return cfg, nil
}

func (c *Config) Validate() error {
	if c.RefreshInterval.Duration() < 10*time.Millisecond || c.RefreshInterval.Duration() > time.Minute {
		return fmt.Errorf("refresh_interval 需在 10ms 到 60s 之间，当前 %s", c.RefreshInterval.Duration())
	}
	if c.TemplateScale <= 0 || c.TemplateScale > 4 {
		return fmt.Errorf("template_scale 需在 (0, 4] 之间，当前 %v", c.TemplateScale)
	}
	if c.Threshold <= 0 || c.Threshold >= 1 {
		return fmt.Errorf("threshold 需在 (0, 1) 之间，当前 %v", c.Threshold)
	}
	if c.TemplatesDir == "" {
		return fmt.Errorf("templates_dir 不能为空")
	}
	info, err := os.Stat(c.TemplatesDir)
	if err != nil {
		return fmt.Errorf("模板目录 %s 不可用: %w", c.TemplatesDir, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("templates_dir %s 不是目录", c.TemplatesDir)
	}
	if c.Click.Sigma < 0 {
		return fmt.Errorf("click.sigma 不能为负")
	}
	if c.Click.MoveSleepMS < 0 {
		return fmt.Errorf("click.move_sleep_ms 不能为负")
	}
	for i := range c.Rules {
		r := &c.Rules[i]
		if len(r.Templates) == 0 {
			return fmt.Errorf("rules[%d] %q 未配置 templates", i, r.Name)
		}
		if r.Threshold != nil && (*r.Threshold <= 0 || *r.Threshold >= 1) {
			return fmt.Errorf("rules[%d] %q 的 threshold 需在 (0, 1) 之间", i, r.Name)
		}
		if r.Cooldown.Duration() < 0 {
			return fmt.Errorf("rules[%d] %q 的 cooldown 不能为负", i, r.Name)
		}
		for _, name := range r.Templates {
			if err := c.CheckTemplate(name); err != nil {
				return fmt.Errorf("rules[%d] %q: %w", i, r.Name, err)
			}
		}
	}
	if c.Scenario != nil {
		if len(c.Scenario.Steps) == 0 {
			return fmt.Errorf("scenario.steps 不能为空")
		}
		for i, step := range c.Scenario.Steps {
			kind := step.Kind()
			if kind == "" {
				return fmt.Errorf("scenario.steps[%d] 必须且只能配置 wait/click/sleep 之一", i)
			}
			var name string
			switch kind {
			case "wait":
				name = step.Wait.Template
			case "click":
				name = step.Click.Template
			}
			if name != "" {
				if err := c.CheckTemplate(name); err != nil {
					return fmt.Errorf("scenario.steps[%d]: %w", i, err)
				}
			}
		}
	}
	return nil
}

func (c *Config) TemplatePath(name string) string {
	if filepath.IsAbs(name) {
		return name
	}
	return filepath.Join(c.TemplatesDir, name)
}

func (c *Config) CheckTemplate(name string) error {
	path := c.TemplatePath(name)
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("模板 %s 不存在: %w", path, err)
	}
	if info.IsDir() {
		return fmt.Errorf("模板 %s 是目录", path)
	}
	return nil
}

// EffectiveRules 返回可直接执行的规则列表。未配置 rules 时，
// 把模板目录下所有图片按文件名字典序组成一条规则，保持旧版“按文件名优先级匹配”的行为。
func (c *Config) EffectiveRules() ([]Rule, error) {
	if len(c.Rules) > 0 {
		return c.Rules, nil
	}
	entries, err := os.ReadDir(c.TemplatesDir)
	if err != nil {
		return nil, fmt.Errorf("读取模板目录 %s: %w", c.TemplatesDir, err)
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() || !IsImageFile(entry.Name()) {
			continue
		}
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	if len(names) == 0 {
		return nil, fmt.Errorf("模板目录 %s 下没有可用图片", c.TemplatesDir)
	}
	return []Rule{{Name: "default", Templates: names}}, nil
}

func IsImageFile(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png", ".jpg", ".jpeg":
		return true
	default:
		return false
	}
}
