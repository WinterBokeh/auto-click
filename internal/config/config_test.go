package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeTempConfig(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadDefaultsAndDurations(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a.png", "b.jpg"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cfgPath := writeTempConfig(t, `
templates_dir: `+dir+`
refresh_interval: 250ms
app:
  name: TestApp
rules:
  - name: R
    templates: [a.png, b.jpg]
    cooldown: 1500
`)
	cfg, err := Load(cfgPath, false)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.RefreshInterval.Duration() != 250*time.Millisecond {
		t.Fatalf("refresh = %s", cfg.RefreshInterval.Duration())
	}
	if cfg.TemplateScale != 2 {
		t.Fatalf("template_scale = %v, want default 2", cfg.TemplateScale)
	}
	if got := cfg.Rules[0].Cooldown.Duration(); got != 1500*time.Millisecond {
		t.Fatalf("cooldown = %s, want 1.5s", got)
	}
	if !cfg.App.ForegroundRequired() {
		t.Fatal("require_foreground should default to true")
	}
}

func TestEffectiveRulesDiscoversImages(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"b.png", "a.png", ".DS_Store"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cfg := Default()
	cfg.TemplatesDir = dir
	rules, err := cfg.EffectiveRules()
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 1 || len(rules[0].Templates) != 2 {
		t.Fatalf("rules = %+v", rules)
	}
	if rules[0].Templates[0] != "a.png" || rules[0].Templates[1] != "b.png" {
		t.Fatalf("expected lexicographic order, got %v", rules[0].Templates)
	}
}

func TestValidateRejectsBadValues(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name   string
		mutate func(*Config)
	}{
		{"interval", func(c *Config) { c.RefreshInterval = Duration(time.Millisecond) }},
		{"threshold", func(c *Config) { c.Threshold = 1 }},
		{"scale", func(c *Config) { c.TemplateScale = 0 }},
		{"sigma", func(c *Config) { c.Click.Sigma = -1 }},
		{"rule-no-template", func(c *Config) { c.Rules = []Rule{{Name: "x"}} }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := Default()
			cfg.TemplatesDir = dir
			tc.mutate(cfg)
			if err := cfg.Validate(); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestScenarioStepValidation(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.png"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := Default()
	cfg.TemplatesDir = dir
	cfg.Scenario = &Scenario{Steps: []Step{{}}}
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error for empty step")
	}
	cfg.Scenario = &Scenario{Steps: []Step{{Wait: &WaitStep{Template: "a.png"}}}}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
}
