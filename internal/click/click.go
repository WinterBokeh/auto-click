// Package click 负责在匹配区域内生成近似人手的随机点击坐标并执行点击。
package click

import (
	"math"
	"math/rand/v2"

	"github.com/go-vgo/robotgo"
)

// Clicker 抽象点击动作，便于测试。
type Clicker interface {
	Click(x, y int)
}

// Robot 通过 robotgo 移动真实鼠标并点击。
type Robot struct {
	MoveSleepMS int
}

func (r Robot) Click(x, y int) {
	robotgo.MouseSleep = r.MoveSleepMS
	robotgo.Move(x, y)
	robotgo.Click("left")
}

// RandomPoint 在矩形内按正态分布取点：以中心为均值、sigma 为标准差，
// 超出矩形范围时重新采样（有限次后退化为截断）。这样点击点近似真人，
// 而不是均匀随机分布在按钮各处。
func RandomPoint(x, y, w, h int, sigma float64) (int, int) {
	if w <= 0 || h <= 0 {
		return x, y
	}
	cx := float64(x) + float64(w)/2
	cy := float64(y) + float64(h)/2
	if sigma <= 0 {
		return int(math.Round(cx)), int(math.Round(cy))
	}
	px := normalInRange(float64(x), float64(x+w-1), cx, sigma)
	py := normalInRange(float64(y), float64(y+h-1), cy, sigma)
	return int(math.Round(px)), int(math.Round(py))
}

func normalInRange(min, max, mean, sigma float64) float64 {
	if min > max {
		min, max = max, min
	}
	for i := 0; i < 64; i++ {
		v := mean + sigma*rand.NormFloat64()
		if v >= min && v <= max {
			return v
		}
	}
	return math.Max(min, math.Min(max, mean))
}
