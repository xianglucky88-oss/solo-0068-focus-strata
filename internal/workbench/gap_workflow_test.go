package workbench

import (
	"image"
	"testing"
)

// gapFixture 组装一个可控的双扫描刻线场景，各原片可单独设置缺口、变暗、失焦等条件。
type gapFixture struct {
	t        *testing.T
	req      gapRequest
	base     func() gapScene
	winA     gapWindow
	winB     gapWindow
	axisY    int
	markerAX int
	markerBX int
	cell     float64
}

func newGapFixture(t *testing.T) gapFixture {
	t.Helper()
	const (
		w, h        = 220, 120
		scale       = 1.0
		markerW     = 10
		markerH     = 10
		cell        = 10.0
		axisY       = 52
		markerAX    = 24
		markerBX    = 196
		minContrast = 0.25
	)
	base := func() gapScene {
		return gapScene{
			width: w, height: h, scale: scale, axisY: axisY, refOffset: 11,
			markerA: image.Pt(markerAX, axisY), markerB: image.Pt(markerBX, axisY),
			markerW: markerW, markerH: markerH,
		}
	}
	tplScene := base().render()
	markerImg := image.NewNRGBA(image.Rect(0, 0, markerW, markerH))
	for y := 0; y < markerH; y++ {
		for x := 0; x < markerW; x++ {
			markerImg.SetNRGBA(x, y, tplScene.NRGBAAt(markerAX-markerW/2+x, axisY-markerH/2+y))
		}
	}
	png := func(img *image.NRGBA) []byte {
		b, err := pngBytes(img)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	winA := gapWindow{X: 4, Y: axisY - 22, Width: 64, Height: 44}
	winB := gapWindow{X: markerBX - 30, Y: axisY - 22, Width: 50, Height: 44}
	req := gapRequest{
		LineID:      "groove-V-008",
		Spacing:     float64(markerBX - markerAX),
		MinGap:      cell,
		MinContrast: minContrast,
		Tolerance:   0.08,
		MatchScore:  0.7,
		Markers: [2]gapMarkerIn{
			{Identity: "A", PNG: png(markerImg)},
			{Identity: "B", PNG: png(markerImg)},
		},
		Line:      gapStrip{From: 8, To: float64(markerBX-markerAX) - 8, Offset: -0.5, Width: 1},
		Bottom:    gapStrip{From: 8, To: float64(markerBX-markerAX) - 8, Offset: 6.5, Width: 1},
		Reference: gapStrip{From: 8, To: float64(markerBX-markerAX) - 8, Offset: 10.5, Width: 1},
	}
	return gapFixture{t: t, req: req, base: base, winA: winA, winB: winB,
		axisY: axisY, markerAX: markerAX, markerBX: markerBX, cell: cell}
}

func (fx gapFixture) frame(name string, sc gapScene) inspectFrame {
	return inspectFrame{Name: name, PNG: mustScenePNG(fx.t, sc)}
}

func mustScenePNG(t *testing.T, sc gapScene) []byte {
	b, err := pngBytes(sc.render())
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func (fx gapFixture) withSessions(baseScenes, rescanScenes []gapScene) gapRequest {
	req := fx.req
	bf := make([]inspectFrame, len(baseScenes))
	for i, sc := range baseScenes {
		bf[i] = fx.frame(sessionName("before", i), sc)
	}
	rf := make([]inspectFrame, len(rescanScenes))
	for i, sc := range rescanScenes {
		rf[i] = fx.frame(sessionName("after", i), sc)
	}
	req.Baseline = gapSessionIn{Name: "before-polish", Scale: 1.0, Frames: bf, Windows: [2]gapWindow{fx.winA, fx.winB}}
	req.Rescan = gapSessionIn{Name: "after-polish", Scale: 1.0, Frames: rf, Windows: [2]gapWindow{fx.winA, fx.winB}}
	return req
}

func sessionName(prefix string, i int) string {
	return prefix + "-" + string(rune('a'+i)) + ".png"
}

func sceneWithGaps(fx gapFixture, gaps [][2]float64) gapScene {
	sc := fx.base()
	sc.gaps = gaps
	return sc
}

// TestGapExampleMatchesSpecification 复现题目示例：
// 原扫缺口第 2–4 格、复扫第 4–6 格，最短缺口一格；第 5–6 格新增，第 2–3 格恢复，第 4 格持续。
func TestGapExampleMatchesSpecification(t *testing.T) {
	fx := newGapFixture(t)
	base := sceneWithGaps(fx, [][2]float64{{fx.cell, 4 * fx.cell}})
	rescan := sceneWithGaps(fx, [][2]float64{{3 * fx.cell, 6 * fx.cell}})
	report, err := inspectGaps(fx.withSessions([]gapScene{base}, []gapScene{rescan}))
	if err != nil {
		t.Fatal(err)
	}
	if report.Status != "comparable" {
		t.Fatalf("status=%s reason=%s", report.Status, report.Reason)
	}
	if len(report.NewGaps) != 1 || report.NewGaps[0].FromCell != 5 || report.NewGaps[0].ToCell != 6 {
		t.Fatalf("new gaps = %+v", report.NewGaps)
	}
	if len(report.RecoveredGaps) != 1 || report.RecoveredGaps[0].FromCell != 2 || report.RecoveredGaps[0].ToCell != 3 {
		t.Fatalf("recovered = %+v", report.RecoveredGaps)
	}
	if len(report.PersistentGaps) != 1 || report.PersistentGaps[0].FromCell != 4 {
		t.Fatalf("persistent = %+v", report.PersistentGaps)
	}
}

// TestGapOrderIndependent 重排原片顺序，结论必须一致（角色与标记端身份不变）。
func TestGapOrderIndependent(t *testing.T) {
	fx := newGapFixture(t)
	base1 := sceneWithGaps(fx, [][2]float64{{fx.cell, 4 * fx.cell}})
	base2 := sceneWithGaps(fx, [][2]float64{{fx.cell, 4 * fx.cell}})
	base2.seed = 3
	rescan1 := sceneWithGaps(fx, [][2]float64{{3 * fx.cell, 6 * fx.cell}})
	rescan2 := sceneWithGaps(fx, [][2]float64{{3 * fx.cell, 6 * fx.cell}})
	rescan2.seed = 5
	first, err := inspectGaps(fx.withSessions(
		[]gapScene{base1, base2}, []gapScene{rescan1, rescan2}))
	if err != nil {
		t.Fatal(err)
	}
	// 仅改变两组内部原片的排列顺序与文件名，物理场景完全相同。
	reorderedReq := fx.req
	reorderedReq.Baseline = gapSessionIn{Name: "before-polish", Scale: 1,
		Frames:  []inspectFrame{fx.frame("before-z.png", base2), fx.frame("before-a.png", base1)},
		Windows: [2]gapWindow{fx.winA, fx.winB}}
	reorderedReq.Rescan = gapSessionIn{Name: "after-polish", Scale: 1,
		Frames:  []inspectFrame{fx.frame("after-z.png", rescan2), fx.frame("after-a.png", rescan1)},
		Windows: [2]gapWindow{fx.winA, fx.winB}}
	second, err := inspectGaps(reorderedReq)
	if err != nil {
		t.Fatal(err)
	}
	regions := func(rs []gapRegion) [][2]int {
		out := [][2]int{}
		for _, r := range rs {
			out = append(out, [2]int{r.FromCell, r.ToCell})
		}
		return out
	}
	for _, kind := range []struct {
		name string
		a, b []gapRegion
	}{
		{"new", first.NewGaps, second.NewGaps},
		{"recovered", first.RecoveredGaps, second.RecoveredGaps},
		{"persistent", first.PersistentGaps, second.PersistentGaps},
	} {
		if !eq(regions(kind.a), regions(kind.b)) {
			t.Fatalf("%s gaps changed after reorder: %v vs %v", kind.name, regions(kind.a), regions(kind.b))
		}
	}
}

func eq(a, b [][2]int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestGapDimmingIsNotNewGap 整体变暗保持相对对比度，不得产生新增缺口。
func TestGapDimmingIsNotNewGap(t *testing.T) {
	fx := newGapFixture(t)
	base := sceneWithGaps(fx, [][2]float64{{fx.cell, 2 * fx.cell}})
	rescan := sceneWithGaps(fx, [][2]float64{{fx.cell, 2 * fx.cell}})
	rescan.dim = 0.5
	report, err := inspectGaps(fx.withSessions([]gapScene{base}, []gapScene{rescan}))
	if err != nil {
		t.Fatal(err)
	}
	if report.Status != "comparable" || len(report.NewGaps) != 0 {
		t.Fatalf("dimming produced new gaps: %+v", report)
	}
	if len(report.PersistentGaps) != 1 {
		t.Fatalf("original gap must persist: %+v", report.PersistentGaps)
	}
}

// TestGapDefocusIsIncomparable 局部失焦使参考细纹不可分辨，该范围必须报不可比较而非新增缺口。
func TestGapDefocusIsIncomparable(t *testing.T) {
	fx := newGapFixture(t)
	base := sceneWithGaps(fx, nil)
	blurred := sceneWithGaps(fx, [][2]float64{{5 * fx.cell, 8 * fx.cell}})
	blurred.blur = 4 // 参考细纹对比度塌缩
	report, err := inspectGaps(fx.withSessions([]gapScene{base}, []gapScene{blurred}))
	if err != nil {
		t.Fatal(err)
	}
	if report.Status != "incomparable" {
		t.Fatalf("defocus must be incomparable, got %s: %+v", report.Status, report.NewGaps)
	}
	if len(report.NewGaps) != 0 {
		t.Fatal("defocus must not create a reportable new gap")
	}
}

// TestGapHotspotDoesNotSplitRun 缺口中的孤立亮点不得把连续缺口切成多段。
func TestGapHotspotDoesNotSplitRun(t *testing.T) {
	fx := newGapFixture(t)
	base := sceneWithGaps(fx, nil)
	rescan := sceneWithGaps(fx, [][2]float64{{2 * fx.cell, 7 * fx.cell}})
	rescan.hotspot = true
	report, err := inspectGaps(fx.withSessions([]gapScene{base}, []gapScene{rescan}))
	if err != nil {
		t.Fatal(err)
	}
	if len(report.NewGaps) != 1 {
		t.Fatalf("expected one contiguous new gap, got %+v", report.NewGaps)
	}
	if report.NewGaps[0].FromCell != 3 || report.NewGaps[0].ToCell != 7 {
		t.Fatalf("hotspot split the run: %+v", report.NewGaps[0])
	}
}

// TestGapMarkerIdentityCheckedBeforeWindowCenter 查找窗中心附近的重复亮刻线
// 不能顶替真正的标记；身份核对失败时报不可比较。
func TestGapMarkerIdentityCheckedBeforeWindowCenter(t *testing.T) {
	fx := newGapFixture(t)
	base := sceneWithGaps(fx, nil)
	// 复扫起点窗内放一段更靠近窗口中心的诱饵刻线，但保留真实标记，匹配仍应锁定真实标记。
	rescan := sceneWithGaps(fx, nil)
	rescan.decoy = true
	report, err := inspectGaps(fx.withSessions([]gapScene{base}, []gapScene{rescan}))
	if err != nil {
		t.Fatal(err)
	}
	if report.Status != "comparable" {
		t.Fatalf("decoy broke identity: %s", report.Reason)
	}
	hit := report.Rescan.Markers[0]
	if !hit.Matched || int(hit.X) != fx.markerAX || int(hit.Y) != fx.axisY {
		t.Fatalf("marker matched decoy: %+v", hit)
	}
}

// TestGapMissingMarkerIsIncomparable 标记在查找窗内无法确认时整体不可比较。
func TestGapMissingMarkerIsIncomparable(t *testing.T) {
	fx := newGapFixture(t)
	base := sceneWithGaps(fx, nil)
	rescan := sceneWithGaps(fx, nil)
	// 复扫原片不含两端标记：查找窗内没有任何达到阈值的标记图样。
	req := fx.withSessions([]gapScene{base}, []gapScene{rescan})
	plain := fx.base()
	plain.noMarkers = true
	req.Rescan.Frames[0].PNG = mustScenePNG(t, plain)
	report, err := inspectGaps(req)
	if err != nil {
		t.Fatal(err)
	}
	if report.Status != "incomparable" || report.Reason == "" {
		t.Fatalf("expected incomparable with reason, got %+v", report)
	}
}

// TestGapScaleConversion 复扫换倍率：实体位置与长度按各自标定换算后仍对齐到同一格网。
func TestGapScaleConversion(t *testing.T) {
	fx := newGapFixture(t)
	base := sceneWithGaps(fx, [][2]float64{{fx.cell, 3 * fx.cell}})
	// 复扫图像整体放大两倍：像素尺寸、标记位置、缺口像素长度全部翻倍，scale 减半。
	big := fx.base()
	big.scale = 0.5
	big.width, big.height = 440, 240
	big.axisY = 104
	big.refOffset = 22
	big.markerA = image.Pt(48, 104)
	big.markerB = image.Pt(392, 104)
	big.gaps = [][2]float64{{2 * fx.cell, 4 * fx.cell}}
	req := fx.req
	png := mustScenePNG(t, big)
	winA := gapWindow{X: 8, Y: 104 - 44, Width: 128, Height: 88}
	winB := gapWindow{X: 392 - 60, Y: 104 - 44, Width: 100, Height: 88}
	req.Baseline = gapSessionIn{Name: "before-polish", Scale: 1,
		Frames:  []inspectFrame{{Name: "before.png", PNG: mustScenePNG(t, base)}},
		Windows: [2]gapWindow{fx.winA, fx.winB}}
	req.Rescan = gapSessionIn{Name: "after-polish", Scale: 0.5,
		Frames:  []inspectFrame{{Name: "after-2x.png", PNG: png}},
		Windows: [2]gapWindow{winA, winB}}
	report, err := inspectGaps(req)
	if err != nil {
		t.Fatal(err)
	}
	if report.Status != "comparable" {
		t.Fatalf("scale conversion failed: %s %s", report.Status, report.Reason)
	}
	if len(report.NewGaps) != 1 || report.NewGaps[0].FromCell != 4 {
		t.Fatalf("new gap across magnifications = %+v", report.NewGaps)
	}
	if len(report.RecoveredGaps) != 1 || report.RecoveredGaps[0].FromCell != 2 || report.RecoveredGaps[0].ToCell != 2 {
		t.Fatalf("recovered across magnifications = %+v", report.RecoveredGaps)
	}
	if report.Rescan.Spacing < 171.5 || report.Rescan.Spacing > 172.5 {
		t.Fatalf("rescanned spacing not converted to physical units: %v", report.Rescan.Spacing)
	}
}

// TestGapEvidencePointsBackToFrame 每个判定格都能点回所用原片与片内像素位置。
func TestGapEvidencePointsBackToFrame(t *testing.T) {
	fx := newGapFixture(t)
	base := sceneWithGaps(fx, [][2]float64{{fx.cell, 2 * fx.cell}})
	rescan := sceneWithGaps(fx, nil)
	report, err := inspectGaps(fx.withSessions([]gapScene{base}, []gapScene{rescan}))
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{"before-a.png": true, "after-a.png": true}
	for _, sess := range []gapSessionReport{report.Baseline, report.Rescan} {
		for _, cell := range sess.Cells {
			if cell.State == "incomparable" {
				continue
			}
			if cell.Evidence == nil || !names[cell.Evidence.Frame] {
				t.Fatalf("cell %d lacks traceable frame: %+v", cell.Index, cell.Evidence)
			}
			if cell.Evidence.LineBox.Width <= 0 || cell.Evidence.BottomBox.Width <= 0 || cell.Evidence.ReferenceBox.Width <= 0 {
				t.Fatalf("cell %d evidence boxes invalid: %+v", cell.Index, cell.Evidence)
			}
		}
	}
	if report.RecoveredGaps[0].BaselineFrames[0] == "" || report.RecoveredGaps[0].RescanFrames[0] == "" {
		t.Fatal("region must list actual source frames")
	}
}

// TestGapSpacingMismatchIsIncomparable 复扫标记实体间距与给定值不符时，身份配对不可信。
func TestGapSpacingMismatchIsIncomparable(t *testing.T) {
	fx := newGapFixture(t)
	base := sceneWithGaps(fx, nil)
	moved := fx.base()
	moved.markerB = image.Pt(fx.markerBX-20, fx.axisY) // 实体间距缩短 20，超过 8% 容差
	report, err := inspectGaps(fx.withSessions([]gapScene{base}, []gapScene{moved}))
	if err != nil {
		t.Fatal(err)
	}
	if report.Status != "incomparable" || report.Rescan.LineConfirmed {
		t.Fatalf("spacing mismatch must reject identity: %+v", report)
	}
}

// TestGapLocalEvidenceGapStaysUncompared 中段参考细纹缺失导致证据不足：
// 该段报不可比较，两侧仍可正常比较，且缺口不得跨过不可比较段合并。
func TestGapLocalEvidenceGapStaysUncompared(t *testing.T) {
	fx := newGapFixture(t)
	base := sceneWithGaps(fx, nil)
	// 复扫在第 5–7 格处参考细纹消失，同时主刻线也缺一段（模拟失焦区）。
	rescan := fx.base()
	rescan.gaps = [][2]float64{{4 * fx.cell, 8 * fx.cell}}
	rescan.refBreaks = [][2]float64{{4 * fx.cell, 7 * fx.cell}}
	report, err := inspectGaps(fx.withSessions([]gapScene{base}, []gapScene{rescan}))
	if err != nil {
		t.Fatal(err)
	}
	if report.Status != "comparable" {
		t.Fatalf("partial evidence must still compare the rest: %s", report.Reason)
	}
	var badCells []int
	for _, c := range report.Rescan.Cells {
		if c.State == "incomparable" {
			badCells = append(badCells, c.Index)
		}
	}
	if len(badCells) != 3 || badCells[0] != 5 || badCells[2] != 7 {
		t.Fatalf("incomparable cells = %v, want cells 5-7", badCells)
	}
	if len(report.Incomparable) != 1 || report.Incomparable[0].FromCell != 5 || report.Incomparable[0].ToCell != 7 {
		t.Fatalf("incomparable ranges = %+v", report.Incomparable)
	}
	// 第 8 格证据恢复且确认为缺口；第 5–7 格不可比，因此只有第 8 格进入新增清单。
	if len(report.NewGaps) != 1 || report.NewGaps[0].FromCell != 8 || report.NewGaps[0].ToCell != 8 {
		t.Fatalf("new gaps = %+v", report.NewGaps)
	}
}

// TestGapCoincidentMarkersRejected 两端标记重合时无法建立坐标，必须报不可比较而非除零崩溃。
func TestGapCoincidentMarkersRejected(t *testing.T) {
	fx := newGapFixture(t)
	base := sceneWithGaps(fx, nil)
	coincident := fx.base()
	coincident.markerB = coincident.markerA
	report, err := inspectGaps(fx.withSessions([]gapScene{base}, []gapScene{coincident}))
	if err != nil {
		t.Fatal(err)
	}
	if report.Status != "incomparable" || report.Rescan.LineConfirmed {
		t.Fatalf("coincident markers must be incomparable: %+v", report)
	}
}

// TestGapValidationRejectsBadInput 覆盖关键输入校验。
func TestGapValidationRejectsBadInput(t *testing.T) {
	fx := newGapFixture(t)
	base := sceneWithGaps(fx, nil)
	req := fx.withSessions([]gapScene{base}, []gapScene{base})
	cases := map[string]func(gapRequest) gapRequest{
		"empty line id":       func(r gapRequest) gapRequest { r.LineID = ""; return r },
		"negative min gap":    func(r gapRequest) gapRequest { r.MinGap = -1; return r },
		"duplicate markers":   func(r gapRequest) gapRequest { r.Markers[1].Identity = r.Markers[0].Identity; return r },
		"bad match threshold": func(r gapRequest) gapRequest { r.MatchScore = 1.5; return r },
		"zero scale":          func(r gapRequest) gapRequest { r.Rescan.Scale = 0; return r },
		"same session names":  func(r gapRequest) gapRequest { r.Rescan.Name = r.Baseline.Name; return r },
		"window out of frame": func(r gapRequest) gapRequest { r.Baseline.Windows[0].X = 9999; return r },
		"strip shorter than gap": func(r gapRequest) gapRequest {
			r.Line.To = r.Line.From + 1
			return r
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := inspectGaps(mutate(cloneGapRequest(req))); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func cloneGapRequest(r gapRequest) gapRequest {
	out := r
	out.Markers = [2]gapMarkerIn{r.Markers[0], r.Markers[1]}
	return out
}
