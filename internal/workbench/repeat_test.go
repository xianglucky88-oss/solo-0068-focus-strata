package workbench

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

// ---- 可控复拍场景夹具 ----

type rpBlob struct {
	x, y, r int
	c       color.NRGBA
}

func rpClamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// rpScene 构造带固定标记与一条高亮静止细丝的场景。
func rpScene(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := 118 + int(10*math.Sin(float64(x)*0.21)+8*math.Cos(float64(y)*0.17)+6*math.Sin(float64((x+y))*0.11))
			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8(rpClamp(v, 0, 255)),
				G: uint8(rpClamp(v+4, 0, 255)),
				B: uint8(rpClamp(v-6, 0, 255)),
				A: 255,
			})
		}
	}
	for _, m := range []image.Point{{12, 12}, {w - 12, 12}, {12, h - 12}, {w - 12, h - 12}} {
		drawRepeatMarker(img, m.X, m.Y)
	}
	filament := color.NRGBA{242, 240, 214, 255}
	for x := 20; x <= 100; x++ {
		img.SetNRGBA(x, 45, filament)
		img.SetNRGBA(x, 46, filament)
	}
	return img
}

func rpRender(scene *image.NRGBA, blurR int, shift offset, blobs []rpBlob) []byte {
	w, h := scene.Rect.Dx(), scene.Rect.Dy()
	out := image.NewNRGBA(scene.Rect)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			u := rpClamp(x-shift.X, 0, w-1)
			v := rpClamp(y-shift.Y, 0, h-1)
			var sr, sg, sb, n int
			for dy := -blurR; dy <= blurR; dy++ {
				for dx := -blurR; dx <= blurR; dx++ {
					p := scene.NRGBAAt(rpClamp(u+dx, 0, w-1), rpClamp(v+dy, 0, h-1))
					sr += int(p.R)
					sg += int(p.G)
					sb += int(p.B)
					n++
				}
			}
			out.SetNRGBA(x, y, color.NRGBA{
				R: uint8(sr / n), G: uint8(sg / n), B: uint8(sb / n), A: 255,
			})
		}
	}
	for _, b := range blobs {
		drawRepeatBlob(out, b.x, b.y, b.r, b.c)
	}
	b, err := pngBytes(out)
	if err != nil {
		panic(err)
	}
	return b
}

func rpGroup(name string, pngs ...[]byte) PlaneGroup {
	shots := make([]Shot, len(pngs))
	for i, p := range pngs {
		shots[i] = Shot{Name: fmt.Sprintf("%s-%d.png", name, i+1), PNG: p}
	}
	return PlaneGroup{Name: name, Shots: shots}
}

func rpDecode(t *testing.T, data []byte) *image.NRGBA {
	t.Helper()
	img, err := decode(data)
	if err != nil {
		t.Fatalf("decode output PNG: %v", err)
	}
	return img
}

func rpCountColorNear(img *image.NRGBA, target color.NRGBA, tau float64) int {
	count := 0
	for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
		for x := img.Rect.Min.X; x < img.Rect.Max.X; x++ {
			if rgbDist(img.NRGBAAt(x, y), target) <= tau {
				count++
			}
		}
	}
	return count
}

func rpDumpArtifacts(t *testing.T, tag string, out result) {
	t.Helper()
	if os.Getenv("REPEAT_ARTIFACTS") == "" {
		return
	}
	if err := os.WriteFile("/tmp/rep-"+tag+"-fused.png", out.Fused, 0o644); err != nil {
		t.Log(err)
	}
	if err := os.WriteFile("/tmp/rep-"+tag+"-sources.png", out.Sources, 0o644); err != nil {
		t.Log(err)
	}
	if err := os.WriteFile("/tmp/rep-"+tag+"-conf.png", out.Confidence, 0o644); err != nil {
		t.Log(err)
	}
}

// TestRepeatBurstPreservesFilamentAndRejectsParticle 覆盖题目主场景：
// 同一高度三张复拍含小幅漂移，移动微粒在第 2 张遮住静止细丝；
// 择优与加权两种模式都必须保留细丝及其焦层来源，且成片无微粒副本。
func TestRepeatBurstPreservesFilamentAndRejectsParticle(t *testing.T) {
	const w, h = 120, 90
	scene := rpScene(w, h)
	particle := color.NRGBA{205, 52, 48, 255}
	filament := color.NRGBA{242, 240, 214, 255}

	g0Shift := []offset{{0, 0}, {1, 1}, {-1, 0}}
	g0Blobs := [][]rpBlob{
		{{x: 90, y: 20, r: 2, c: particle}},
		{{x: 61, y: 46, r: 3, c: particle}}, // 对齐后恰好盖住共同坐标 (60,45) 的细丝
		{{x: 29, y: 70, r: 2, c: particle}},
	}
	g0png := [3][]byte{}
	for i := 0; i < 3; i++ {
		g0png[i] = rpRender(scene, 0, g0Shift[i], g0Blobs[i])
	}
	g1Shift := []offset{{2, -1}, {3, -1}, {2, 0}}
	g1png := [3][]byte{}
	for i := 0; i < 3; i++ {
		g1png[i] = rpRender(scene, 2, g1Shift[i], nil) // 另一高度整体轻度失焦、复拍干净
	}

	base := request{
		Groups: []PlaneGroup{
			rpGroup("h0-filament", g0png[0], g0png[1], g0png[2]),
			rpGroup("h1-background", g1png[0], g1png[1], g1png[2]),
		},
		Shift: 4, Radius: 2, Sharpness: 4,
	}
	const fx, fy = 60, 45 // 细丝上被微粒遮过的共同坐标

	for _, mode := range []string{"hard", "soft"} {
		t.Run(mode, func(t *testing.T) {
			req := base
			req.Mode = mode
			out, err := run(req)
			if err != nil {
				t.Fatal(err)
			}
			rpDumpArtifacts(t, mode, out)
			t.Logf("%s crop=%dx%d origin=(%d,%d)", mode, out.Width, out.Height, out.X, out.Y)
			for i, p := range out.Planes {
				t.Logf("plane[%d] %s shots=%d cross=%+v evidence=%.3f pixels=%d shifts=%+v note=%s",
					i, p.Name, p.Shots, p.Shift, p.Evidence, p.Pixels, p.ShotShifts, p.Note)
			}
			if !out.MultiShot || out.RepeatGroups != 2 {
				t.Fatalf("multi-shot flags wrong: %+v", out)
			}
			if out.Planes[0].Shots != 3 || !out.Planes[0].Repeats || out.Planes[0].Evidence < 0.9 {
				t.Fatalf("h0 repeat evidence missing: %+v", out.Planes[0])
			}
			if out.Planes[1].Shots != 3 || out.Planes[1].Evidence < 0.9 {
				t.Fatalf("h1 repeat evidence missing: %+v", out.Planes[1])
			}
			total := 0
			for _, p := range out.Planes {
				total += p.Pixels
			}
			if total != out.Width*out.Height {
				t.Fatalf("source coverage %d != %d", total, out.Width*out.Height)
			}

			fused := rpDecode(t, out.Fused)
			sources := rpDecode(t, out.Sources)
			conf := rpDecode(t, out.Confidence)

			// 1) 画面上不能留下移动微粒的副本。
			if n := rpCountColorNear(fused, particle, 0.18); n != 0 {
				t.Fatalf("%s: found %d particle-colored pixels in fused output", mode, n)
			}
			// 2) 被遮细丝位置仍应是细丝颜色（hard 取干净原片；soft 以 h0 为主）。
			ox, oy := fx-out.X, fy-out.Y
			got := fused.NRGBAAt(ox, oy)
			if rgbDist(got, filament) > 0.35 {
				t.Fatalf("%s: filament pixel at (%d,%d) = %v, want near %v", mode, fx, fy, got, filament)
			}
			// 3) 来源图在细丝处仍标记焦层高度 h0 的颜色。
			src := sources.NRGBAAt(ox, oy)
			if src != planeColors[0] {
				t.Fatalf("%s: source at filament = %v, want h0 color %v", mode, src, planeColors[0])
			}
			certainty := conf.NRGBAAt(ox, oy).R
			if certainty < 120 {
				t.Fatalf("%s: confidence at filament too low: %d/255", mode, certainty)
			}
		})
	}
}

// TestRepeatFallbackToConfirmedHeight 验证：一个高度在某处始终只有失焦/瞬时内容时，
// 另一高度的重复观测能确认背景，来源应落到后者。
func TestRepeatFallbackToConfirmedHeight(t *testing.T) {
	const w, h = 120, 90
	scene := rpScene(w, h)
	particle := color.NRGBA{205, 52, 48, 255}
	target := image.Pt(60, 45)

	// h0：整体严重失焦（细丝塌缩），三张复拍各有一个位置不同的锐利微粒尖峰。
	h0Shift := []offset{{0, 0}, {1, 0}, {0, 1}}
	h0Blobs := [][]rpBlob{
		{{x: 30, y: 20, r: 2, c: particle}},
		{{x: 90, y: 70, r: 2, c: particle}},
		{{x: 70, y: 30, r: 2, c: particle}},
	}
	h0png := [3][]byte{}
	for i := 0; i < 3; i++ {
		h0png[i] = rpRender(scene, 4, h0Shift[i], h0Blobs[i])
	}
	// h1：三张干净、锐利、仅有漂移的复拍，能确认同一细丝背景。
	h1Shift := []offset{{0, 0}, {1, 1}, {-1, 0}}
	h1png := [3][]byte{}
	for i := 0; i < 3; i++ {
		h1png[i] = rpRender(scene, 0, h1Shift[i], nil)
	}
	req := request{
		Groups: []PlaneGroup{
			rpGroup("h0-defocused", h0png[0], h0png[1], h0png[2]),
			rpGroup("h1-confirmed", h1png[0], h1png[1], h1png[2]),
		},
		Shift: 4, Radius: 2, Mode: "hard", Sharpness: 4,
	}
	out, err := run(req)
	if err != nil {
		t.Fatal(err)
	}
	rpDumpArtifacts(t, "fallback", out)
	for i, p := range out.Planes {
		t.Logf("plane[%d] %s pixels=%d evidence=%.3f shift=%+v", i, p.Name, p.Pixels, p.Evidence, p.Shift)
	}
	sources := rpDecode(t, out.Sources)
	fused := rpDecode(t, out.Fused)
	ox, oy := target.X-out.X, target.Y-out.Y
	if got := sources.NRGBAAt(ox, oy); got != planeColors[1] {
		t.Fatalf("fallback source at target = %v, want confirmed height %v", got, planeColors[1])
	}
	if n := rpCountColorNear(fused, particle, 0.18); n != 0 {
		t.Fatalf("fallback output contains %d particle pixels", n)
	}
}

// TestRepeatNoConsensusGate 直接构造一个高度在目标像素三张复拍互相矛盾
// （无可信静止内容）的情形，确认该高度被证据门排除并采用另一高度。
func TestRepeatNoConsensusGate(t *testing.T) {
	const w, h = 64, 64
	scene := rpScene(w, h)
	// 目标共同坐标 (32,32)；h0 三张片在对齐后的目标处各画一块不同颜色的锐边补丁。
	colors := [3]color.NRGBA{
		{220, 60, 60, 255}, {60, 220, 60, 255}, {60, 90, 220, 255},
	}
	shifts := []offset{{0, 0}, {1, 0}, {0, 1}}
	h0png := [3][]byte{}
	for i := 0; i < 3; i++ {
		img := rpRender(scene, 0, shifts[i], nil)
		decoded := rpDecode(t, img)
		cx, cy := 32+shifts[i].X, 32+shifts[i].Y
		for y := cy - 3; y <= cy+3; y++ {
			for x := cx - 3; x <= cx+3; x++ {
				decoded.SetNRGBA(x, y, colors[i])
			}
		}
		b, err := pngBytes(decoded)
		if err != nil {
			t.Fatal(err)
		}
		h0png[i] = b
	}
	// h1 三张一致的干净复拍（含一条在 (32,32) 附近的高对比标记）。
	h1png := [3][]byte{}
	for i := 0; i < 3; i++ {
		h1png[i] = rpRender(scene, 0, shifts[i], nil)
	}
	req := request{
		Groups: []PlaneGroup{
			rpGroup("h0-chaotic", h0png[0], h0png[1], h0png[2]),
			rpGroup("h1-stable", h1png[0], h1png[1], h1png[2]),
		},
		Shift: 3, Radius: 1, Mode: "hard", Sharpness: 4,
	}
	out, err := run(req)
	if err != nil {
		t.Fatal(err)
	}
	sources := rpDecode(t, out.Sources)
	ox, oy := 32-out.X, 32-out.Y
	if got := sources.NRGBAAt(ox, oy); got != planeColors[1] {
		t.Fatalf("chaotic height must be gated out at target, source=%v want %v", got, planeColors[1])
	}
}

// TestGroupedSingleShotsMatchLegacy 保证每个高度只有一张时，
// 复拍组路径与旧 planes 路径产出逐字节一致的结果。
func TestGroupedSingleShotsMatchLegacy(t *testing.T) {
	d := demo()
	grouped := request{Shift: d.Shift, Radius: d.Radius, Mode: d.Mode, Sharpness: d.Sharpness}
	for _, p := range d.Planes {
		grouped.Groups = append(grouped.Groups, PlaneGroup{
			Name:  p.Name,
			Shots: []Shot{{Name: p.Name, PNG: p.PNG}},
		})
	}
	legacy, err := run(d)
	if err != nil {
		t.Fatal(err)
	}
	viaGroups, err := run(grouped)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(legacy.Fused, viaGroups.Fused) ||
		!bytes.Equal(legacy.Sources, viaGroups.Sources) ||
		!bytes.Equal(legacy.Confidence, viaGroups.Confidence) {
		t.Fatal("single-shot grouped path must reproduce legacy output bytes")
	}
	if legacy.Width != viaGroups.Width || legacy.Height != viaGroups.Height {
		t.Fatalf("crop mismatch legacy=%dx%d groups=%dx%d", legacy.Width, legacy.Height, viaGroups.Width, viaGroups.Height)
	}
	for i := range legacy.Planes {
		a, b := legacy.Planes[i], viaGroups.Planes[i]
		if a.Shift != b.Shift || a.Pixels != b.Pixels || a.Name != b.Name {
			t.Fatalf("stats mismatch at %d: legacy=%+v groups=%+v", i, a, b)
		}
		if b.Shots != 1 || b.Repeats || !b.MissingRepeat {
			t.Fatalf("single-shot stats wrong: %+v", b)
		}
	}
}

// TestRepeatHTTPJSONAliases 验证 HTTP 层接受规范 groups 与 planes[].frames 别名，
// 且旧的未知顶层字段仍返回 400。
func TestRepeatHTTPJSONAliases(t *testing.T) {
	handler := Handler()
	scene := rpScene(96, 72)
	p := func(shift offset) []byte { return rpRender(scene, 0, shift, nil) }
	canonical := request{
		Groups: []PlaneGroup{
			rpGroup("a", p(offset{}), p(offset{1, 0}), p(offset{0, 1})),
			rpGroup("b", p(offset{2, -1}), p(offset{3, -1}), p(offset{2, 0})),
		},
		Shift: 4, Radius: 2, Mode: "hard", Sharpness: 4,
	}
	body, err := json.Marshal(canonical)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/run", bytes.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("canonical groups POST: %d %s", rec.Code, rec.Body.String())
	}
	var out result
	if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if len(out.Planes) != 2 || out.Planes[0].Shots != 3 {
		t.Fatalf("unexpected stats: %+v", out.Planes)
	}

	// planes[].frames 别名 + base64（[]byte 经 JSON 自动 base64）。
	type jsonShot struct {
		Name string `json:"name"`
		PNG  []byte `json:"png"`
	}
	type jsonPlane struct {
		Name   string     `json:"name"`
		Frames []jsonShot `json:"frames"`
	}
	aliasReq := struct {
		Planes    []jsonPlane `json:"planes"`
		Shift     int         `json:"shift"`
		Radius    int         `json:"radius"`
		Mode      string      `json:"mode"`
		Sharpness float64     `json:"sharpness"`
	}{
		Planes: []jsonPlane{
			{Name: "a", Frames: []jsonShot{{Name: "a1", PNG: p(offset{})}, {Name: "a2", PNG: p(offset{1, 0})}, {Name: "a3", PNG: p(offset{0, 1})}}},
			{Name: "b", Frames: []jsonShot{{Name: "b1", PNG: p(offset{2, -1})}, {Name: "b2", PNG: p(offset{3, -1})}, {Name: "b3", PNG: p(offset{2, 0})}}},
		},
		Shift: 4, Radius: 2, Mode: "soft", Sharpness: 4,
	}
	aliasBody, err := json.Marshal(aliasReq)
	if err != nil {
		t.Fatal(err)
	}
	var decoded request
	if err := json.Unmarshal(aliasBody, &decoded); err != nil {
		t.Fatal(err)
	}
	if len(decoded.Groups) != 2 || len(decoded.Groups[0].Shots) != 3 {
		t.Fatalf("alias unmarshal failed: %+v", decoded.Groups)
	}
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, httptest.NewRequest(http.MethodPost, "/api/run", bytes.NewReader(aliasBody)))
	if rec2.Code != http.StatusOK {
		t.Fatalf("planes.frames POST: %d %s", rec2.Code, rec2.Body.String())
	}

	// 未知顶层字段仍必须被拒（400），保持旧接口严格性。
	bad := httptest.NewRecorder()
	handler.ServeHTTP(bad, httptest.NewRequest(http.MethodPost, "/api/run", bytes.NewBufferString(`{"unexpected":true}`)))
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("unknown field: HTTP %d want 400", bad.Code)
	}
}

// TestRepeatDemoEndpoint 验证复拍演示端点可用、回传结构能再次提交，
// 且统计中能查到缺少复拍依据的单张高度。
func TestRepeatDemoEndpoint(t *testing.T) {
	handler := Handler()
	for _, path := range []string{"/api/demo-repeats", "/api/demo?variant=repeat"} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK || rec.Body.Len() == 0 {
			t.Fatalf("GET %s: %d", path, rec.Code)
		}
		demoBody := append([]byte(nil), rec.Body.Bytes()...)
		var req request
		if err := json.NewDecoder(bytes.NewReader(demoBody)).Decode(&req); err != nil {
			t.Fatalf("decode demo %s: %v", path, err)
		}
		if len(req.Groups) != 3 {
			t.Fatalf("%s: want 3 groups, got %d", path, len(req.Groups))
		}
		hasSingle := false
		for _, g := range req.Groups {
			if len(g.Shots) == 1 {
				hasSingle = true
			}
		}
		if !hasSingle {
			t.Fatalf("%s: demo should include a single-shot height", path)
		}
		post := httptest.NewRecorder()
		handler.ServeHTTP(post, httptest.NewRequest(http.MethodPost, "/api/run", bytes.NewReader(demoBody)))
		if post.Code != http.StatusOK {
			t.Fatalf("run repeat demo: %d %s", post.Code, post.Body.String())
		}
		var out result
		if err := json.NewDecoder(post.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
		var missing []string
		for _, p := range out.Planes {
			if p.Shots < 2 || p.MissingRepeat {
				missing = append(missing, p.Name)
			}
		}
		if len(missing) != 1 {
			t.Fatalf("want exactly one height lacking repeats, got %v", missing)
		}
		fused := rpDecode(t, out.Fused)
		particle := color.NRGBA{214, 61, 54, 255}
		if n := rpCountColorNear(fused, particle, 0.18); n != 0 {
			t.Fatalf("repeat demo fused image has %d particle pixels", n)
		}
		rpDumpArtifacts(t, "demo", out)
	}
}

// TestRepeatVoteExcludesTransientFocusSpike 直接验证“被排除的瞬时高焦度
// 不计入置信度”：三张平滑复拍中只有一张含锐利微粒时，组证据取稳健中位数，
// 不被该张的高焦度尖峰抬高，干净代表也必须来自静止片。
func TestRepeatVoteExcludesTransientFocusSpike(t *testing.T) {
	const w, h = 64, 64
	scene := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := 128 + int(6*math.Sin(float64(x)*0.05)+6*math.Cos(float64(y)*0.07))
			scene.SetNRGBA(x, y, color.NRGBA{R: uint8(rpClamp(v, 0, 255)), G: uint8(rpClamp(v, 0, 255)), B: uint8(rpClamp(v, 0, 255)), A: 255})
		}
	}
	particle := color.NRGBA{12, 12, 16, 255}
	pngs := [3][]byte{}
	for i := 0; i < 3; i++ {
		var blobs []rpBlob
		if i == 1 {
			blobs = []rpBlob{{x: 32, y: 32, r: 2, c: particle}}
		}
		pngs[i] = rpRender(scene, 0, offset{}, blobs)
	}
	gs, err := loadGroups([]PlaneGroup{rpGroup("smooth", pngs[0], pngs[1], pngs[2])})
	if err != nil {
		t.Fatal(err)
	}
	g := gs[0]
	const tx, ty, winR = 32, 32, 2
	v := g.vote(tx, ty, winR)
	cleanScore := g.shots[0].focus.mean(tx, ty, winR)
	spikeScore := g.shots[1].focus.mean(tx, ty, winR)
	t.Logf("vote score=%.4f clean=%.4f spike=%.4f support=%d cleanpx=%v", v.score, cleanScore, spikeScore, v.support, v.clean)
	if spikeScore <= cleanScore*1.5 {
		t.Fatalf("fixture should create a transient focus spike: clean=%.4f spike=%.4f", cleanScore, spikeScore)
	}
	if v.score >= spikeScore*0.8 {
		t.Fatalf("robust group score must exclude the isolated spike: vote=%.4f spike=%.4f", v.score, spikeScore)
	}
	if math.Abs(v.score-cleanScore) > math.Max(1e-6, cleanScore*0.5) {
		t.Fatalf("group score should track the clean repeats: vote=%.4f clean=%.4f", v.score, cleanScore)
	}
	if rgbDist(v.clean, particle) < 0.3 {
		t.Fatalf("clean representative must be a stationary pixel, got particle-like %v", v.clean)
	}
}
