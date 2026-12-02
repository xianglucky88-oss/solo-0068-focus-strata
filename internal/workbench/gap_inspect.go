package workbench

import (
	"fmt"
	"image"
	"sort"
)

func inspectGaps(req gapRequest) (inspectReport, error) {
	if err := validateGapRequest(&req); err != nil {
		return inspectReport{}, err
	}
	templates := [2]*image.NRGBA{}
	for k, m := range req.Markers {
		img, err := inspectMarkerImage("marker-"+m.Identity, m.PNG)
		if err != nil {
			return inspectReport{}, err
		}
		templates[k] = img
	}
	baseline, err := analyzeSession(
		req.Baseline, templates, req.Baseline.Windows,
		req.Line, req.Bottom, req.Reference,
		req.MinGap, req.MinContrast, req.MatchScore, req.Tolerance, req.Spacing)
	if err != nil {
		return inspectReport{}, err
	}
	rescan, err := analyzeSession(
		req.Rescan, templates, req.Rescan.Windows,
		req.Line, req.Bottom, req.Reference,
		req.MinGap, req.MinContrast, req.MatchScore, req.Tolerance, req.Spacing)
	if err != nil {
		return inspectReport{}, err
	}

	report := inspectReport{LineID: req.LineID, MinGap: req.MinGap}
	report.Baseline = buildSessionReport(baseline)
	report.Rescan = buildSessionReport(rescan)
	if !baseline.usable || !rescan.usable {
		report.Status = "incomparable"
		switch {
		case !baseline.usable && !rescan.usable:
			report.Reason = fmt.Sprintf("两组扫描均无法确认同一条实体刻线：%s；%s", baseline.note, rescan.note)
		case !baseline.usable:
			report.Reason = "原扫无法确认刻线身份：" + baseline.note
		default:
			report.Reason = "复扫无法确认刻线身份：" + rescan.note
		}
		return report, nil
	}

	// 只有两次都可比较的格才进入差异比较。
	pairs := pairCells(baseline, rescan)
	if len(pairs) == 0 {
		report.Status = "incomparable"
		report.Reason = "没有任何实体格在两次扫描中都具备充分分辨证据"
		return report, nil
	}
	report.ComparableFrom = pairs[0].from
	report.ComparableTo = pairs[len(pairs)-1].to
	report.Incomparable = incomparableRanges(baseline, rescan, pairs)

	classify := func(kind string) []gapRegion {
		var runs []cellRun
		for _, p := range pairs {
			isKind := false
			if kind == "new" {
				isKind = p.before == "line" && p.after == "gap"
			} else if kind == "recovered" {
				isKind = p.before == "gap" && p.after == "line"
			} else {
				isKind = p.before == "gap" && p.after == "gap"
			}
			runs = appendRun(runs, p, isKind)
		}
		return materializeRuns(runs)
	}
	report.NewGaps = classify("new")
	report.RecoveredGaps = classify("recovered")
	report.PersistentGaps = classify("persistent")
	report.Status = "comparable"
	return report, nil
}

func validateGapRequest(req *gapRequest) error {
	if req.LineID == "" {
		return fmt.Errorf("必须给出刻线身份")
	}
	if req.Spacing <= 0 || req.MinGap <= 0 || req.MinContrast <= 0 {
		return fmt.Errorf("实体间距、最短缺口与最低相对对比度必须为正")
	}
	if req.MinGap > req.Spacing {
		return fmt.Errorf("最短可报告缺口不能大于标记间距")
	}
	if req.MatchScore <= 0 || req.MatchScore > 1 {
		return fmt.Errorf("模板匹配阈值必须在 (0,1] 内")
	}
	if req.Tolerance <= 0 {
		req.Tolerance = 0.1
	}
	if req.Tolerance > 0.5 {
		return fmt.Errorf("间距容差不能超过 50%%")
	}
	identities := map[string]bool{}
	for k, m := range req.Markers {
		if m.Identity == "" || identities[m.Identity] {
			return fmt.Errorf("两端标记身份必须非空且互不重复")
		}
		identities[m.Identity] = true
		if len(m.PNG) == 0 {
			return fmt.Errorf("标记%s缺少模板图样", markerOrdinal(k))
		}
	}
	for _, strip := range []gapStrip{req.Line, req.Bottom, req.Reference} {
		if strip.To <= strip.From || strip.Width <= 0 {
			return fmt.Errorf("取证条带的实体范围与宽度必须为正")
		}
	}
	if req.Line.To-req.Line.From < req.MinGap {
		return fmt.Errorf("刻线取证范围短于最短可报告缺口")
	}
	for _, sess := range []gapSessionIn{req.Baseline, req.Rescan} {
		if sess.Name == "" || sess.Scale <= 0 || len(sess.Frames) == 0 {
			return fmt.Errorf("每组扫描都需要名称、正的标定换算与至少一张原片")
		}
		for k, win := range sess.Windows {
			if win.Width <= 0 || win.Height <= 0 {
				return fmt.Errorf("%s 标记%s查找窗无效", sess.Name, markerOrdinal(k))
			}
		}
	}
	if req.Baseline.Name == req.Rescan.Name {
		return fmt.Errorf("原扫与复扫名称必须不同")
	}
	return nil
}

func buildSessionReport(s gapSession) gapSessionReport {
	r := gapSessionReport{
		Name: s.req.Name, LineConfirmed: s.usable, Spacing: round4(s.spacing),
		Markers: s.markers, Cells: s.cells,
	}
	if len(s.cells) > 0 {
		r.ComparableFrom = round4(s.cells[0].From)
		r.ComparableTo = round4(s.cells[len(s.cells)-1].To)
	}
	if !s.usable {
		r.Notes = append(r.Notes, s.note)
		return r
	}
	r.Gaps = s.gapRuns()
	return r
}

type cellPair struct {
	index                   int
	from, to                float64
	before, after           string
	beforeFrame, afterFrame string
}

// pairCells 按实体格号对齐两次扫描（格网同原点、同格距），仅保留两次都有结论的格。
func pairCells(before, after gapSession) []cellPair {
	byIndex := map[int]gapCellReport{}
	for _, c := range before.cells {
		byIndex[c.Index] = c
	}
	var pairs []cellPair
	for _, c2 := range after.cells {
		c1, ok := byIndex[c2.Index]
		if !ok || c1.State == "incomparable" || c2.State == "incomparable" {
			continue
		}
		p := cellPair{index: c2.Index, from: c2.From, to: c2.To, before: c1.State, after: c2.State}
		if c1.Evidence != nil {
			p.beforeFrame = c1.Evidence.Frame
		}
		if c2.Evidence != nil {
			p.afterFrame = c2.Evidence.Frame
		}
		pairs = append(pairs, p)
	}
	return pairs
}

type cellRun struct {
	start, end   int
	from, to     float64
	baseFrames   []string
	rescanFrames []string
}

func appendRun(runs []cellRun, p cellPair, active bool) []cellRun {
	if !active {
		return runs
	}
	if n := len(runs); n > 0 && runs[n-1].end == p.index-1 {
		runs[n-1].end = p.index
		runs[n-1].to = p.to
		runs[n-1].baseFrames = addFrame(runs[n-1].baseFrames, p.beforeFrame)
		runs[n-1].rescanFrames = addFrame(runs[n-1].rescanFrames, p.afterFrame)
		return runs
	}
	return append(runs, cellRun{
		start: p.index, end: p.index, from: p.from, to: p.to,
		baseFrames:   addFrame(nil, p.beforeFrame),
		rescanFrames: addFrame(nil, p.afterFrame),
	})
}

func addFrame(list []string, name string) []string {
	if name == "" {
		return list
	}
	for _, v := range list {
		if v == name {
			return list
		}
	}
	return append(list, name)
}

func materializeRuns(runs []cellRun) []gapRegion {
	out := make([]gapRegion, 0, len(runs))
	for _, r := range runs {
		out = append(out, gapRegion{
			From: r.from, To: r.to, FromCell: r.start, ToCell: r.end,
			BaselineFrames: r.baseFrames, RescanFrames: r.rescanFrames,
		})
	}
	return out
}

// incomparableRanges 报告任一侧证据不足的实体区间，连续格合并。
func incomparableRanges(before, after gapSession, pairs []cellPair) []gapRegion {
	good := map[int]bool{}
	for _, p := range pairs {
		good[p.index] = true
	}
	cells := map[int]gapCellReport{}
	for _, c := range before.cells {
		cells[c.Index] = c
	}
	for _, c := range after.cells {
		cells[c.Index] = c
	}
	indexes := make([]int, 0, len(cells))
	for i := range cells {
		indexes = append(indexes, i)
	}
	sort.Ints(indexes)
	var out []gapRegion
	start, running := 0, false
	for n, i := range indexes {
		bad := !good[i]
		last := n == len(indexes)-1
		if bad && !running {
			start, running = i, true
		}
		if running && (!bad || last) {
			end := i
			if !bad {
				end = indexes[n-1]
			}
			out = append(out, gapRegion{
				From: cells[start].From, To: cells[end].To,
				FromCell: start, ToCell: end,
			})
			running = false
		}
	}
	return out
}
