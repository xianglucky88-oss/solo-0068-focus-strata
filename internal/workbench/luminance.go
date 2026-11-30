package workbench

import "image"

func luminance(img *image.NRGBA) []float64 {
	light := make([]float64, len(img.Pix)/4)
	for i := range light {
		v := img.Pix[4*i:]
		light[i] = (.2126*float64(v[0]) + .7152*float64(v[1]) + .0722*float64(v[2])) / 255
	}
	return light
}
