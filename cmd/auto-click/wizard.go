package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/manifoldco/promptui"

	"auto-click/internal/config"
	"auto-click/internal/window"
)

// selectTargetWindow 在终端里列出当前可见窗口，用 promptui 选择目标。
func selectTargetWindow(cfg *config.Config) error {
	infos, err := window.List()
	if err != nil {
		return fmt.Errorf("枚举窗口: %w", err)
	}
	// 过滤掉自己（CLI 进程）以及没有应用名的窗口。
	self := os.Getpid()
	filtered := make([]window.Info, 0, len(infos))
	for _, info := range infos {
		if info.PID == self || info.Owner == "" {
			continue
		}
		filtered = append(filtered, info)
	}
	if len(filtered) == 0 {
		return promptAppName(cfg)
	}

	labels := make([]string, 0, len(filtered)+1)
	for _, info := range filtered {
		title := info.Title
		if strings.TrimSpace(title) == "" {
			title = "(无标题)"
		}
		labels = append(labels, fmt.Sprintf("%-24s %-40s %4dx%-4d  pid=%d",
			truncate(info.Owner, 24), truncate(title, 40), info.Bounds.W, info.Bounds.H, info.PID))
	}
	labels = append(labels, "手动输入进程名…")

	prompt := promptui.Select{
		Label:             "选择目标窗口（↑↓ 移动，输入可搜索，回车确认）",
		Items:             labels,
		Size:              12,
		Stdout:            os.Stderr,
		StartInSearchMode: true,
		Searcher: func(input string, index int) bool {
			if input == "" {
				return true
			}
			return strings.Contains(strings.ToLower(labels[index]), strings.ToLower(input))
		},
	}
	idx, _, err := prompt.Run()
	if err != nil {
		if err == promptui.ErrInterrupt {
			return fmt.Errorf("已取消")
		}
		return err
	}
	if idx == len(filtered) {
		return promptAppName(cfg)
	}

	chosen := filtered[idx]
	cfg.App.Name = chosen.Owner

	// 同一应用有多个窗口时，用标题帮助运行时定位到用户选中的那个。
	sameOwner := 0
	for _, info := range filtered {
		if strings.EqualFold(info.Owner, chosen.Owner) {
			sameOwner++
		}
	}
	cfg.App.WindowTitle = ""
	if sameOwner > 1 && strings.TrimSpace(chosen.Title) != "" {
		cfg.App.WindowTitle = chosen.Title
	}

	fmt.Printf("目标窗口: %s — %s (%dx%d, pid=%d)\n",
		chosen.Owner, orPlaceholder(chosen.Title), chosen.Bounds.W, chosen.Bounds.H, chosen.PID)
	return nil
}

func promptAppName(cfg *config.Config) error {
	prompt := promptui.Prompt{
		Label:  "未检测到可选窗口，请输入目标应用进程名",
		Stdout: os.Stderr,
	}
	name, err := prompt.Run()
	if err != nil {
		if err == promptui.ErrInterrupt {
			return fmt.Errorf("已取消")
		}
		return err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("进程名不能为空")
	}
	cfg.App.Name = name
	return nil
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	if n <= 1 {
		return string(r[:n])
	}
	return string(r[:n-1]) + "…"
}

func orPlaceholder(s string) string {
	if strings.TrimSpace(s) == "" {
		return "(无标题)"
	}
	return s
}
