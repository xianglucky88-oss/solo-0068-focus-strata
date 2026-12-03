package workbench

import (
	"image"
	"math"
)

// blockMean 取片内像素块的平均亮度，越界返回 false。
func blockMean(img *image.NRGBA, b sampleBlock) (float64, bool) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	if b.W <= 0 || b.H <= 0 || b.X < 0 || b.Y < 0 || b.X+b.W > w || b.Y+b.H > h {
		return 0, false
	}
	sum := 0.0
	for y := b.Y; y < b.Y+b.H; y++ {
		for x := b.X; x < b.X+b.W; x++ {
			p := img.NRGBAAt(x, y)
			sum += (.2126*float64(p.R) + .7152*float64(p.G) + .0722*float64(p.B)) / 255
		}
	}
	return sum / float64(b.W*b.H), true
}

// specimenBlock 把标本坐标块经变换映射为片内块（最近整数邻域）。
func specimenBlock(t xform, s sampleBlock) sampleBlock {
	corners := [4]image.Point{
		t.apply(image.Pt(s.X, s.Y)),
		t.apply(image.Pt(s.X+s.W-1, s.Y)),
		t.apply(image.Pt(s.X, s.Y+s.H-1)),
		t.apply(image.Pt(s.X+s.W-1, s.Y+s.H-1)),
	}
	minX, minY, maxX, maxY := corners[0].X, corners[0].Y, corners[0].X, corners[0].Y
	for _, c := range corners[1:] {
		minX, maxX = min(minX, c.X), max(maxX, c.X)
		minY, maxY = min(minY, c.Y), max(maxY, c.Y)
	}
	return sampleBlock{X: minX, Y: minY, W: maxX - minX + 1, H: maxY - minY + 1}
}

// frameContrast 在一片上对同一实体窗读取明暗对比（码：0–100）。
// 单对时直接计算；多对时取各对对比的平均：当焦面位于窗内两个竞争高度
// 之间时两条纹同时模糊（响应成谷），落在任一高度时该侧合焦（响应成峰），
// 从而在 Z 序列上保留可分辨的竞争峰结构。
// 任一样块越界则该读数无效。
func frameContrast(img *image.NRGBA, t xform, win windowSpec) (sampleTrace, sampleTrace, float64, bool) {
	pairs := win.Pairs
	if len(pairs) == 0 {
		pairs = []stripePair{{Light: win.Light, Dark: win.Dark}}
	}
	var sumC float64
	var firstL, firstD sampleTrace
	okAll := true
	n := 0
	for pi, pr := range pairs {
		lb := specimenBlock(t, pr.Light)
		db := specimenBlock(t, pr.Dark)
		lm, lok := blockMean(img, lb)
		dm, dok := blockMean(img, db)
		lt := sampleTrace{Kind: "light", Block: lb}
		dt := sampleTrace{Kind: "dark", Block: db}
		if pi == 0 {
			firstL, firstD = lt, dt
		}
		if !lok || !dok {
			okAll = false
			continue
		}
		c := math.Max(0, (lm-dm)/(lm+dm+1e-12)) * 100
		sumC += c
		n++
	}
	if n == 0 || !okAll {
		return firstL, firstD, 0, false
	}
	return firstL, firstD, sumC / float64(n), true
}
