package workbench

import (
	"fmt"
	"image"
	"math"
)

// fRect 描述某层在输出坐标空间中的合法整数坐标区间（含端点）。
// minX/maxX 分别是最小、最大的合法整数输出 x。
type fRect struct {
	minX, minY, maxX, maxY float64
}

// validField 求某层在输出坐标空间中的可采样范围。
//
// 取色（双线性）要求采样中心 (x+sx, y+sy) 落在 [0,w-1]×[0,h-1]；
// 评分在浮点中心的角点 floor(c)、ceil(c) 各取一个边长 2r+1 的窗，
// 要求每个窗完全在图像内。两者同时收紧，保证合成图、来源图与
// 置信度图的每个有效样点都有界内像素支撑。
func validField(f frame, w, h, radius int) fRect {
	sx, sy := f.shift.X, f.shift.V
	rf := float64(radius)
	topX := float64(w - 1 - radius)
	topY := float64(h - 1 - radius)

	// 取色：整数输出 x 须满足 0 <= x+s <= dim-1。
	colorMinX, colorMaxX := math.Ceil(-sx), math.Floor(float64(w-1)-sx)
	colorMinY, colorMaxY := math.Ceil(-sy), math.Floor(float64(h-1)-sy)

	// 评分：整数输出 x 的采样中心 c=x+s，角点窗完全在界内当且仅当
	//   floor(c) >= r  且  ceil(c) <= top
	// 等价于整数 x 的最小取值 ceil(r-s)、最大取值 floor(top-s)。
	scoreMinX, scoreMaxX := math.Ceil(rf-sx), math.Floor(topX-sx)
	scoreMinY, scoreMaxY := math.Ceil(rf-sy), math.Floor(topY-sy)

	return fRect{
		minX: math.Max(colorMinX, scoreMinX),
		minY: math.Max(colorMinY, scoreMinY),
		maxX: math.Min(colorMaxX, scoreMaxX),
		maxY: math.Min(colorMaxY, scoreMaxY),
	}
}

// overlap 计算所有原片都有完整界内像素支撑的共同输出视野（整数矩形）。
// 字段均为含端点的整数输出坐标，交集即各取下界最大、上界最小。
func overlap(stack []frame, radius int) (image.Rectangle, error) {
	w, h := stack[0].rgb.Rect.Dx(), stack[0].rgb.Rect.Dy()
	field := validField(stack[0], w, h, radius)
	for _, f := range stack[1:] {
		o := validField(f, w, h, radius)
		field.minX = math.Max(field.minX, o.minX)
		field.minY = math.Max(field.minY, o.minY)
		field.maxX = math.Min(field.maxX, o.maxX)
		field.maxY = math.Min(field.maxY, o.maxY)
	}
	// Round 仅抵消浮点表示误差；maxX/maxY 是含端点，矩形 Max 需 +1。
	minX := int(math.Round(field.minX))
	minY := int(math.Round(field.minY))
	maxX := int(math.Round(field.maxX))
	maxY := int(math.Round(field.maxY))
	box := image.Rect(minX, minY, maxX+1, maxY+1)
	if box.Empty() {
		return box, fmt.Errorf("配准后没有共同视野，请减小平移或增大原图")
	}
	return box, nil
}
