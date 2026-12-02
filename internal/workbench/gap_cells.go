package workbench

// classifyCells 以最短可报告缺口为格距，自起点标记（s=0）建立实体格网：
// 第 k 格覆盖 [k·minGap,(k+1)·minGap)。只有整体落在取证条带内的整格才参与判定。
// 逐格、逐原片取证，再跨原片多数判定。
func (s *gapSession) classifyCells(minGap, minContrast float64, line, bottom, ref gapStrip) {
	last := int(s.spacing/minGap + 1e-9)
	s.cells = make([]gapCellReport, 0, last)
	s.cellData = make([]gapCellData, 0, last)
	for k := 0; k < last; k++ {
		c0 := float64(k) * minGap
		c1 := c0 + minGap
		// 条带未完整覆盖的格不报告。
		if c0 < line.From || c1 > line.To || c0 < bottom.From || c1 > bottom.To ||
			c0 < ref.From || c1 > ref.To {
			continue
		}
		data := s.probeCell(c0, c1, minContrast, line, bottom, ref)
		s.cellData = append(s.cellData, data)
		cell := gapCellReport{Index: k + 1, From: c0, To: c1}
		resolved, gaps, lines := 0, 0, 0
		var best *frameProbe
		for j := range data.probes {
			p := &data.probes[j]
			if !p.resolved || !p.positive {
				continue
			}
			resolved++
			if p.gap {
				gaps++
			} else {
				lines++
			}
			if best == nil || p.refContrast > best.refContrast {
				best = p
			}
		}
		if resolved == 0 {
			cell.State = "incomparable"
			cell.Reason = "没有原片能充分分辨该位置的同平面参考细纹与裸露底面"
		} else {
			if gaps >= lines {
				cell.State = "gap"
			} else {
				cell.State = "line"
			}
			if best != nil {
				cell.Evidence = &gapEvidence{
					Frame:             best.frame,
					LineReading:       round4(best.line),
					BottomReading:     round4(best.bottom),
					ReferenceReading:  round4(best.reference),
					RelativeContrast:  round4(best.lineContrast),
					ReferenceContrast: round4(best.refContrast),
					LineBox:           best.lineBox,
					BottomBox:         best.bottomBox,
					ReferenceBox:      best.refBox,
				}
			}
		}
		s.cells = append(s.cells, cell)
	}
}

// probeCell 在一张原片上取三类条带读数，并判断该帧能否充分分辨此格。
func (s *gapSession) probeCell(c0, c1, minContrast float64, line, bottom, ref gapStrip) gapCellData {
	data := gapCellData{probes: make([]frameProbe, 0, len(s.frames))}
	lf, lt, lineOK := line.overlap(c0, c1)
	bf, bt, bottomOK := bottom.overlap(c0, c1)
	rf, rt, refOK := ref.overlap(c0, c1)
	for _, f := range s.frames {
		p := frameProbe{frame: f.name}
		if !lineOK || !bottomOK || !refOK {
			data.probes = append(data.probes, p)
			continue
		}
		p.line, p.lineBox = s.geom.stripReading(f, lf, lt, line.Offset, line.Offset+line.Width)
		p.bottom, p.bottomBox = s.geom.stripReading(f, bf, bt, bottom.Offset, bottom.Offset+bottom.Width)
		p.reference, p.refBox = s.geom.stripReading(f, rf, rt, ref.Offset, ref.Offset+ref.Width)
		p.positive = p.bottom > 0
		if p.positive {
			// 相对对比度 =（刻线/细纹读数 − 底面读数）/ 同片为正的底面读数。
			p.lineContrast = (p.line - p.bottom) / p.bottom
			p.refContrast = (p.reference - p.bottom) / p.bottom
		}
		// 同平面参考细纹达到最低相对对比度且底面读数为正，才算充分分辨。
		// 整体变暗会同时压低刻线与底面，相对对比度不变；失焦则参考细纹对比度塌缩。
		p.resolved = p.positive && p.refContrast >= minContrast
		if p.resolved {
			p.gap = p.lineContrast < minContrast
		}
		data.probes = append(data.probes, p)
	}
	return data
}

// gapRuns 把连续缺口格合并为实体区间；被不可比格隔开的缺口不会跨接。
func (s *gapSession) gapRuns() []gapRegion {
	var out []gapRegion
	var start int
	running := false
	for i, cell := range s.cells {
		if cell.State == "gap" && !running {
			start, running = i, true
		}
		ends := i == len(s.cells)-1
		if running && (ends || s.cells[i+1].State != "gap") {
			out = append(out, gapRegion{
				From: s.cells[start].From, To: s.cells[i].To,
				FromCell: s.cells[start].Index, ToCell: s.cells[i].Index,
			})
			running = false
		}
	}
	return out
}

func round4(v float64) float64 {
	if v != v {
		return 0
	}
	return float64(int64(v*1e4+sign(v)*0.5)) / 1e4
}

func sign(v float64) float64 {
	if v < 0 {
		return -1
	}
	return 1
}
