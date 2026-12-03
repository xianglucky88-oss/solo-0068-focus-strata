package workbench

type request struct {
	Planes    []Plane     `json:"planes"`
	Shift     int         `json:"shift"`
	Radius    int         `json:"radius"`
	Mode      string      `json:"mode"`
	Sharpness float64     `json:"sharpness"`
	Markers   []MarkerBox `json:"markers,omitempty"`
}
type Plane struct {
	Name string `json:"name"`
	PNG  []byte `json:"png"`
}
type result struct {
	X            int                 `json:"x"`
	Y            int                 `json:"y"`
	Width        int                 `json:"width"`
	Height       int                 `json:"height"`
	Fused        []byte              `json:"fused"`
	Sources      []byte              `json:"sources"`
	Confidence   []byte              `json:"confidence"`
	Planes       []PlaneStats        `json:"planes"`
	Registration *RegistrationReport `json:"registration,omitempty"`
}
type PlaneStats struct {
	Name   string `json:"name"`
	Shift  shift  `json:"shift"`
	Pixels int    `json:"pixels"`
}
