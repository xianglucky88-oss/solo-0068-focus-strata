package workbench

func demo() request {
	scene := specimen(216, 144)
	planes := make([]Plane, 0, 3)
	for i, s := range []offset{{0, 0}, {3, -2}, {-2, 1}} {
		b, err := pngBytes(expose(scene, i, s))
		if err != nil {
			panic(err)
		}
		planes = append(planes, Plane{
			Name: []string{"01-front.png", "02-middle.png", "03-back.png"}[i],
			PNG:  b,
		})
	}
	return request{
		Planes:    planes,
		Shift:     6,
		Radius:    3,
		Mode:      "soft",
		Sharpness: 4.5,
	}
}
