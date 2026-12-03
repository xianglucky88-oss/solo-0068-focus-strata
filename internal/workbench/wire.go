package workbench

type request struct {
	Planes      []Plane      `json:"planes"`
	Shift       int          `json:"shift"`
	Radius      int          `json:"radius"`
	Mode        string       `json:"mode"`
	Sharpness   float64      `json:"sharpness"`
	Measurement *measurement `json:"measurement,omitempty"`
}
type Plane struct {
	Name  string     `json:"name"`
	ID    string     `json:"id,omitempty"`
	Z     *float64   `json:"z,omitempty"`
	Marks [2]markObs `json:"marks,omitempty"`
	PNG   []byte     `json:"png"`
}
type markObs struct {
	ID string `json:"id"`
	X  int    `json:"x"`
	Y  int    `json:"y"`
}
type result struct {
	X           int          `json:"x"`
	Y           int          `json:"y"`
	Width       int          `json:"width"`
	Height      int          `json:"height"`
	Fused       []byte       `json:"fused"`
	Sources     []byte       `json:"sources"`
	Confidence  []byte       `json:"confidence"`
	Planes      []PlaneStats `json:"planes"`
	Measurement *report      `json:"measurement,omitempty"`
}
type PlaneStats struct {
	Name   string   `json:"name"`
	ID     string   `json:"id,omitempty"`
	Z      *float64 `json:"z,omitempty"`
	Shift  offset   `json:"shift"`
	Pixels int      `json:"pixels"`
}

// measurement 描述一次斜测线超阈实物长度测量请求。
type measurement struct {
	Unit        string       `json:"unit"`
	ReferenceID string       `json:"referenceId"`
	Marks       [2]markSpec  `json:"marks"`
	Calibration calibration  `json:"calibration"`
	Windows     []windowSpec `json:"windows"`
	Line        lineSpec     `json:"line"`
	ThresholdZ  float64      `json:"thresholdZ"`
	StepX       float64      `json:"stepX"`
	StepY       float64      `json:"stepY"`
}
type markSpec struct {
	ID string `json:"id"`
	X  int    `json:"x"`
	Y  int    `json:"y"`
}
type calibration struct {
	Unit    string          `json:"unit"`
	Samples [2][]calibPoint `json:"samples"`
}
type calibPoint struct {
	Offset   float64 `json:"offset"`
	Contrast float64 `json:"contrast"`
}
type windowSpec struct {
	ID    string      `json:"id"`
	PeakZ float64     `json:"peakZ"`
	Light sampleBlock `json:"light"`
	Dark  sampleBlock `json:"dark"`
	// Pairs 为可选的多条纹对；给出时帧对比取各对平均，
	// 用于同一实体窗内含多个竞争高度（多峰）的情形。
	Pairs []stripePair `json:"pairs,omitempty"`
	// Cover 为可选的实体覆盖区；给出时高度图把该窗焦高铺到此范围，
	// 独立于明暗取样块。缺省则取所有取样块的并集。
	Cover         *sampleBlock  `json:"cover,omitempty"`
	IndepBoundary *boundarySpec `json:"indepBoundary,omitempty"`
}
type stripePair struct {
	Light sampleBlock `json:"light"`
	Dark  sampleBlock `json:"dark"`
}
type sampleBlock struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}
type boundarySpec struct {
	From linePoint `json:"from"`
	To   linePoint `json:"to"`
}
type linePoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}
type lineSpec struct {
	From linePoint `json:"from"`
	To   linePoint `json:"to"`
}

// report 是测量结果。
type report struct {
	Unit          string          `json:"unit"`
	HeightMap     []byte          `json:"heightMap"`
	MapWidth      int             `json:"mapWidth"`
	MapHeight     int             `json:"mapHeight"`
	ThresholdZ    float64         `json:"thresholdZ"`
	OverIntervals []overInterval  `json:"overIntervals"`
	KnownLength   float64         `json:"knownLength"`
	UnknownLength float64         `json:"unknownLength"`
	TotalLength   float64         `json:"totalLength"`
	Windows       []windowResult  `json:"windows"`
	Profile       []profilePoint  `json:"profile"`
	Transforms    []transformInfo `json:"transforms"`
}
type overInterval struct {
	From       linePoint  `json:"from"`
	To         linePoint  `json:"to"`
	Length     float64    `json:"length"`
	BoundaryOK bool       `json:"boundaryOK"`
	IndepFrom  *linePoint `json:"indepFrom,omitempty"`
	IndepTo    *linePoint `json:"indepTo,omitempty"`
	WindowID   string     `json:"windowId"`
}
type windowResult struct {
	ID           string            `json:"id"`
	Status       string            `json:"status"`
	PeakZ        float64           `json:"peakZ"`
	PeakError    float64           `json:"peakError"`
	FocusZ       *float64          `json:"focusZ,omitempty"`
	Observations []observationInfo `json:"observations"`
	Sources      []sampleTrace     `json:"sources"`
}
type observationInfo struct {
	PlaneID  string  `json:"planeId"`
	Z        float64 `json:"z"`
	Offset   float64 `json:"offset"`
	Contrast float64 `json:"contrast"`
	Side     string  `json:"side"`
	Valid    bool    `json:"valid"`
	Reason   string  `json:"reason,omitempty"`
}
type sampleTrace struct {
	PlaneID  string      `json:"planeId"`
	Kind     string      `json:"kind"`
	Block    sampleBlock `json:"block"`
	Contrast float64     `json:"contrast"`
}
type transformInfo struct {
	PlaneID string `json:"planeId"`
	Flipped bool   `json:"flipped"`
	CropX   int    `json:"cropX"`
	CropY   int    `json:"cropY"`
	ShiftX  int    `json:"shiftX"`
	ShiftY  int    `json:"shiftY"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
}
type profilePoint struct {
	X        float64  `json:"x"`
	Y        float64  `json:"y"`
	Distance float64  `json:"distance"`
	Height   *float64 `json:"height,omitempty"`
	Status   string   `json:"status"`
	WindowID string   `json:"windowId,omitempty"`
}
