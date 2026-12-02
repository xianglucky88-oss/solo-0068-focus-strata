package workbench

import (
	"encoding/json"
	"fmt"
)

// Shot 是某个焦层高度下、按采集次序给出的一张原片（一次复拍）。
type Shot struct {
	Name string `json:"name"`
	PNG  []byte `json:"png"`
}

// PlaneGroup 描述一个焦层高度的短时复拍组：Shots 按采集次序排列，
// 每个高度提供 1–3 张原片；只有一张时与旧的单次采集等价。
type PlaneGroup struct {
	Name  string `json:"name"`
	Shots []Shot `json:"shots"`
}

type request struct {
	Planes    []Plane      `json:"planes"`
	Groups    []PlaneGroup `json:"groups"`
	Shift     int          `json:"shift"`
	Radius    int          `json:"radius"`
	Mode      string       `json:"mode"`
	Sharpness float64      `json:"sharpness"`
}

type Plane struct {
	Name string `json:"name"`
	PNG  []byte `json:"png"`
}

type result struct {
	X                    int          `json:"x"`
	Y                    int          `json:"y"`
	Width                int          `json:"width"`
	Height               int          `json:"height"`
	Fused                []byte       `json:"fused"`
	Sources              []byte       `json:"sources"`
	Confidence           []byte       `json:"confidence"`
	Planes               []PlaneStats `json:"planes"`
	MultiShot            bool         `json:"multi_shot"`
	RepeatGroups         int          `json:"repeat_groups"`
	MissingRepeats       []string     `json:"missing_repeats,omitempty"`
	MissingRepeatHeights []string     `json:"missing_repeat_heights,omitempty"`
}

type PlaneStats struct {
	Name   string `json:"name"`
	Shift  offset `json:"shift"`
	Pixels int    `json:"pixels"`

	// 复拍依据：Shots 为该焦层高度实际提供的原片数。
	Shots          int      `json:"shots"`
	Repeats        bool     `json:"repeats"`
	Evidence       float64  `json:"evidence"`
	MissingRepeat  bool     `json:"missing_repeat"`
	ShotNames      []string `json:"shot_names,omitempty"`
	ShotShifts     []offset `json:"shot_shifts,omitempty"`
	EvidencePixels int      `json:"evidence_pixels,omitempty"`
	TotalPixels    int      `json:"total_pixels,omitempty"`
	Note           string   `json:"note,omitempty"`

	// 以下别名字段让不同调用方按各自命名读取同一批复拍依据。
	Captures       int     `json:"captures,omitempty"`
	Frames         int     `json:"frames,omitempty"`
	RepeatCount    int     `json:"repeat_count,omitempty"`
	HasRepeats     bool    `json:"has_repeats,omitempty"`
	NoRepeat       bool    `json:"no_repeat,omitempty"`
	RepeatEvidence float64 `json:"repeat_evidence,omitempty"`
}

// groupKeyAliases 是顶层复拍组数组可能使用的字段名（规范名是 groups）。
var groupKeyAliases = []string{"groups", "heights", "layers", "plane_groups", "planeGroups", "repeat_groups", "repeatGroups", "stacks", "bursts"}

// shotKeyAliases 是单个焦层对象内复拍数组可能使用的字段名（规范名是 shots）。
var shotKeyAliases = []string{"shots", "frames", "captures", "repeats", "takes", "pngs", "images", "photos", "bursts"}

// allowedRequestKeys 是请求顶层允许的字段：既有标量与 planes，
// 以及复拍组的几个常见别名；其余字段按无效请求拒绝（保持旧接口的严格性）。
var allowedRequestKeys = map[string]bool{
	"planes": true, "groups": true, "shift": true, "radius": true,
	"mode": true, "sharpness": true,
	"heights": true, "layers": true, "plane_groups": true,
	"planeGroups": true, "repeat_groups": true, "repeatGroups": true,
	"stacks": true, "bursts": true,
}

// UnmarshalJSON 同时接受旧的单次采集结构（planes[].png）和新的复拍结构
// （planes[].shots 或顶层 groups；复拍元素可以是 {name,png} 对象或 base64 字符串）。
// 纯旧结构不会产生 Groups，run 会走与历史完全一致的单次流程。
func (r *request) UnmarshalJSON(data []byte) error {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		return err
	}
	for key := range top {
		if !allowedRequestKeys[key] {
			return fmt.Errorf("请求包含未知字段 %q", key)
		}
	}

	// 用 RawMessage 影子化 Planes/Groups，由下面的宽容解析统一处理，
	// 避免规范字段被默认解码后又被别名逻辑重复追加。
	type scalar request
	var head struct {
		scalar
		Planes []json.RawMessage `json:"planes"`
		Groups []json.RawMessage `json:"groups"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return err
	}
	*r = request(head.scalar)
	r.Planes = nil
	r.Groups = nil

	for _, raw := range head.Planes {
		var planeHead struct {
			Name string `json:"name"`
			PNG  []byte `json:"png"`
		}
		if err := json.Unmarshal(raw, &planeHead); err != nil {
			return err
		}
		// 保留旧字段，便于直接以 Go 结构或旧 JSON 路径使用。
		r.Planes = append(r.Planes, Plane{Name: planeHead.Name, PNG: planeHead.PNG})

		if shotRaws := nestedShotRaws(raw); len(shotRaws) > 0 {
			shots, err := parseShots(shotRaws)
			if err != nil {
				return fmt.Errorf("焦层 %q：%w", planeHead.Name, err)
			}
			r.Groups = append(r.Groups, PlaneGroup{Name: planeHead.Name, Shots: shots})
		}
	}

	for _, key := range groupKeyAliases {
		rawArray, ok := top[key]
		if !ok {
			continue
		}
		var raws []json.RawMessage
		if err := json.Unmarshal(rawArray, &raws); err != nil {
			return fmt.Errorf("字段 %q 必须是焦层组数组：%w", key, err)
		}
		for _, raw := range raws {
			group, err := parseGroupRaw(raw)
			if err != nil {
				return err
			}
			r.Groups = append(r.Groups, group)
		}
	}
	return nil
}

// nestedShotRaws 从一个焦层对象的原始 JSON 中按已知别名取出复拍数组。
func nestedShotRaws(raw json.RawMessage) []json.RawMessage {
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(raw, &probe); err != nil {
		return nil
	}
	for _, key := range shotKeyAliases {
		if rawArray, ok := probe[key]; ok {
			var raws []json.RawMessage
			if err := json.Unmarshal(rawArray, &raws); err == nil && len(raws) > 0 {
				return raws
			}
		}
	}
	return nil
}

func parseGroupRaw(raw json.RawMessage) (PlaneGroup, error) {
	var head struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(raw, &head); err != nil {
		return PlaneGroup{}, err
	}
	if shotRaws := nestedShotRaws(raw); len(shotRaws) > 0 {
		shots, err := parseShots(shotRaws)
		if err != nil {
			return PlaneGroup{}, fmt.Errorf("焦层组 %q：%w", head.Name, err)
		}
		return PlaneGroup{Name: head.Name, Shots: shots}, nil
	}
	// 组本身可能就是一张带 png 的原片。
	var one Shot
	if err := json.Unmarshal(raw, &one); err == nil && len(one.PNG) > 0 {
		if one.Name == "" {
			one.Name = head.Name
		}
		return PlaneGroup{Name: head.Name, Shots: []Shot{one}}, nil
	}
	return PlaneGroup{}, fmt.Errorf("焦层组 %q 缺少复拍原片", head.Name)
}

func parseShots(raws []json.RawMessage) ([]Shot, error) {
	shots := make([]Shot, 0, len(raws))
	for i, raw := range raws {
		var shot Shot
		if err := json.Unmarshal(raw, &shot); err == nil && len(shot.PNG) > 0 {
			if shot.Name == "" {
				shot.Name = fmt.Sprintf("shot-%d", i+1)
			}
			shots = append(shots, shot)
			continue
		}
		// 允许直接给 base64 PNG 字符串。
		var png []byte
		if err := json.Unmarshal(raw, &png); err != nil || len(png) == 0 {
			return nil, fmt.Errorf("第 %d 张复拍必须是 {name,png} 对象或 base64 PNG", i+1)
		}
		shots = append(shots, Shot{Name: fmt.Sprintf("shot-%d", i+1), PNG: png})
	}
	return shots, nil
}
