package main

import (
	"flag"
	"fmt"
	"os"
	"text/tabwriter"
	"time"

	"auto-click/internal/applog"
	"auto-click/internal/engine"
	"auto-click/internal/window"
)

func usage() {
	fmt.Fprintf(os.Stderr, `auto-click - macOS 游戏自动点击（纯 Go 模板匹配）

用法:
  auto-click [flags]          启动向导选择目标窗口，然后运行
  auto-click run [flags]      运行；没有 -app 时同样会进入向导
  auto-click windows          列出当前可见窗口，用于填写配置
  auto-click check [flags]    校验配置和模板
  auto-click init [路径]      生成示例配置（默认 config.example.yaml）

run 常用参数:
  -c string          配置文件路径（默认读取 ./config.yaml，不存在则用默认值）
  -app string        目标应用进程名
  -templates string  模板目录
  -interval 500ms    刷新间隔
  -threshold 0.7     相似度阈值
  -template-scale 2  模板缩放（QQ 截图为 2）
  -select            强制进入窗口选择向导
  -no-select         禁用向导
  -dry-run           只识别不点击
  -once              只执行一轮后退出（调试）
  -debug             输出调试日志
`)
}

func cmdWindows() {
	if err := listWindows(); err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}
}

func listWindows() error {
	infos, err := window.List()
	if err != nil {
		return err
	}
	if len(infos) == 0 {
		fmt.Println("没有可见窗口（请检查 系统设置 → 隐私与安全性 → 屏幕录制 是否已授权）。")
		return nil
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "PID\t应用\t窗口标题\tX\tY\t宽\t高\t显示器")
	for _, info := range infos {
		title := info.Title
		if title == "" {
			title = "(无标题)"
		}
		fmt.Fprintf(w, "%d\t%s\t%s\t%d\t%d\t%d\t%d\t%d\n",
			info.PID, info.Owner, title, info.Bounds.X, info.Bounds.Y, info.Bounds.W, info.Bounds.H, info.DisplayID)
	}
	return w.Flush()
}

type commonFlags struct {
	configPath    string
	appName       string
	templates     string
	interval      time.Duration
	threshold     float64
	templateScale float64
	dryRun        bool
	once          bool
	debug         bool
	selectWindow  bool
	noSelect      bool
}

func (c *commonFlags) register(fs *flag.FlagSet) {
	fs.StringVar(&c.configPath, "c", "", "配置文件路径")
	fs.StringVar(&c.appName, "app", "", "目标应用进程名")
	fs.StringVar(&c.templates, "templates", "", "模板目录")
	fs.DurationVar(&c.interval, "interval", 0, "刷新间隔，如 500ms")
	fs.Float64Var(&c.threshold, "threshold", 0, "相似度阈值")
	fs.Float64Var(&c.templateScale, "template-scale", 0, "模板缩放")
	fs.BoolVar(&c.dryRun, "dry-run", false, "只识别不点击")
	fs.BoolVar(&c.once, "once", false, "只执行一轮后退出")
	fs.BoolVar(&c.debug, "debug", false, "调试日志")
	fs.BoolVar(&c.selectWindow, "select", false, "强制进入窗口选择向导")
	fs.BoolVar(&c.noSelect, "no-select", false, "禁用窗口选择向导")
}

func cmdCheck(args []string) {
	fs := flag.NewFlagSet("check", flag.ExitOnError)
	var f commonFlags
	f.register(fs)
	fs.Parse(args)

	cfg, err := loadConfig(f)
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}
	log := applog.New(cfg.Log.Level)
	if _, err := engine.New(cfg, log, engine.Deps{}, false, false); err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}
	rules, err := cfg.EffectiveRules()
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}
	fmt.Printf("配置 OK：%d 条规则，模板目录 %s，阈值 %.2f，刷新 %s\n",
		len(rules), cfg.TemplatesDir, cfg.Threshold, cfg.RefreshInterval.Duration())
	if cfg.App.Name == "" {
		fmt.Println("提示：尚未配置目标应用，运行时可用向导选择，或设置 app.name / -app。")
	}
}

func cmdInit(args []string) {
	fs := flag.NewFlagSet("init", flag.ExitOnError)
	force := fs.Bool("force", false, "覆盖已存在的文件")
	fs.Parse(args)

	path := "config.example.yaml"
	if fs.NArg() > 0 {
		path = fs.Arg(0)
	}
	if _, err := os.Stat(path); err == nil && !*force {
		fmt.Fprintf(os.Stderr, "文件 %s 已存在，使用 -force 覆盖\n", path)
		os.Exit(1)
	}
	if err := os.WriteFile(path, []byte(exampleYAML), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}
	fmt.Printf("已生成 %s\n", path)
}
