package workbench

import "fmt"

// calibRequest 是灰阶卡校准择优合成的请求。与普通 request 完全独立。
type calibRequest struct {
	Planes []calibPlane `json:"planes"`
	Cards  []calibStep  `json:"cards"`
	Flats  []calibRect  `json:"flats"`
	Radius int          `json:"radius"`
}

type calibPlane struct {
	Name  string `json:"name"`
	PNG   []byte `json:"png"`
	Shift offset `json:"shift"`
}

type calibStep struct {
	Name    string     `json:"name"`
	Holdout bool       `json:"holdout"`
	Boxes   []calibBox `json:"boxes"`
}

type calibBox struct {
	Plane  string `json:"plane"`
	X      int    `json:"x"`
	Y      int    `json:"y"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// calibRect 是参考帧坐标系下的平坦色块声明，用于允许跨层补读。
type calibRect struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

type calibChannelReport struct {
	Gain         *float64 `json:"gain"`
	Bias         *float64 `json:"bias"`
	Support      int      `json:"support"`
	HoldoutCode  *float64 `json:"holdoutCode"`
	HoldoutError *float64 `json:"holdoutError"`
	Ambiguous    bool     `json:"ambiguous"`
}

type calibLayerReport struct {
	Name      string                `json:"name"`
	Shift     offset                `json:"shift"`
	Qualified bool                  `json:"qualified"`
	Reason    string                `json:"reason,omitempty"`
	Channels  [3]calibChannelReport `json:"channels"`
}

type calibResult struct {
	X            int                `json:"x"`
	Y            int                `json:"y"`
	Width        int                `json:"width"`
	Height       int                `json:"height"`
	Fused        []byte             `json:"fused"`
	Measurable   []byte             `json:"measurable"`
	SourcesR     []byte             `json:"sourcesR"`
	SourcesG     []byte             `json:"sourcesG"`
	SourcesB     []byte             `json:"sourcesB"`
	Mains        []byte             `json:"mains"`
	Confidence   []byte             `json:"confidence"`
	Layers       []calibLayerReport `json:"layers"`
	Undetermined int                `json:"undetermined"`
}

func validateCalib(r calibRequest) error {
	if len(r.Planes) < 2 || len(r.Planes) > 8 {
		return fmt.Errorf("焦平面数量必须在 2–8 之间")
	}
	if r.Radius < 1 || r.Radius > 8 {
		return fmt.Errorf("局部清晰度半径必须在 1–8 之间")
	}
	names := map[string]bool{}
	for _, p := range r.Planes {
		if p.Name == "" || names[p.Name] {
			return fmt.Errorf("焦平面名称不能为空或重复")
		}
		names[p.Name] = true
	}
	if len(r.Cards) < minSupport+1 {
		return fmt.Errorf("至少需要 %d 个卡阶（含一个留出中灰）", minSupport+1)
	}
	steps := map[string]bool{}
	holdouts := 0
	for _, card := range r.Cards {
		if card.Name == "" || steps[card.Name] {
			return fmt.Errorf("卡阶名称不能为空或重复")
		}
		steps[card.Name] = true
		if card.Holdout {
			holdouts++
		}
		if len(card.Boxes) != len(r.Planes) {
			return fmt.Errorf("卡阶 %s 必须为每个焦层提供一个框", card.Name)
		}
		seen := map[string]bool{}
		for _, box := range card.Boxes {
			if !names[box.Plane] || seen[box.Plane] {
				return fmt.Errorf("卡阶 %s 的框未匹配到唯一焦层", card.Name)
			}
			seen[box.Plane] = true
			if box.Width < 2 || box.Height < 2 {
				return fmt.Errorf("卡面框至少需要 2×2 像素以抑制局部反光")
			}
		}
	}
	if holdouts != 1 {
		return fmt.Errorf("必须恰好声明一个留出核验的中灰卡阶")
	}
	return nil
}
