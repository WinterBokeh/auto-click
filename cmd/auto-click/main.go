// Command auto-click 是 macOS 上的游戏自动点击工具：
// 截取目标窗口 → 纯 Go 模板匹配 → 在命中区域按正态分布随机点击。
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/go-vgo/robotgo"
	"golang.org/x/term"

	"auto-click/internal/applog"
	"auto-click/internal/capture"
	"auto-click/internal/click"
	"auto-click/internal/config"
	"auto-click/internal/engine"
	"auto-click/internal/window"
)

const version = "0.1.0"

func main() {
	args := os.Args[1:]
	if len(args) > 0 {
		switch args[0] {
		case "help", "-h", "--help":
			usage()
			return
		case "version", "-v", "--version":
			fmt.Println("auto-click", version)
			return
		case "run":
			cmdRun(args[1:], false)
			return
		case "windows":
			cmdWindows()
			return
		case "check":
			cmdCheck(args[1:])
			return
		case "init":
			cmdInit(args[1:])
			return
		}
	}
	if len(args) == 0 || args[0][0] == '-' {
		cmdRun(args, true)
		return
	}
	{
		fmt.Fprintf(os.Stderr, "未知命令 %q\n\n", args[0])
		usage()
		os.Exit(2)
	}
}

func cmdRun(args []string, wizardDefault bool) {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	var f commonFlags
	f.register(fs)
	fs.Parse(args)
	if err := run(f, wizardDefault); err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}
}

func run(f commonFlags, wizardDefault bool) error {
	cfg, err := loadConfig(f)
	if err != nil {
		return err
	}

	needWizard := false
	if !f.noSelect {
		switch {
		case f.selectWindow:
			needWizard = true
		case wizardDefault:
			needWizard = true
		case cfg.App.Name == "":
			needWizard = true
		}
	}
	if needWizard {
		if !isTerminal(os.Stdin) {
			return fmt.Errorf("当前终端不支持交互选择，请用 -app 指定目标应用，或在配置中设置 app.name")
		}
		if err := selectTargetWindow(cfg); err != nil {
			return err
		}
	}
	if cfg.App.Name == "" {
		return fmt.Errorf("未指定目标应用：运行 `auto-click` 使用向导选择，或设置 app.name / -app")
	}
	if err := cfg.Validate(); err != nil {
		return err
	}

	log := applog.New(cfg.Log.Level)
	eng, err := engine.New(cfg, log, buildDeps(cfg), f.dryRun, f.once)
	if err != nil {
		return err
	}

	target := cfg.App.Name
	if cfg.App.WindowTitle != "" {
		target += " — " + cfg.App.WindowTitle
	}
	log.Infof("目标: %s | 模板目录: %s | 刷新: %s | 阈值: %.2f | dry-run: %v",
		target, cfg.TemplatesDir, cfg.RefreshInterval.Duration(), cfg.Threshold, f.dryRun)
	log.Infof("Ctrl+C 退出")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return eng.Run(ctx)
}

func loadConfig(f commonFlags) (*config.Config, error) {
	path := f.configPath
	allowMissing := false
	if path == "" {
		path = "config.yaml"
		allowMissing = true
	}
	cfg, err := config.Load(path, allowMissing)
	if err != nil {
		return nil, err
	}
	if f.templates != "" {
		cfg.TemplatesDir = f.templates
	}
	if f.appName != "" {
		cfg.App.Name = f.appName
	}
	if f.interval > 0 {
		cfg.RefreshInterval = config.Duration(f.interval)
	}
	if f.threshold > 0 {
		cfg.Threshold = f.threshold
	}
	if f.templateScale > 0 {
		cfg.TemplateScale = f.templateScale
	}
	if f.debug {
		cfg.Log.Level = "debug"
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func buildDeps(cfg *config.Config) engine.Deps {
	capturer := &capture.Capturer{}
	robot := click.Robot{MoveSleepMS: cfg.Click.MoveSleepMS}
	return engine.Deps{
		ListWindows:    window.List,
		DisplayBounds:  window.DisplayBounds,
		CaptureDisplay: capturer.Display,
		Click:          robot.Click,
		Activate:       func(pid int) { _ = robotgo.ActivePid(pid) },
	}
}

func isTerminal(f *os.File) bool {
	return term.IsTerminal(int(f.Fd()))
}
