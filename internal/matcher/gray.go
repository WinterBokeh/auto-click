package matcher

import (
	"image"
	"image/color"
)

// Gray 是单通道灰度图，Px 按行优先存储。
type Gray struct {
	W, H int
	Px   []uint8
}

func NewGray(w, h int) *Gray {
	return &Gray{W: w, H: h, Px: make([]uint8, w*h)}
}

func (g *Gray) At(x, y int) uint8 { return g.Px[y*g.W+x] }

// GrayFromImage 把任意 image 转成灰度图，并同时缩放到 dstW×dstH。
// 缩小时按面积平均，放大时用最近邻（正常流程只会缩小）。
func GrayFromImage(img image.Image, dstW, dstH int) *Gray {
	if dstW <= 0 || dstH <= 0 {
		return nil
	}
	src := img.Bounds()
	sw, sh := src.Dx(), src.Dy()
	if sw <= 0 || sh <= 0 {
		return nil
	}
	out := NewGray(dstW, dstH)

	switch im := img.(type) {
	case *image.RGBA:
		return fromRGBA(im, out)
	default:
		return fromGeneric(img, out)
	}
}

func fromGeneric(img image.Image, out *Gray) *Gray {
	src := img.Bounds()
	sw, sh := src.Dx(), src.Dy()
	dw, dh := out.W, out.H

	if dw >= sw && dh >= sh && (dw > sw || dh > sh) {
		for y := 0; y < dh; y++ {
			sy := src.Min.Y + y*sh/dh
			for x := 0; x < dw; x++ {
				sx := src.Min.X + x*sw/dw
				out.Px[y*dw+x] = luma(img.At(sx, sy))
			}
		}
		return out
	}

	acc := make([]uint64, dw*dh)
	cnt := make([]uint32, dw*dh)
	for y := 0; y < sh; y++ {
		dy := y * dh / sh
		if dy >= dh {
			dy = dh - 1
		}
		row := dy * dw
		for x := 0; x < sw; x++ {
			dx := x * dw / sw
			if dx >= dw {
				dx = dw - 1
			}
			acc[row+dx] += uint64(luma(img.At(src.Min.X+x, src.Min.Y+y)))
			cnt[row+dx]++
		}
	}
	for i := range acc {
		if cnt[i] == 0 {
			continue
		}
		out.Px[i] = uint8(acc[i] / uint64(cnt[i]))
	}
	return out
}

func fromRGBA(img *image.RGBA, out *Gray) *Gray {
	b := img.Bounds()
	sw, sh := b.Dx(), b.Dy()
	dw, dh := out.W, out.H
	base := b.Min.Y*img.Stride + b.Min.X*4
	rowStride := img.Stride

	if dw == sw && dh == sh {
		for y := 0; y < sh; y++ {
			o := base + y*rowStride
			d := y * dw
			for x := 0; x < sw; x++ {
				r := img.Pix[o]
				g := img.Pix[o+1]
				bl := img.Pix[o+2]
				out.Px[d+x] = uint8((299*uint32(r) + 587*uint32(g) + 114*uint32(bl) + 500) / 1000)
				o += 4
			}
		}
		return out
	}

	acc := make([]uint64, dw*dh)
	cnt := make([]uint32, dw*dh)
	for y := 0; y < sh; y++ {
		dy := y * dh / sh
		if dy >= dh {
			dy = dh - 1
		}
		row := dy * dw
		o := base + y*rowStride
		for x := 0; x < sw; x++ {
			dx := x * dw / sw
			if dx >= dw {
				dx = dw - 1
			}
			r := img.Pix[o]
			g := img.Pix[o+1]
			bl := img.Pix[o+2]
			acc[row+dx] += uint64((299*uint32(r) + 587*uint32(g) + 114*uint32(bl) + 500) / 1000)
			cnt[row+dx]++
			o += 4
		}
	}
	for i := range acc {
		if cnt[i] == 0 {
			continue
		}
		out.Px[i] = uint8(acc[i] / uint64(cnt[i]))
	}
	return out
}

func luma(c color.Color) uint8 {
	r, g, b, _ := c.RGBA()
	// RGBA() 返回 16 位分量，取高 8 位后按 ITU-R BT.601 加权。
	return uint8((299*(r>>8) + 587*(g>>8) + 114*(b>>8) + 500) / 1000)
}

// Downsample2 用 2×2 面积平均缩小一半，奇数尺寸向上取整。
func (g *Gray) Downsample2() *Gray {
	if g == nil || g.W < 2 || g.H < 2 {
		return nil
	}
	w2, h2 := (g.W+1)/2, (g.H+1)/2
	out := NewGray(w2, h2)
	for y := 0; y < h2; y++ {
		y0 := y * 2
		y1 := y0 + 1
		if y1 >= g.H {
			y1 = g.H - 1
		}
		for x := 0; x < w2; x++ {
			x0 := x * 2
			x1 := x0 + 1
			if x1 >= g.W {
				x1 = g.W - 1
			}
			sum := uint32(g.Px[y0*g.W+x0]) + uint32(g.Px[y0*g.W+x1]) +
				uint32(g.Px[y1*g.W+x0]) + uint32(g.Px[y1*g.W+x1])
			out.Px[y*w2+x] = uint8((sum + 2) / 4)
		}
	}
	return out
}
