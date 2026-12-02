package workbench

import (
	"image"
	"image/color"
)

// grayDemo builds a small opaque group mixing 16-bit plates with an 8-bit
// plate. Each 16-bit plate carries sharp fine stripes in a different region,
// so segmented hard selection picks the plate whose low-bit texture is
// actually visible there; the 8-bit flat plate is encoded at code 100 and
// therefore read back as 25700 on the shared ruler.
func grayDemo() request {
	const w, h = 120, 80
	base := uint16(25700)
	build16 := func(sharpRegion func(x, y int) bool) *image.Gray16 {
		img := image.NewGray16(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				value := base
				if x >= w/2 {
					value += 6 // different base gray in the right flat field
				}
				if sharpRegion(x, y) && x%6 < 3 {
					value += 9 // low-bit fine stripe, same high byte as base
				}
				img.SetGray16(x, y, color.Gray16{value})
			}
		}
		return img
	}
	top := build16(func(x, y int) bool { return y < h/2 && x < w-18 })
	bottom := build16(func(x, y int) bool { return y >= h/2 && x < w-18 })
	flat8 := image.NewGray(image.Rect(0, 0, w, h))
	for i := range flat8.Pix {
		flat8.Pix[i] = 100
	}
	// The 8-bit flat plate is listed first, so every flat region where all
	// scores tie selects it: the downloadable 16-bit PNG then carries ruler
	// code 25700 traced back to an 8-bit original, while the sharp regions
	// switch to the 16-bit plates that actually show the low-bit texture.
	planes := []Plane{
		planePNG("01-flat-8bit.png", flat8),
		planePNG("02-dark-top-16bit.png", top),
		planePNG("03-dark-bottom-16bit.png", bottom),
	}
	return request{planes, 0, 3, "hard", 4.5, "gray16"}
}
