// Package matcher 实现纯 Go 的灰度模板匹配（归一化互相关，等价 TM_CCOEFF_NORMED）。
//
// 坐标约定：调用方传入的 Frame 尺寸应为窗口的逻辑点数（1x），模板也按逻辑尺寸
// 预处理，因此匹配结果的坐标就是窗口内的逻辑坐标，点击时不再需要除以 Retina 缩放。
package matcher

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"sort"
)

type Template struct {
	Name string
	Path string
	// W/H 是模板的逻辑尺寸。
	W, H   int
	full   *Gray
	coarse []coarseVariant // 1/4 尺度，按相位取多个变体
	fs     grayStats
}

// coarseVariant 是 1/4 尺度模板的一个相位变体。
// 因为模板在截图中的位置不一定是 4 的倍数，直接降采样会与帧的采样网格错位，
// 所以按 dx/dy ∈ {0,2} 生成 4 个变体，粗匹配对相位更鲁棒。
type coarseVariant struct {
	img    *Gray
	stats  grayStats
	dx, dy int
}

type grayStats struct {
	sum, sum2, n, varT float64
}

func computeStats(g *Gray) grayStats {
	if g == nil {
		return grayStats{}
	}
	n := float64(g.W * g.H)
	var sum, sum2 float64
	for _, v := range g.Px {
		f := float64(v)
		sum += f
		sum2 += f * f
	}
	return grayStats{sum: sum, sum2: sum2, n: n, varT: sum2 - sum*sum/n}
}

// LoadTemplate 读取图片并按 templateScale 缩放到逻辑尺寸。
// templateScale 通常等于截图来源的屏幕缩放（QQ 截图为 2）。
func LoadTemplate(path string, templateScale float64) (*Template, error) {
	if templateScale <= 0 {
		return nil, fmt.Errorf("template_scale 必须大于 0")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("打开模板 %s: %w", path, err)
	}
	defer f.Close()

	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("解码模板 %s: %w", path, err)
	}
	src := img.Bounds()
	lw := int(math.Round(float64(src.Dx()) / templateScale))
	lh := int(math.Round(float64(src.Dy()) / templateScale))
	if lw < 4 || lh < 4 {
		return nil, fmt.Errorf("模板 %s 缩放后尺寸过小 (%dx%d)", path, lw, lh)
	}

	g := GrayFromImage(img, lw, lh)
	if g == nil {
		return nil, fmt.Errorf("转换模板 %s 失败", path)
	}
	return newTemplate(path, g), nil
}

func newTemplate(path string, g *Gray) *Template {
	t := &Template{
		Name: path,
		Path: path,
		W:    g.W,
		H:    g.H,
		full: g,
		fs:   computeStats(g),
	}
	if g.W >= 16 && g.H >= 16 {
		for _, dx := range []int{0, 2} {
			for _, dy := range []int{0, 2} {
				sub := cropGray(g, dx, dy)
				l2 := sub.Downsample2().Downsample2()
				if l2 == nil || l2.W < 4 || l2.H < 4 {
					continue
				}
				t.coarse = append(t.coarse, coarseVariant{
					img:   l2,
					stats: computeStats(l2),
					dx:    dx,
					dy:    dy,
				})
			}
		}
	}
	return t
}

func cropGray(g *Gray, dx, dy int) *Gray {
	w, h := g.W-dx, g.H-dy
	if w <= 0 || h <= 0 {
		return nil
	}
	out := NewGray(w, h)
	for y := 0; y < h; y++ {
		copy(out.Px[y*w:(y+1)*w], g.Px[(y+dy)*g.W+dx:(y+dy)*g.W+dx+w])
	}
	return out
}

// Result 是匹配结果。X/Y 是窗口内逻辑坐标，W/H 为模板逻辑尺寸。
type Result struct {
	Score float64
	X, Y  int
	W, H  int
	Found bool
}

type Frame struct {
	l0 *Gray
	l2 *Gray

	l0sum, l0sum2 []int64
	l2sum, l2sum2 []int64
}

// NewFrame 把窗口截图归一化为逻辑尺寸的灰度图，并建立 1/4 尺度金字塔。
func NewFrame(img image.Image, logicalW, logicalH int) *Frame {
	g := GrayFromImage(img, logicalW, logicalH)
	return NewFrameFromGray(g)
}

// NewFrameFromGray 主要供测试使用。
func NewFrameFromGray(g *Gray) *Frame {
	f := &Frame{l0: g}
	if g != nil && g.W >= 8 && g.H >= 8 {
		f.l2 = g.Downsample2().Downsample2()
	}
	return f
}

// Match 在帧中查找模板，返回最高相似度的位置。
// threshold 用于提前结束：一旦某个候选在全分辨率下达到阈值就立即返回。
func (f *Frame) Match(t *Template, threshold float64) Result {
	res := Result{Score: -1, W: t.W, H: t.H}
	if f == nil || f.l0 == nil || t == nil || t.full == nil {
		return res
	}
	if f.l0.W < t.full.W || f.l0.H < t.full.H || t.fs.varT <= 0 {
		return res
	}

	if len(t.coarse) > 0 && f.l2 != nil {
		f.ensureL2()
		best := candidate{score: -2}
		// 按相位变体依次扫描；某个变体的候选在全分辨率下达标就可以提前返回，
		// 常见情况下（模板相位接近 0）只需要扫 1 个变体。
		for _, v := range t.coarse {
			if f.l2.W < v.img.W || f.l2.H < v.img.H || v.stats.varT <= 0 {
				continue
			}
			cands := scanAll(f.l2, f.l2sum, f.l2sum2, v.img, v.stats, 2, 1)
			for _, c := range cands {
				cx, cy := c.x*4+v.dx, c.y*4+v.dy
				r := scanDirect(f.l0, t.full, t.fs, cx-8, cy-8, cx+8, cy+8)
				if r.score > best.score {
					best = r
				}
				if r.score >= threshold {
					return Result{Score: r.score, X: r.x, Y: r.y, W: t.W, H: t.H, Found: true}
				}
			}
		}
		if best.score > -2 {
			res.Score = best.score
			res.X, res.Y = best.x, best.y
			res.Found = best.score >= threshold
		}
		return res
	}

	// 模板太小没有金字塔，或帧太小：直接在全分辨率上扫描。
	f.ensureL0()
	cands := scanAll(f.l0, f.l0sum, f.l0sum2, t.full, t.fs, 1, 1)
	if len(cands) == 0 {
		return res
	}
	c := cands[0]
	res.Score = c.score
	res.X, res.Y = c.x, c.y
	res.Found = c.score >= threshold
	return res
}

func (f *Frame) ensureL0() {
	if f.l0sum != nil {
		return
	}
	f.l0sum, f.l0sum2 = integral(f.l0)
}

func (f *Frame) ensureL2() {
	if f.l2sum != nil {
		return
	}
	f.l2sum, f.l2sum2 = integral(f.l2)
}

func integral(g *Gray) ([]int64, []int64) {
	stride := g.W + 1
	sum := make([]int64, stride*(g.H+1))
	sum2 := make([]int64, stride*(g.H+1))
	for y := 0; y < g.H; y++ {
		var rowSum, rowSum2 int64
		prev := y * stride
		cur := (y + 1) * stride
		for x := 0; x < g.W; x++ {
			v := int64(g.Px[y*g.W+x])
			rowSum += v
			rowSum2 += v * v
			sum[cur+x+1] = sum[prev+x+1] + rowSum
			sum2[cur+x+1] = sum2[prev+x+1] + rowSum2
		}
	}
	return sum, sum2
}

func rectSum(in []int64, stride, x, y, w, h int) int64 {
	a := y*stride + x
	b := y*stride + x + w
	c := (y+h)*stride + x
	d := (y+h)*stride + x + w
	return in[d] - in[b] - in[c] + in[a]
}

type candidate struct {
	x, y  int
	score float64
}

func ncc(cross, sumI, sumI2 int64, ts grayStats) float64 {
	fSumI := float64(sumI)
	varI := float64(sumI2) - fSumI*fSumI/ts.n
	if varI <= 1e-9 || ts.varT <= 1e-9 {
		return 0
	}
	v := (float64(cross) - fSumI*ts.sum/ts.n) / math.Sqrt(varI*ts.varT)
	if v > 1 {
		return 1
	}
	if v < -1 {
		return -1
	}
	return v
}

// scanAll 扫描整个级别（x/y 各按 step 采样），每行记录最佳位置，
// 再按分数取前 topN 个（带间隔去重）。
func scanAll(g *Gray, sum, sum2 []int64, tpl *Gray, ts grayStats, topN, step int) []candidate {
	if g == nil || tpl == nil || g.W < tpl.W || g.H < tpl.H || ts.varT <= 0 {
		return nil
	}
	if step < 1 {
		step = 1
	}
	inStride := g.W + 1
	maxX := g.W - tpl.W
	maxY := g.H - tpl.H
	rowBest := make([]candidate, 0, maxY/step+1)

	for y := 0; y <= maxY; y += step {
		bestScore := -2.0
		bestX := 0
		for x := 0; x <= maxX; x += step {
			sumI := rectSum(sum, inStride, x, y, tpl.W, tpl.H)
			sumI2 := rectSum(sum2, inStride, x, y, tpl.W, tpl.H)
			// 方差过低的区域不可能得到高相关，直接跳过，省掉内层乘法。
			varI := float64(sumI2) - float64(sumI)*float64(sumI)/ts.n
			if varI < 0.1*ts.varT {
				continue
			}
			var cross int32
			for ty := 0; ty < tpl.H; ty++ {
				irow := (y+ty)*g.W + x
				trow := ty * tpl.W
				imgRow := g.Px[irow : irow+tpl.W]
				tplRow := tpl.Px[trow : trow+tpl.W]
				for tx := range tplRow {
					cross += int32(imgRow[tx]) * int32(tplRow[tx])
				}
			}
			score := ncc(int64(cross), sumI, sumI2, ts)
			if score > bestScore {
				bestScore, bestX = score, x
			}
		}
		rowBest = append(rowBest, candidate{x: bestX, y: y, score: bestScore})
	}

	sort.Slice(rowBest, func(i, j int) bool { return rowBest[i].score > rowBest[j].score })
	sep := tpl.W / 2
	if sep < 2 {
		sep = 2
	}
	out := make([]candidate, 0, topN)
	for _, c := range rowBest {
		ok := true
		for _, picked := range out {
			if abs(c.x-picked.x) < sep && abs(c.y-picked.y) < sep {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, c)
			if len(out) >= topN {
				break
			}
		}
	}
	return out
}

// scanDirect 在指定区域内逐位置计算 NCC（不做增量优化，用于精匹配的小窗口）。
func scanDirect(g *Gray, tpl *Gray, ts grayStats, x0, y0, x1, y1 int) candidate {
	best := candidate{score: -2}
	if g == nil || tpl == nil || ts.varT <= 0 {
		return best
	}
	maxX := g.W - tpl.W
	maxY := g.H - tpl.H
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > maxX {
		x1 = maxX
	}
	if y1 > maxY {
		y1 = maxY
	}
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			var sumI, sumI2, cross int64
			for ty := 0; ty < tpl.H; ty++ {
				irow := (y + ty) * g.W
				trow := ty * tpl.W
				for tx := 0; tx < tpl.W; tx++ {
					v := int64(g.Px[irow+x+tx])
					sumI += v
					sumI2 += v * v
					cross += v * int64(tpl.Px[trow+tx])
				}
			}
			score := ncc(cross, sumI, sumI2, ts)
			if score > best.score {
				best = candidate{x: x, y: y, score: score}
			}
		}
	}
	return best
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
