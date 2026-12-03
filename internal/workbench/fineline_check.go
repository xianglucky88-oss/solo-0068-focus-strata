package workbench

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

// 细线训练与核验的原片必须是普通不透明灰度 PNG。
func loadGray(planes []Plane) ([]frame, error) {
	stack, err := load(planes)
	if err != nil {
		return nil, err
	}
	for _, f := range stack {
		pix := f.rgb.Pix
		for i := 0; i < len(pix); i += 4 {
			if pix[i] != pix[i+1] || pix[i+1] != pix[i+2] {
				return nil, fmt.Errorf("%s：细线训练的原片必须为灰度 PNG", f.name)
			}
		}
	}
	return stack, nil
}

// 数据指纹：绑定普通合成参数与全部训练、留出数据（原片、细线区、同名点、串纹检查）。
// 原片或见证点一有变化，指纹即变，旧记录不能证明这批数据已通过。
func fingerprint(base baseParams, train, holdout []lineSet) string {
	payload := struct {
		baseParams
		Train   []lineSet `json:"train"`
		Holdout []lineSet `json:"holdout"`
	}{base, train, holdout}
	data, err := json.Marshal(payload)
	if err != nil {
		panic(err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func grayAt(f frame, x, y int) int {
	return int(f.rgb.NRGBAAt(x, y).R)
}

// 用一对候选参数评估一组数据：逐区核验主层并合成，再检查同名点与串纹。
func evalSet(set lineSet, base baseParams, radius int, strength float64) (setReport, error) {
	stack, err := loadGray(set.Planes)
	if err != nil {
		return setReport{}, err
	}
	w, h := stack[0].rgb.Rect.Dx(), stack[0].rgb.Rect.Dy()
	if err := checkRegions(set.Regions, w, h); err != nil {
		return setReport{}, err
	}
	for _, wn := range set.Witnesses {
		if wn.X < 0 || wn.X >= w || wn.Y < 0 || wn.Y >= h {
			return setReport{}, fmt.Errorf("同名点 (%d, %d) 超出参考图范围", wn.X, wn.Y)
		}
	}
	register(stack, base.Shift)
	box := overlap(stack)
	report := setReport{Name: set.Name, Pass: true}
	var overlays []overlay
	mains := make([]int, len(set.Regions))
	verified := make([]bool, len(set.Regions))
	for i, g := range set.Regions {
		rect := regionRect(g)
		rr := checkRegionReport{Index: i, Expect: g.Expect, X: rect.Min.X, Y: rect.Min.Y, Width: rect.Dx(), Height: rect.Dy()}
		ev := evalRegion(stack, box, g, radius)
		if !ev.ok {
			rr.Pass = false
			rr.Reason = ev.reason
			report.Pass = false
			report.Regions = append(report.Regions, rr)
			continue
		}
		weights := lineWeights(ev.evidence, ev.main, strength)
		if weights == nil {
			rr.Pass = false
			rr.Reason = "证据不足"
			report.Pass = false
			report.Regions = append(report.Regions, rr)
			continue
		}
		mains[i] = ev.main
		rr.Main = stack[ev.main].name
		rr.MainWeight = weights[ev.main]
		rr.Weights = weightReports(stack, weights)
		if rr.Main != g.Expect {
			rr.Pass = false
			rr.Reason = "主层与预期不符"
			report.Pass = false
			report.Regions = append(report.Regions, rr)
			continue
		}
		rr.Pass = true
		verified[i] = true
		overlays = append(overlays, overlay{rect, weights, ev.main})
		report.Regions = append(report.Regions, rr)
	}
	out := merge(stack, focusMaps(stack), box, base.request(), overlays)
	// 见证点按裁切前的参考坐标检查，读数取自下载图。
	for _, wn := range set.Witnesses {
		wr := witnessReport{X: wn.X, Y: wn.Y, Expect: wn.Expect, Tolerance: wn.Tolerance, Actual: -1, Diff: -1}
		cx, cy := wn.X-box.Min.X, wn.Y-box.Min.Y
		if cx < 0 || cy < 0 || cx >= box.Dx() || cy >= box.Dy() {
			wr.Reason = "同名点不在共同视野内"
			report.Pass = false
		} else {
			wr.Actual = int(out.photo.NRGBAAt(cx, cy).R)
			wr.Diff = abs(wr.Actual - wn.Expect)
			wr.Pass = wr.Diff <= wn.Tolerance
			if !wr.Pass {
				report.Pass = false
			}
		}
		report.Witnesses = append(report.Witnesses, wr)
	}
	// 串纹：下载图实测读数与主层原片读数之差不得超过允许幅度。
	for i, g := range set.Regions {
		if g.Probe == nil || !verified[i] {
			continue
		}
		main := stack[mains[i]]
		pr := probeReport{Crosstalk: g.Probe.Crosstalk, Pass: true}
		for slot, p := range map[string]offset{"line": g.Probe.Line, "background": g.Probe.Background} {
			pr0 := pointReport{X: p.X, Y: p.Y, Expect: grayAt(main, p.X+main.shift.X, p.Y+main.shift.Y)}
			pr0.Actual = int(out.photo.NRGBAAt(p.X-box.Min.X, p.Y-box.Min.Y).R)
			pr0.Diff = abs(pr0.Actual - pr0.Expect)
			if pr0.Diff > g.Probe.Crosstalk {
				pr.Pass = false
			}
			if slot == "line" {
				pr.Line = pr0
			} else {
				pr.Background = pr0
			}
		}
		if !pr.Pass {
			report.Regions[i].Pass = false
			report.Pass = false
		}
		report.Regions[i].Probe = &pr
	}
	return report, nil
}

func evalSets(sets []lineSet, base baseParams, radius int, strength float64) ([]setReport, error) {
	out := make([]setReport, 0, len(sets))
	for _, set := range sets {
		report, err := evalSet(set, base, radius, strength)
		if err != nil {
			return nil, err
		}
		out = append(out, report)
	}
	return out, nil
}

func allPass(reports []setReport) bool {
	for _, r := range reports {
		if !r.Pass {
			return false
		}
	}
	return true
}

// 训练：只用训练组按候选顺序选出首对全部通过的共用参数，再用留出组核验这一对。
// 留出组一旦失败即报告发生冲突的实际点差，保留旧设置，不再尝试其他参数。
func train(r trainRequest) (*trainResponse, *trainFailure) {
	if err := validateTrain(r); err != nil {
		return nil, &trainFailure{Error: err.Error()}
	}
	fp := fingerprint(r.baseParams, r.Train, r.Holdout)
	var pairs []pairReport
	for _, radius := range r.Candidates.Radius {
		for _, strength := range r.Candidates.Strength {
			pair := pairReport{Radius: radius, Strength: strength, Pass: true}
			for _, set := range r.Train {
				report, err := evalSet(set, r.baseParams, radius, strength)
				if err != nil {
					return nil, &trainFailure{Error: err.Error()}
				}
				pair.Sets = append(pair.Sets, report)
				if !report.Pass {
					pair.Pass = false
					break
				}
			}
			if !pair.Pass {
				pairs = append(pairs, pair)
				continue
			}
			setting := lineSetting{Radius: radius, Strength: strength, Fingerprint: fp}
			holdout, err := evalSets(r.Holdout, r.baseParams, radius, strength)
			if err != nil {
				return nil, &trainFailure{Error: err.Error()}
			}
			if !allPass(holdout) {
				return nil, &trainFailure{Error: "留出组核验失败，保留旧设置", Setting: &setting, Conflicts: holdout}
			}
			return &trainResponse{Setting: setting, Train: pair.Sets, Holdout: holdout}, nil
		}
	}
	return nil, &trainFailure{Error: "没有通过全部训练组的候选参数", Pairs: pairs}
}

// 核验：重算数据指纹并只用设置中的这对参数复核全部训练与留出组。
func verify(r verifyRequest) (*verifyResponse, error) {
	if err := validateVerify(r); err != nil {
		return nil, err
	}
	fp := fingerprint(r.baseParams, r.Train, r.Holdout)
	trainReports, err := evalSets(r.Train, r.baseParams, r.Setting.Radius, r.Setting.Strength)
	if err != nil {
		return nil, err
	}
	holdoutReports, err := evalSets(r.Holdout, r.baseParams, r.Setting.Radius, r.Setting.Strength)
	if err != nil {
		return nil, err
	}
	match := fp == r.Setting.Fingerprint
	return &verifyResponse{
		Valid:            match && allPass(trainReports) && allPass(holdoutReports),
		Fingerprint:      fp,
		FingerprintMatch: match,
		Setting:          r.Setting,
		Train:            trainReports,
		Holdout:          holdoutReports,
	}, nil
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
