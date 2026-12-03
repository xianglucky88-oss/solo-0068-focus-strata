package workbench

import (
	"fmt"
	"image"
)

type frame struct {
	name    string
	id      string
	z       float64
	hasZ    bool
	rgb     *image.NRGBA
	light   []float64
	shift   offset
	flipX   bool
	crop    image.Point
	markPts [2]image.Point
}

func (f frame) identity() string {
	if f.id != "" {
		return f.id
	}
	return f.name
}

func load(planes []Plane) ([]frame, error) {
	out := make([]frame, 0, len(planes))
	for _, p := range planes {
		img, err := decode(p.PNG)
		if err != nil {
			return nil, fmt.Errorf("%s：%w", p.Name, err)
		}
		f := frame{name: p.Name, id: p.ID, rgb: img, light: luminance(img)}
		if p.Z != nil {
			f.z, f.hasZ = *p.Z, true
		}
		for k, m := range p.Marks {
			f.markPts[k] = image.Pt(m.X, m.Y)
		}
		out = append(out, f)
	}
	return out, nil
}
