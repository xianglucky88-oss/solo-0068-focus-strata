package workbench

import (
	"image"
	"math"
	"testing"
)

// syntheticStack 生成带非周期基准标记、按给定整数位移平移的原片序列。
// 标记放在上下边缘定位带（expose 中不做失焦模糊），匹配稳定。
func syntheticStack(size int, shifts []intOffset) ([]frame, []MarkerBox) {
	scene := specimen(size, size)
	centers := []image.Point{{size / 2, 11}, {size / 2, size - 12}}
	stampFiducials(scene, centers)
	names := make([]string, len(shifts))
	frames := make([]frame, len(shifts))
	for i, s := range shifts {
		names[i] = planeName(i)
		img := expose(scene, i%3, s)
		frames[i] = frame{name: names[i], rgb: img, light: luminance(img)}
	}
	const boxSize = 16
	var boxes []MarkerBox
	for pi, s := range shifts {
		for ci, c := range centers {
			boxes = append(boxes, MarkerBox{
				Plane: names[pi], Name: markerNames[ci],
				X: c.X + s.X - boxSize/2, Y: c.Y + s.Y - boxSize/2,
				Width: boxSize, Height: boxSize,
			})
		}
	}
	return frames, boxes
}

func planeName(i int) string {
	return string(rune('a'+i)) + ".png"
}

func TestMarkerRecoversIntegerShifts(t *testing.T) {
	shifts := []intOffset{{0, 0}, {4, -3}, {-2, 2}}
	stack, boxes := syntheticStack(120, shifts)
	edges, points, err := buildMarkerEdges(stack, boxes)
	if err != nil {
		t.Fatal(err)
	}
	if len(points) != len(shifts)*2 {
		t.Fatalf("located %d points, want %d", len(points), len(shifts)*2)
	}
	rep, err := solveRegistration(stack, edges, points)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Outliers) != 0 {
		t.Fatalf("clean stack must have no outliers: %+v", rep.Outliers)
	}
	for i, want := range shifts {
		got := stack[i].shift
		if math.Abs(got.X-float64(want.X)) > 0.5 || math.Abs(got.V-float64(want.Y)) > 0.5 {
			t.Fatalf("plane %d shift = %+v, want ~%+v", i, got, want)
		}
	}
}

func TestTransitiveRegistrationViaMiddlePlane(t *testing.T) {
	// c 只与 b 共享一个标记（link），b 另与首张 a 共享 edge-tl：
	// c 没有任何到 a 的直连边，只能经中间层 b 接到首张。
	shifts := []intOffset{{0, 0}, {3, 0}, {6, 0}}
	stack, _ := syntheticStack(120, shifts)
	// 两个标记都放在上下边缘定位带，保证不模糊、匹配稳定。
	tl, br := image.Point{60, 11}, image.Point{60, 108}
	box := func(pi int, name string, c image.Point) MarkerBox {
		s := shifts[pi]
		return MarkerBox{
			Plane: planeName(pi), Name: name,
			X: c.X + s.X - 8, Y: c.Y + s.Y - 8, Width: 16, Height: 16,
		}
	}
	boxes := []MarkerBox{
		box(0, "edge-tl", tl), // a 只观察 edge-tl
		box(1, "edge-tl", tl), // b 观察 edge-tl（连 a）
		box(1, "link", br),    // b 还观察 link
		box(2, "link", br),    // c 只观察 link（连 b），与 a 无同名标记
	}
	edges, points, err := buildMarkerEdges(stack, boxes)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := solveRegistration(stack, edges, points)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range rep.Edges {
		if (e.PlaneA == planeName(0) && e.PlaneB == planeName(2)) ||
			(e.PlaneB == planeName(0) && e.PlaneA == planeName(2)) {
			t.Fatal("c must not connect directly to the reference plane")
		}
	}
	// 帧位移与内容位移同号：c 偏移 +6，应为约 {+6, 0}。
	got := stack[2].shift
	if math.Abs(got.X-6) > 0.6 || math.Abs(got.V) > 0.6 {
		t.Fatalf("transitive shift for c = %+v, want ~{6,0}", got)
	}
}

func TestDisconnectedPlaneRejected(t *testing.T) {
	shifts := []intOffset{{0, 0}, {2, 0}, {4, 0}}
	stack, boxes := syntheticStack(120, shifts)
	// 去掉 c 的全部框，使其在标记图中孤立。
	filtered := boxes[:0]
	for _, b := range boxes {
		if b.Plane != planeName(2) {
			filtered = append(filtered, b)
		}
	}
	edges, points, err := buildMarkerEdges(stack, filtered)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := solveRegistration(stack, edges, points); err == nil {
		t.Fatal("plane without any path to reference must be rejected")
	}
}

func TestAmbiguousEvidenceRejected(t *testing.T) {
	// 目标层 c 有两条独立路径：经 b 和经 d，二者给出不同且等势的位置，
	// 同时一条坏边也参与其中，使两个最大簇等势——必须拒绝整组。
	// 节点：a=0(参考), b=1, d=2, c=3。
	stack, _ := syntheticStack(120, []intOffset{{0, 0}, {0, 0}, {0, 0}, {0, 0}})
	edges := []markerEdge{
		{name: "ab", a: 0, b: 1, dx: 0, dy: 0, ncc: 0.9},
		{name: "ad", a: 0, b: 2, dx: 0, dy: 0, ncc: 0.9},
		// 经 b：c 在 +10。
		{name: "bc", a: 1, b: 3, dx: 10, dy: 0, ncc: 0.9},
		// 经 d：c 在 +2，与上一条矛盾。
		{name: "dc", a: 2, b: 3, dx: 2, dy: 0, ncc: 0.9},
	}
	if _, err := solveRegistration(stack, edges, nil); err == nil {
		t.Fatal("two equally strong placements must be rejected")
	}
}

func TestUniquePlacementKeptWithOutlier(t *testing.T) {
	// 目标层 c 有两条一致的独立路径（经 b、经 d）确定唯一位置 +10，
	// 另一条与结论矛盾的直连边成为少数离群，c 仍保留。
	stack, _ := syntheticStack(120, []intOffset{{0, 0}, {0, 0}, {0, 0}, {0, 0}})
	edges := []markerEdge{
		{name: "ab", a: 0, b: 1, dx: 0, dy: 0, ncc: 0.9},
		{name: "ad", a: 0, b: 2, dx: 0, dy: 0, ncc: 0.9},
		{name: "bc", a: 1, b: 3, dx: 10, dy: 0, ncc: 0.9},
		{name: "dc", a: 2, b: 3, dx: 10, dy: 0, ncc: 0.9},
		// 冲突的直连边（声称 c 无位移），与 +10 的确定位置矛盾。
		{name: "bad", a: 0, b: 3, dx: 0, dy: 0, ncc: 0.9},
	}
	rep, err := solveRegistration(stack, edges, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Outliers) != 1 || rep.Outliers[0].Name != "bad" {
		t.Fatalf("want single 'bad' outlier, got %+v", rep.Outliers)
	}
	if math.Abs(stack[3].shift.X-10) > distinctTol {
		t.Fatalf("plane c shift = %+v, want ~{10,0}", stack[3].shift)
	}
}

// TestBoundedSupport 穷举共同视野内每个输出点，确认所有层的取色与
// 评分窗都有界内像素支撑（含亚像素位移场景）。
func TestBoundedSupport(t *testing.T) {
	r := demo()
	stack, err := load(r.Planes)
	if err != nil {
		t.Fatal(err)
	}
	edges, points, err := buildMarkerEdges(stack, r.Markers)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := solveRegistration(stack, edges, points); err != nil {
		t.Fatal(err)
	}
	w, h := stack[0].rgb.Rect.Dx(), stack[0].rgb.Rect.Dy()
	maps := focusMaps(stack)
	box, err := overlap(stack, r.Radius)
	if err != nil {
		t.Fatal(err)
	}
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			for i, f := range stack {
				fx, fy := float64(x)+f.shift.X, float64(y)+f.shift.V
				if fx < 0 || fy < 0 || fx > float64(w-1) || fy > float64(h-1) {
					t.Fatalf("color sample OOB plane=%d (%d,%d)->(%.3f,%.3f)", i, x, y, fx, fy)
				}
				if _, ok := maps[i].sampleMean(fx, fy, r.Radius); !ok {
					t.Fatalf("score window OOB plane=%d at (%.3f,%.3f)", i, fx, fy)
				}
			}
		}
	}
}
