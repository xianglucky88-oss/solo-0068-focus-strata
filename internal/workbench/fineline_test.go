package workbench

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func postJSON(t *testing.T, handler http.Handler, path string, input any) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body)))
	return response
}

func demoTrainRequest(t *testing.T) trainRequest {
	t.Helper()
	bundle := finelineDemo()
	if len(bundle.Train.Train) == 0 || len(bundle.Train.Holdout) == 0 {
		t.Fatal("演示缺少训练组或留出组")
	}
	return bundle.Train
}

func TestFinelineDemoTrain(t *testing.T) {
	handler := Handler()
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/fineline/demo", nil))
	if response.Code != 200 {
		t.Fatalf("demo: HTTP %d", response.Code)
	}
	var bundle finelineDemoBundle
	if err := json.NewDecoder(response.Body).Decode(&bundle); err != nil {
		t.Fatal(err)
	}
	res := postJSON(t, handler, "/api/fineline/train", bundle.Train)
	if res.Code != 200 {
		t.Fatalf("train: HTTP %d %s", res.Code, res.Body)
	}
	var out trainResponse
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if out.Setting.Radius != 2 || out.Setting.Strength != 3 {
		t.Fatalf("应按候选顺序选出首对共用参数，得到 %+v", out.Setting)
	}
	if len(out.Setting.Fingerprint) != 64 {
		t.Fatalf("设置记录缺少数据指纹：%+v", out.Setting)
	}
	for _, set := range append(out.Train, out.Holdout...) {
		if !set.Pass {
			t.Fatalf("组 %s 未通过：%+v", set.Name, set)
		}
		for _, region := range set.Regions {
			if region.Main != region.Expect || region.MainWeight <= 0 {
				t.Fatalf("区 %d 主层核验异常：%+v", region.Index, region)
			}
			if region.Probe == nil || !region.Probe.Pass {
				t.Fatalf("区 %d 串纹检查缺失或未通过：%+v", region.Index, region)
			}
			positive := 0
			for _, w := range region.Weights {
				if w.Weight <= 0 {
					t.Fatalf("参与混合的来源权重必须大于零：%+v", w)
				}
				positive++
			}
			if positive < 2 {
				t.Fatalf("干净校样有两层以上有效证据时贡献都须大于零：%+v", region.Weights)
			}
		}
		for _, wn := range set.Witnesses {
			if !wn.Pass || wn.Diff > wn.Tolerance {
				t.Fatalf("同名点未通过：%+v", wn)
			}
		}
	}
}

func TestFinelineCandidateOrder(t *testing.T) {
	req := demoTrainRequest(t)
	req.Candidates = lineCandidates{Radius: []int{3, 2}, Strength: []float64{5, 3}}
	out, failure := train(req)
	if failure != nil {
		t.Fatalf("训练失败：%+v", failure)
	}
	if out.Setting.Radius != 3 || out.Setting.Strength != 5 {
		t.Fatalf("并列时应按预先给定的候选顺序取，得到 %+v", out.Setting)
	}
}

func TestFinelineHoldoutConflict(t *testing.T) {
	req := demoTrainRequest(t)
	// 篡改一个留出组同名点：期望读数取反方向极端值且容差为零。
	target := &req.Holdout[0].Witnesses[0]
	if target.Expect < 128 {
		target.Expect = 255
	} else {
		target.Expect = 0
	}
	target.Tolerance = 0
	out, failure := train(req)
	if out != nil || failure == nil {
		t.Fatal("留出组冲突时不得产出新设置")
	}
	if failure.Setting == nil || len(failure.Conflicts) == 0 {
		t.Fatalf("应报告冲突的候选参数与实际点差：%+v", failure)
	}
	wn := failure.Conflicts[0].Witnesses[0]
	if wn.Pass || wn.Diff <= 0 || wn.Actual < 0 {
		t.Fatalf("冲突报告应包含发生冲突的实际点差：%+v", wn)
	}
	// 一旦留出失败即停止，不得尝试其他参数：冲突报告只对应选出的那一对。
	if failure.Pairs != nil {
		t.Fatal("留出组核验失败后不应继续评估其他参数")
	}
}

func TestFinelineVerify(t *testing.T) {
	req := demoTrainRequest(t)
	out, failure := train(req)
	if failure != nil {
		t.Fatalf("训练失败：%+v", failure)
	}
	check := verifyRequest{Setting: out.Setting, baseParams: req.baseParams, Train: req.Train, Holdout: req.Holdout}
	verdict, err := verify(check)
	if err != nil {
		t.Fatal(err)
	}
	if !verdict.Valid || !verdict.FingerprintMatch {
		t.Fatalf("同一批数据应核验有效：%+v", verdict)
	}
	// 见证点一有变化，旧记录即不能证明这批数据已通过。
	moved := check
	moved.Train = append([]lineSet(nil), check.Train...)
	moved.Train[0].Witnesses = append([]witness(nil), check.Train[0].Witnesses...)
	moved.Train[0].Witnesses[0].Tolerance++
	verdict, err = verify(moved)
	if err != nil {
		t.Fatal(err)
	}
	if verdict.Valid || verdict.FingerprintMatch {
		t.Fatal("见证点变化后旧记录必须失效")
	}
	// 原片一有变化，旧记录同样失效。
	altered := check
	altered.Holdout = append([]lineSet(nil), check.Holdout...)
	altered.Holdout[0].Planes = append([]Plane(nil), check.Holdout[0].Planes...)
	img, err := decode(altered.Holdout[0].Planes[0].PNG)
	if err != nil {
		t.Fatal(err)
	}
	p := img.NRGBAAt(100, 100)
	p.R ^= 1
	p.G = p.R
	p.B = p.R
	img.SetNRGBA(100, 100, p)
	png, err := pngBytes(img)
	if err != nil {
		t.Fatal(err)
	}
	altered.Holdout[0].Planes[0].PNG = png
	verdict, err = verify(altered)
	if err != nil {
		t.Fatal(err)
	}
	if verdict.Valid || verdict.FingerprintMatch {
		t.Fatal("原片变化后旧记录必须失效")
	}
}

func TestFinelineTrainRequiresGray(t *testing.T) {
	req := demoTrainRequest(t)
	color, err := pngBytes(specimen(240, 160))
	if err != nil {
		t.Fatal(err)
	}
	req.Train[0].Planes[0].PNG = color
	_, failure := train(req)
	if failure == nil || !bytes.Contains([]byte(failure.Error), []byte("灰度")) {
		t.Fatalf("细线训练的原片必须为灰度 PNG：%+v", failure)
	}
}
