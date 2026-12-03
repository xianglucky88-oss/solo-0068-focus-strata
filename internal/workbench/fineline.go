package workbench

import (
	"fmt"
	"image"
)

// 细线区：参考图上一段水平或垂直的短中心段加两侧取样范围，坐标均为裁切前的参考坐标。
type lineRegion struct {
	Axis   string     `json:"axis"`             // "h" 水平细线，"v" 垂直细线
	X      int        `json:"x"`                // 中心段起点
	Y      int        `json:"y"`                // 中心段起点（线中心）
	Length int        `json:"length"`           // 中心段长度（像素）
	Width  int        `json:"width"`            // 线宽（像素）
	Range  int        `json:"range"`            // 两侧取样范围（距线中心）
	Expect string     `json:"expect,omitempty"` // 预期保留的主层（训练与留出组必填）
	Probe  *probePair `json:"probe,omitempty"`  // 亮纹与旁边背景的串纹检查（训练与留出组必填）
}

// 亮纹像素与旁边背景像素的串纹上限。
type probePair struct {
	Line       offset `json:"line"`
	Background offset `json:"background"`
	Crosstalk  int    `json:"crosstalk"`
}

// 原片同名点：裁切前参考坐标、期望读数与容差。
type witness struct {
	X         int `json:"x"`
	Y         int `json:"y"`
	Expect    int `json:"expect"`
	Tolerance int `json:"tolerance"`
}

// 一组已采集的焦层及其标注。
type lineSet struct {
	Name      string       `json:"name,omitempty"`
	Planes    []Plane      `json:"planes"`
	Regions   []lineRegion `json:"regions"`
	Witnesses []witness    `json:"witnesses"`
}

// 操作者给出的少量候选：焦度半径与加权强度，顺序即并列时的取舍顺序。
type lineCandidates struct {
	Radius   []int     `json:"radius"`
	Strength []float64 `json:"strength"`
}

// 训练得到的细线合成设置；指纹绑定训练数据，原片或见证点变化后记录即失效。
type lineSetting struct {
	Radius      int     `json:"radius"`
	Strength    float64 `json:"strength"`
	Fingerprint string  `json:"fingerprint,omitempty"`
}

// 普通合成启用细线设置时的输入：设置加新试片的区域几何。
type finelineInput struct {
	Setting lineSetting  `json:"setting"`
	Regions []lineRegion `json:"regions"`
}

// 普通合成参数（区外沿用）。
type baseParams struct {
	Shift     int     `json:"shift"`
	Radius    int     `json:"radius"`
	Mode      string  `json:"mode"`
	Sharpness float64 `json:"sharpness"`
}

func (b baseParams) request() request {
	return request{Shift: b.Shift, Radius: b.Radius, Mode: b.Mode, Sharpness: b.Sharpness}
}

// 训练请求：共用普通合成参数，候选参数，训练组与留出组。
type trainRequest struct {
	baseParams
	Candidates lineCandidates `json:"candidates"`
	Train      []lineSet      `json:"train"`
	Holdout    []lineSet      `json:"holdout"`
}

// 核验请求：一份旧设置记录加同一批训练与留出数据。
type verifyRequest struct {
	Setting lineSetting `json:"setting"`
	baseParams
	Train   []lineSet `json:"train"`
	Holdout []lineSet `json:"holdout"`
}

type weightReport struct {
	Plane  string  `json:"plane"`
	Weight float64 `json:"weight"`
}

// 实测点差：期望读数、下载图实测读数与二者之差。
type pointReport struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Expect int `json:"expect"`
	Actual int `json:"actual"`
	Diff   int `json:"diff"`
}

type probeReport struct {
	Line       pointReport `json:"line"`
	Background pointReport `json:"background"`
	Crosstalk  int         `json:"crosstalk"`
	Pass       bool        `json:"pass"`
}

type witnessReport struct {
	X         int    `json:"x"`
	Y         int    `json:"y"`
	Expect    int    `json:"expect"`
	Actual    int    `json:"actual"`
	Diff      int    `json:"diff"`
	Tolerance int    `json:"tolerance"`
	Pass      bool   `json:"pass"`
	Reason    string `json:"reason,omitempty"`
}

// 训练与核验中单个细线区的检查报告。
type checkRegionReport struct {
	Index      int            `json:"index"`
	Pass       bool           `json:"pass"`
	Reason     string         `json:"reason,omitempty"`
	Main       string         `json:"main,omitempty"`
	Expect     string         `json:"expect,omitempty"`
	MainWeight float64        `json:"mainWeight,omitempty"`
	Weights    []weightReport `json:"weights,omitempty"`
	X          int            `json:"x"`
	Y          int            `json:"y"`
	Width      int            `json:"width"`
	Height     int            `json:"height"`
	Probe      *probeReport   `json:"probe,omitempty"`
}

type setReport struct {
	Name      string              `json:"name"`
	Pass      bool                `json:"pass"`
	Regions   []checkRegionReport `json:"regions"`
	Witnesses []witnessReport     `json:"witnesses"`
}

type pairReport struct {
	Radius   int         `json:"radius"`
	Strength float64     `json:"strength"`
	Pass     bool        `json:"pass"`
	Sets     []setReport `json:"sets,omitempty"`
}

type trainResponse struct {
	Setting lineSetting `json:"setting"`
	Train   []setReport `json:"train"`
	Holdout []setReport `json:"holdout"`
}

// 训练失败：训练组无一通过时给出各候选的评估；留出组冲突时给出实际点差并保留旧设置。
type trainFailure struct {
	Error     string       `json:"error"`
	Pairs     []pairReport `json:"pairs,omitempty"`
	Setting   *lineSetting `json:"setting,omitempty"`
	Conflicts []setReport  `json:"conflicts,omitempty"`
}

type verifyResponse struct {
	Valid            bool        `json:"valid"`
	Fingerprint      string      `json:"fingerprint"`
	FingerprintMatch bool        `json:"fingerprintMatch"`
	Setting          lineSetting `json:"setting"`
	Train            []setReport `json:"train"`
	Holdout          []setReport `json:"holdout"`
}

// 普通合成结果中的细线区报告。
type runRegionReport struct {
	Index      int            `json:"index"`
	Status     string         `json:"status"` // verified 已核验 / unverified 未核验
	Reason     string         `json:"reason,omitempty"`
	Main       string         `json:"main,omitempty"`
	MainWeight float64        `json:"mainWeight,omitempty"`
	Weights    []weightReport `json:"weights,omitempty"`
	X          int            `json:"x"`
	Y          int            `json:"y"`
	Width      int            `json:"width"`
	Height     int            `json:"height"`
}

type finelineRunReport struct {
	Setting lineSetting       `json:"setting"`
	Regions []runRegionReport `json:"regions"`
}

func checkBase(b baseParams, planes int) error {
	if planes < 2 || planes > 8 || b.Shift < 0 || b.Shift > 10 || b.Radius < 1 || b.Radius > 8 || (b.Mode != "hard" && b.Mode != "soft") || b.Sharpness < 1 || b.Sharpness > 8 {
		return fmt.Errorf("焦平面数量或融合参数超出范围")
	}
	return nil
}

func checkRegionShape(g lineRegion) error {
	if g.Axis != "h" && g.Axis != "v" {
		return fmt.Errorf("细线区方向必须为 h 或 v")
	}
	if g.Length < 1 || g.Length > 640 || g.Width < 1 || g.Width > 32 || g.Range < 1 || g.Range > 64 {
		return fmt.Errorf("细线区的长度、宽度或取样范围超出限制")
	}
	return nil
}

// 细线区互不相交。
func checkDisjoint(regions []lineRegion) error {
	for i := range regions {
		for j := i + 1; j < len(regions); j++ {
			if !regionRect(regions[i]).Intersect(regionRect(regions[j])).Empty() {
				return fmt.Errorf("细线区 %d 与 %d 相交", i, j)
			}
		}
	}
	return nil
}

// 细线区矩形必须落在参考图内（对齐后的覆盖在评估时另行核验）。
func checkRegions(regions []lineRegion, w, h int) error {
	for i, g := range regions {
		if !regionRect(g).In(image.Rect(0, 0, w, h)) {
			return fmt.Errorf("细线区 %d 超出参考图范围", i)
		}
	}
	return nil
}

func checkFinelineInput(in *finelineInput) error {
	if in.Setting.Radius < 1 || in.Setting.Radius > 8 || in.Setting.Strength < 1 || in.Setting.Strength > 8 {
		return fmt.Errorf("细线设置的焦度半径或加权强度超出范围")
	}
	if len(in.Regions) < 1 || len(in.Regions) > 16 {
		return fmt.Errorf("细线区数量必须为 1–16")
	}
	for _, g := range in.Regions {
		if err := checkRegionShape(g); err != nil {
			return err
		}
	}
	return checkDisjoint(in.Regions)
}

func checkLineSet(set lineSet) error {
	if len(set.Planes) < 2 || len(set.Planes) > 8 {
		return fmt.Errorf("每组的焦平面数量必须为 2–8")
	}
	names := map[string]bool{}
	for _, p := range set.Planes {
		if p.Name == "" || names[p.Name] {
			return fmt.Errorf("文件名不能为空或重复")
		}
		names[p.Name] = true
	}
	if len(set.Regions) < 1 || len(set.Regions) > 16 {
		return fmt.Errorf("每组细线区数量必须为 1–16")
	}
	if len(set.Witnesses) < 1 || len(set.Witnesses) > 256 {
		return fmt.Errorf("每组同名点数量必须为 1–256")
	}
	for _, g := range set.Regions {
		if err := checkRegionShape(g); err != nil {
			return err
		}
		if g.Expect == "" || !names[g.Expect] {
			return fmt.Errorf("细线区的预期主层必须是本组已有的焦平面")
		}
		if g.Probe == nil {
			return fmt.Errorf("训练与留出组的每个细线区必须给出亮纹与背景像素对")
		}
		if g.Probe.Crosstalk < 0 || g.Probe.Crosstalk > 255 {
			return fmt.Errorf("串纹幅度必须为 0–255")
		}
		if !pointInCore(g, g.Probe.Line) {
			return fmt.Errorf("亮纹像素必须在线芯范围内")
		}
		if !pointInSides(g, g.Probe.Background) {
			return fmt.Errorf("背景像素必须在两侧取样范围内、线芯之外")
		}
	}
	for _, wn := range set.Witnesses {
		if wn.Expect < 0 || wn.Expect > 255 || wn.Tolerance < 0 || wn.Tolerance > 255 {
			return fmt.Errorf("同名点的期望读数与容差必须为 0–255")
		}
	}
	return checkDisjoint(set.Regions)
}

func checkTrainData(train, holdout []lineSet) error {
	if len(train) < 1 || len(train) > 8 || len(holdout) < 1 || len(holdout) > 8 {
		return fmt.Errorf("训练组与留出组各需 1–8 组")
	}
	for _, set := range train {
		if err := checkLineSet(set); err != nil {
			return err
		}
	}
	for _, set := range holdout {
		if err := checkLineSet(set); err != nil {
			return err
		}
	}
	return nil
}

func validateTrain(r trainRequest) error {
	if err := checkBase(r.baseParams, 2); err != nil {
		return err
	}
	if len(r.Candidates.Radius) < 1 || len(r.Candidates.Radius) > 8 || len(r.Candidates.Strength) < 1 || len(r.Candidates.Strength) > 8 {
		return fmt.Errorf("焦度半径与加权强度各需 1–8 个候选")
	}
	for _, radius := range r.Candidates.Radius {
		if radius < 1 || radius > 8 {
			return fmt.Errorf("候选焦度半径必须为 1–8")
		}
	}
	for _, strength := range r.Candidates.Strength {
		if strength < 1 || strength > 8 {
			return fmt.Errorf("候选加权强度必须为 1–8")
		}
	}
	return checkTrainData(r.Train, r.Holdout)
}

func validateVerify(r verifyRequest) error {
	if err := checkBase(r.baseParams, 2); err != nil {
		return err
	}
	if r.Setting.Radius < 1 || r.Setting.Radius > 8 || r.Setting.Strength < 1 || r.Setting.Strength > 8 {
		return fmt.Errorf("细线设置的焦度半径或加权强度超出范围")
	}
	return checkTrainData(r.Train, r.Holdout)
}
