// Package capture 封装屏幕截图。
package capture

import (
	"fmt"
	"image"
	"sync"

	"github.com/go-vgo/robotgo"
)

// Capturer 串行化 robotgo 的全局 DisplayID 设置，避免并发截屏时互相干扰。
type Capturer struct {
	mu sync.Mutex
}

// Display 截取整块显示器的画面（像素分辨率，Retina 屏为逻辑尺寸的 2 倍）。
func (c *Capturer) Display(displayID uint32) (image.Image, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	prev := robotgo.DisplayID
	robotgo.DisplayID = int(displayID)
	defer func() { robotgo.DisplayID = prev }()

	img, err := robotgo.CaptureImg()
	if err != nil {
		return nil, fmt.Errorf("截屏失败: %w（请检查 系统设置 → 隐私与安全性 → 屏幕录制 是否已授权给当前终端）", err)
	}
	if img == nil {
		return nil, fmt.Errorf("截屏返回空图像（请检查屏幕录制权限）")
	}
	return img, nil
}
