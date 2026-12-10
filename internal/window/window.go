// Package window 负责枚举 macOS 可见窗口、按应用定位目标窗口以及获取显示器边界。
package window

import "strings"

// Rect 使用全局屏幕坐标（逻辑点，原点为主显示器左上角）。
type Rect struct {
	X, Y, W, H int
}

func (r Rect) Empty() bool { return r.W <= 0 || r.H <= 0 }

type Info struct {
	PID       int
	Owner     string
	Title     string
	Bounds    Rect
	DisplayID uint32
}

// Match 判断窗口是否满足 owner/title 条件。owner 精确匹配优先，否则按包含匹配；
// title 非空时要求包含该子串。
func Match(info Info, owner, title string) bool {
	if owner != "" && !strings.EqualFold(info.Owner, owner) &&
		!strings.Contains(strings.ToLower(info.Owner), strings.ToLower(owner)) {
		return false
	}
	if title != "" && !strings.Contains(strings.ToLower(info.Title), strings.ToLower(title)) {
		return false
	}
	return true
}

// Filter 按前台到后台的顺序返回匹配的窗口。若存在精确的 owner 匹配，则忽略包含匹配的窗口。
func Filter(infos []Info, owner, title string) []Info {
	out := make([]Info, 0, len(infos))
	for _, info := range infos {
		if Match(info, owner, title) {
			out = append(out, info)
		}
	}
	if owner != "" {
		var exact []Info
		for _, info := range out {
			if strings.EqualFold(info.Owner, owner) {
				exact = append(exact, info)
			}
		}
		if len(exact) > 0 {
			return exact
		}
	}
	return out
}
