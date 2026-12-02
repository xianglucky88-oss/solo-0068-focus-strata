package workbench

// gapRequest 描述同一试件抛光前后两组焦层的刻线缺口比对请求。
// 所有长度单位由调用方约定（例如微米），两次复扫可以使用不同倍率，
// 各自通过 scale（每像素对应的实体长度）换算。
type gapRequest struct {
	LineID      string         `json:"line_id"`
	Spacing     float64        `json:"spacing"`      // 两端标记之间的实体间距
	MinGap      float64        `json:"min_gap"`      // 最短可报告缺口（实体长度，也是采样格距）
	MinContrast float64        `json:"min_contrast"` // 最低相对对比度
	Tolerance   float64        `json:"spacing_tolerance"`
	MatchScore  float64        `json:"match_score"` // 标记模板匹配的最低相关分
	Markers     [2]gapMarkerIn `json:"markers"`     // 顺序即实体端身份：[起点, 终点]
	Line        gapStrip       `json:"line_region"`
	Bottom      gapStrip       `json:"bottom_region"`
	Reference   gapStrip       `json:"reference_region"`
	Baseline    gapSessionIn   `json:"baseline"`
	Rescan      gapSessionIn   `json:"rescan"`
}

type gapMarkerIn struct {
	Identity string `json:"identity"`
	PNG      []byte `json:"png"`
}

// gapStrip 用实体坐标描述取证条带：s 沿刻线轴自起点标记量起，t 为横向偏移。
type gapStrip struct {
	From   float64 `json:"from"`
	To     float64 `json:"to"`
	Offset float64 `json:"offset"`
	Width  float64 `json:"width"`
}

type gapSessionIn struct {
	Name    string         `json:"name"`
	Scale   float64        `json:"scale"` // 每像素实体长度
	Frames  []inspectFrame `json:"frames"`
	Windows [2]gapWindow   `json:"marker_windows"` // 与 markers 同序，帧像素坐标
}

type inspectFrame struct {
	Name string `json:"name"`
	PNG  []byte `json:"png"`
}

type gapWindow struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

func (w gapWindow) rect() gapRect {
	return gapRect{w.X, w.Y, w.Width, w.Height}
}

// gapRect 为帧像素坐标下的矩形。
type gapRect struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

type inspectReport struct {
	LineID         string           `json:"line_id"`
	Status         string           `json:"status"` // comparable | incomparable
	Reason         string           `json:"reason,omitempty"`
	MinGap         float64          `json:"min_gap"`
	ComparableFrom float64          `json:"comparable_from"`
	ComparableTo   float64          `json:"comparable_to"`
	NewGaps        []gapRegion      `json:"new_gaps"`
	RecoveredGaps  []gapRegion      `json:"recovered_gaps"`
	PersistentGaps []gapRegion      `json:"persistent_gaps"`
	Incomparable   []gapRegion      `json:"incomparable_ranges"`
	Baseline       gapSessionReport `json:"baseline"`
	Rescan         gapSessionReport `json:"rescan"`
}

type gapSessionReport struct {
	Name           string          `json:"name"`
	LineConfirmed  bool            `json:"line_confirmed"`
	Spacing        float64         `json:"spacing"`
	ComparableFrom float64         `json:"comparable_from"`
	ComparableTo   float64         `json:"comparable_to"`
	Markers        [2]gapMarkerHit `json:"markers"`
	Cells          []gapCellReport `json:"cells"`
	Gaps           []gapRegion     `json:"gaps"`
	Notes          []string        `json:"notes,omitempty"`
}

type gapMarkerHit struct {
	Identity string    `json:"identity"`
	Matched  bool      `json:"matched"`
	X        float64   `json:"x"`
	Y        float64   `json:"y"`
	Score    float64   `json:"score"`
	Frame    string    `json:"frame,omitempty"`
	Window   gapWindow `json:"window"`
	Reason   string    `json:"reason,omitempty"`
}

type gapCellReport struct {
	Index    int          `json:"index"` // 自起点标记量起的 1 基格号
	From     float64      `json:"from"`
	To       float64      `json:"to"`
	State    string       `json:"state"` // line | gap | incomparable
	Reason   string       `json:"reason,omitempty"`
	Evidence *gapEvidence `json:"evidence,omitempty"`
}

type gapEvidence struct {
	Frame             string  `json:"frame"`
	LineReading       float64 `json:"line_reading"`
	BottomReading     float64 `json:"bottom_reading"`
	ReferenceReading  float64 `json:"reference_reading"`
	RelativeContrast  float64 `json:"relative_contrast"`
	ReferenceContrast float64 `json:"reference_contrast"`
	LineBox           gapRect `json:"line_box"`
	BottomBox         gapRect `json:"bottom_box"`
	ReferenceBox      gapRect `json:"reference_box"`
}

type gapRegion struct {
	From           float64  `json:"from"`
	To             float64  `json:"to"`
	FromCell       int      `json:"from_cell"`
	ToCell         int      `json:"to_cell"`
	BaselineFrames []string `json:"baseline_frames,omitempty"`
	RescanFrames   []string `json:"rescan_frames,omitempty"`
}
