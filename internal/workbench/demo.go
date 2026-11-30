package workbench

func demo() request {
	scene := specimen(216, 144)
	planes := make([]Plane, 0, 3)
	for i, s := range []offset{{0, 0}, {3, -2}, {-2, 1}} {
		b, err := pngBytes(expose(scene, i, s))
		if err != nil {
			panic(err)
		}
		planes = append(planes, Plane{[]string{"01-front.png", "02-middle.png", "03-back.png"}[i], b})
	}
	return request{planes, 6, 3, "soft", 4.5}
}
