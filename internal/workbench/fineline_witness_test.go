package workbench

import (
	"image"
	"image/color"
	"testing"
)

func gray(v uint8) color.NRGBA { return color.NRGBA{v, v, v, 255} }

// 局部孤立亮点不能决定主层：只在个别位置领先的层无法覆盖整段。
func TestEvalRegionIsolatedSpot(t *testing.T) {
	names := []string{"a", "b"}
	spot := func(x, y int) (uint8, bool) {
		if x == 20 && y == 15 {
			return 255, true // 孤立亮点
		}
		if x >= 19 && x <= 21 && y >= 10 && y <= 29 {
			return 145, true
		}
		return 0, false
	}
	stack := grayStack(names, 40, 40, []func(x, y int) (uint8, bool){vline(19, 21, 10, 29, 150), spot})
	region := lineRegion{Axis: "v", X: 20, Y: 10, Length: 20, Width: 3, Range: 5}
	ev := evalRegion(stack, image.Rect(0, 0, 40, 40), region, 2)
	if ev.ok {
		t.Fatalf("孤立亮点不得决定主层：%+v", ev)
	}
	if ev.reason != "没有一层覆盖整段" {
		t.Fatalf("孤立亮点只应在个别位置领先，整段不出具已核验细线：%+v", ev)
	}
}

// 见证点按裁切前的参考坐标检查：落在共同视野外的同名点不能核验。
func TestWitnessUsesPrecropCoordinates(t *testing.T) {
	w, h := 40, 40
	scene := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := uint8(100)
			if x >= 19 && x <= 21 && y >= 8 && y <= 31 {
				v = 210
			}
			scene.SetNRGBA(x, y, gray(v))
		}
	}
	shifted := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			u := max(0, min(w-1, x-3))
			v := scene.NRGBAAt(u, y).R
			if x >= 19+3 && x <= 21+3 && y >= 8 && y <= 31 {
				v = 140
			} else if u >= 19 && u <= 21 && y >= 8 && y <= 31 {
				v = 140
			}
			shifted.SetNRGBA(x, y, gray(v))
		}
	}
	pngA, err := pngBytes(scene)
	if err != nil {
		t.Fatal(err)
	}
	pngB, err := pngBytes(shifted)
	if err != nil {
		t.Fatal(err)
	}
	probe := probePair{Line: offset{20, 20}, Background: offset{20, 24}, Crosstalk: 60}
	set := lineSet{
		Name:   "precrop",
		Planes: []Plane{{"a.png", pngA}, {"b.png", pngB}},
		Regions: []lineRegion{
			{Axis: "v", X: 20, Y: 10, Length: 20, Width: 3, Range: 5, Expect: "a.png", Probe: &probe},
		},
		Witnesses: []witness{
			{X: 20, Y: 20, Expect: 210, Tolerance: 5}, // 共同视野内：应通过
			{X: 38, Y: 20, Expect: 100, Tolerance: 5}, // 参考图内但共同视野外：不能核验
		},
	}
	report, err := evalSet(set, baseParams{Shift: 4, Radius: 2, Mode: "soft", Sharpness: 3}, 2, 3)
	if err != nil {
		t.Fatal(err)
	}
	if report.Pass {
		t.Fatal("共同视野外的同名点不能核验，整组不得通过")
	}
	inside, outside := report.Witnesses[0], report.Witnesses[1]
	if !inside.Pass {
		t.Fatalf("共同视野内的同名点应通过：%+v", inside)
	}
	if outside.Pass || outside.Reason != "同名点不在共同视野内" {
		t.Fatalf("共同视野外的同名点应报告原因：%+v", outside)
	}
}
