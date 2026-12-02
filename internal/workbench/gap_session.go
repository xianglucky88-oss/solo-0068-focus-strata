package workbench

import (
	"fmt"
	"image"
	"math"
	"sort"
)

type gapSession struct {
	req      gapSessionIn
	frames   []gapFrame
	geom     lineGeom
	markers  [2]gapMarkerHit
	spacing  float64
	usable   bool
	note     string
	cells    []gapCellReport
	cellData []gapCellData
}

// gapCellData 保留每格逐原片的取证读数，用于多数判定与可追溯输出。
type gapCellData struct {
	probes []frameProbe
}

type frameProbe struct {
	frame                      string
	line, bottom, reference    float64
	lineContrast               float64
	refContrast                float64
	lineBox, bottomBox, refBox gapRect
	resolved                   bool // 参考细纹与底面均可充分分辨
	positive                   bool // 底面读数为正
	gap                        bool
}

func analyzeSession(req gapSessionIn, templates [2]*image.NRGBA, windows [2]gapWindow,
	line, bottom, ref gapStrip, minGap, minContrast, matchScore, spacingTolerance, expectedSpacing float64) (gapSession, error) {
	s := gapSession{req: req}
	if len(req.Frames) == 0 {
		return s, fmt.Errorf("%s：至少需要一张原片", req.Name)
	}
	seen := map[string]bool{}
	for _, p := range req.Frames {
		if p.Name == "" || seen[p.Name] {
			return s, fmt.Errorf("%s：原片名称不能为空或重复", req.Name)
		}
		seen[p.Name] = true
		img, err := inspectImage(p.Name, p.PNG)
		if err != nil {
			return s, err
		}
		s.frames = append(s.frames, gapFrame{
			name: p.Name, img: img, light: luminance(img),
			w: img.Bounds().Dx(), h: img.Bounds().Dy(),
		})
	}
	for i := range s.frames {
		if s.frames[i].w != s.frames[0].w || s.frames[i].h != s.frames[0].h {
			return s, fmt.Errorf("%s：同组原片尺寸必须一致（复扫组之间允许不同）", req.Name)
		}
	}
	for k, win := range windows {
		if err := checkWindow(win, s.frames[0].w, s.frames[0].h, templates[k]); err != nil {
			return s, fmt.Errorf("%s 标记%s：%w", req.Name, markerOrdinal(k), err)
		}
	}
	var centers [2][2]float64
	for k, tpl := range templates {
		hit, center, ok := s.locateMarker(k, tpl, windows[k], matchScore)
		s.markers[k] = hit
		if !ok {
			s.usable = false
			s.note = fmt.Sprintf("标记%s身份无法确认：%s", markerOrdinal(k), hit.Reason)
			return s, nil
		}
		centers[k] = center
	}
	s.geom = newLineGeom(centers[0], centers[1], req.Scale)
	pixelDistance := math.Hypot(centers[1][0]-centers[0][0], centers[1][1]-centers[0][1])
	if pixelDistance < 1 {
		s.usable = false
		s.note = "两端标记重合，无法建立刻线坐标"
		return s, nil
	}
	s.spacing = pixelDistance * req.Scale
	if expectedSpacing > 0 && math.Abs(s.spacing-expectedSpacing) > expectedSpacing*spacingTolerance {
		s.usable = false
		s.note = fmt.Sprintf("标记实体间距 %.4g 与给定值 %.4g 不符", s.spacing, expectedSpacing)
		return s, nil
	}
	s.classifyCells(minGap, minContrast, line, bottom, ref)
	s.usable = true
	return s, nil
}

func checkWindow(win gapWindow, w, h int, tpl *image.NRGBA) error {
	if win.X < 0 || win.Y < 0 || win.Width <= 0 || win.Height <= 0 ||
		win.X+win.Width > w || win.Y+win.Height > h {
		return fmt.Errorf("查找窗超出原片范围")
	}
	tw, th := tpl.Bounds().Dx(), tpl.Bounds().Dy()
	if win.Width < tw || win.Height < th {
		return fmt.Errorf("查找窗小于标记模板")
	}
	return nil
}

func markerOrdinal(k int) string {
	if k == 0 {
		return "起点"
	}
	return "终点"
}

// locateMarker 逐原片在查找窗内匹配模板，跨帧中位数给出实体标记位置。
// 即使某张原片失配，只要仍有达标匹配，身份就由相关分而非窗口中心距离决定。
func (s *gapSession) locateMarker(k int, tpl *image.NRGBA, win gapWindow, matchScore float64) (gapMarkerHit, [2]float64, bool) {
	type hit struct {
		frame       string
		x, y, score float64
	}
	var hits []hit
	xs, ys := make([]float64, 0, len(s.frames)), make([]float64, 0, len(s.frames))
	for _, f := range s.frames {
		m, found := matchTemplate(f, win, tpl)
		if !found || m.score < matchScore {
			continue
		}
		hits = append(hits, hit{f.name, m.x, m.y, m.score})
		xs = append(xs, m.x)
		ys = append(ys, m.y)
	}
	report := gapMarkerHit{Identity: markerOrdinal(k), Window: win}
	if len(hits) == 0 {
		report.Reason = "查找窗内没有达到相关分阈值的标记"
		return report, [2]float64{}, false
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return hits[i].frame < hits[j].frame
	})
	center := [2]float64{medianF(xs), medianF(ys)}
	top := hits[0]
	report.Matched, report.Frame, report.X, report.Y, report.Score = true, top.frame, center[0], center[1], top.score
	return report, center, true
}

func medianF(values []float64) float64 {
	cp := append([]float64(nil), values...)
	sort.Float64s(cp)
	n := len(cp)
	if n%2 == 1 {
		return cp[n/2]
	}
	return (cp[n/2-1] + cp[n/2]) / 2
}
