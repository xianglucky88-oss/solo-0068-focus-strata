package workbench

import (
	"fmt"
	"image"
)

// xform 描述标本坐标 S 到片内像素坐标 P 的映射：
//
//	Px = flip*(Sx - cropX) + shiftX， flip = +1（正常）或 -1（横向反转）
//	Py = Sy - cropY + shiftY
//
// crop 为整数裁切原点（片内左上角像素对应的标本坐标），
// shift 为整数平移。反转片的 shiftX = w-1 即纯镜象、零裁切。
type xform struct {
	flip  int
	crop  image.Point
	shift image.Point
}

func (t xform) apply(p image.Point) image.Point {
	return image.Point{
		X: t.flip*(p.X-t.crop.X) + t.shift.X,
		Y: p.Y - t.crop.Y + t.shift.Y,
	}
}

// solveXform 用同一台阶同侧、身份固定的两个标记反演变换。
// 横向方向（正/反）与整数平移必须同时满足两个标记；纵向只允许整数平移。
func solveXform(marks [2]markSpec, observed [2]image.Point, w, h int) (xform, error) {
	specA := image.Pt(marks[0].X, marks[0].Y)
	specB := image.Pt(marks[1].X, marks[1].Y)
	obsA, obsB := observed[0], observed[1]
	dxSpec := specB.X - specA.X
	if dxSpec == 0 {
		return xform{}, fmt.Errorf("两个标记横坐标必须不同")
	}
	dxObs := obsB.X - obsA.X
	var flip int
	switch {
	case dxObs == dxSpec:
		flip = 1
	case dxObs == -dxSpec:
		flip = -1
	default:
		return xform{}, fmt.Errorf("标记横向间距与任何反转方向都不符")
	}
	// 纵向间距必须守恒（纵向不允许反转）。
	if obsB.Y-obsA.Y != specB.Y-specA.Y {
		return xform{}, fmt.Errorf("标记纵向间距不符，纵向只允许整数平移")
	}
	// 横向：shiftX 与 cropX 只差一个自由度，先用 shiftX=0 解出相对量，
	// 再规范化为「裁切原点 + 镜象偏移」的标准分解。
	rawCropX := specA.X - flip*obsA.X
	shiftY := obsA.Y - specA.Y
	cropY := specA.Y - (obsA.Y - shiftY) // 恒为 0 的自然纵向解
	// 规范化：枚举保持两标记完全一致的等价整数分解，
	// 选 |crop|+|shift| 最小者（零平移、纯裁切优先；反转片退化为镜象偏移）。
	best := xform{flip: flip, crop: image.Pt(rawCropX, cropY), shift: image.Pt(0, shiftY)}
	bestCost := abs(rawCropX) + abs(shiftY)
	for k := -w; k <= w; k++ {
		shiftX := k
		cropX := rawCropX + flip*k
		cand := xform{flip: flip, crop: image.Pt(cropX, cropY), shift: image.Pt(shiftX, shiftY)}
		if cand.apply(specA) != obsA || cand.apply(specB) != obsB {
			continue
		}
		if cost := abs(cropX) + abs(cropY) + abs(shiftX) + abs(shiftY); cost < bestCost {
			best, bestCost = cand, cost
		}
	}
	if best.apply(specA) != obsA || best.apply(specB) != obsB {
		return xform{}, fmt.Errorf("两个标记无法与同一反转/平移相符")
	}
	return best, nil
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// registerByMarks 依据每片两个标记的片内坐标求变换，并写回 frame。
// 以操作者指定的参考原片为标本坐标基准（其平移归零）。
func registerByMarks(stack []frame, marks [2]markSpec, refID string) ([]xform, error) {
	if marks[0].ID == marks[1].ID || marks[0].X == marks[1].X {
		return nil, fmt.Errorf("两个标记身份需固定且横坐标不同")
	}
	refIdx := -1
	for i, f := range stack {
		if f.identity() == refID {
			refIdx = i
			break
		}
	}
	if refIdx < 0 {
		return nil, fmt.Errorf("指定的参考原片 %q 不在输入序列中", refID)
	}
	w, h := stack[0].rgb.Rect.Dx(), stack[0].rgb.Rect.Dy()
	forms := make([]xform, len(stack))
	for i, f := range stack {
		if f.markPts[0] == (image.Point{}) && f.markPts[1] == (image.Point{}) {
			return nil, fmt.Errorf("%s 缺少两个测量标记坐标", f.name)
		}
		t, err := solveXform(marks, f.markPts, w, h)
		if err != nil {
			return nil, fmt.Errorf("%s：%w", f.name, err)
		}
		forms[i] = t
	}
	// 统一到参考原片基准：坐标差由 crop/shift 的相对量表达。
	ref := forms[refIdx]
	for i := range forms {
		forms[i].crop = forms[i].crop.Sub(ref.crop)
		forms[i].shift = forms[i].shift.Sub(ref.shift)
		stack[i].flipX = forms[i].flip < 0
		stack[i].crop = forms[i].crop
		stack[i].shift = offset{X: forms[i].shift.X, Y: forms[i].shift.Y}
	}
	return forms, nil
}
