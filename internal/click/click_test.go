package click

import (
	"math"
	"testing"
)

func TestRandomPointWithinBox(t *testing.T) {
	const x, y, w, h = 100, 200, 60, 40
	var sx, sy float64
	const n = 2000
	for i := 0; i < n; i++ {
		px, py := RandomPoint(x, y, w, h, 10)
		if px < x || px > x+w-1 || py < y || py > y+h-1 {
			t.Fatalf("point (%d,%d) outside box", px, py)
		}
		sx += float64(px)
		sy += float64(py)
	}
	meanX, meanY := sx/n, sy/n
	wantX, wantY := float64(x)+float64(w)/2-0.5, float64(y)+float64(h)/2-0.5
	if math.Abs(meanX-wantX) > 3 || math.Abs(meanY-wantY) > 3 {
		t.Fatalf("mean = (%.1f,%.1f), want near (%.1f,%.1f)", meanX, meanY, wantX, wantY)
	}
}

func TestRandomPointZeroSigmaIsCenter(t *testing.T) {
	px, py := RandomPoint(10, 20, 50, 30, 0)
	if px != 35 || py != 35 {
		t.Fatalf("got (%d,%d), want (35,35)", px, py)
	}
}
