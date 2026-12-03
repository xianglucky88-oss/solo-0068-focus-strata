package workbench

import "image"

// 演示用基准标记在参考帧坐标系中的中心位置。
// 放在边缘定位带（expose 中恒为 r=0、不做失焦模糊），保证各焦层的
// 标记像素一致，模板匹配的亚像素估计稳定；也对应真实的边缘定位标记。
var demoMarkerCenters = []image.Point{{40, 11}, {176, 133}}

func demo() request {
	scene := specimen(216, 144)
	stampFiducials(scene, demoMarkerCenters)
	shifts := []intOffset{{0, 0}, {3, -2}, {-2, 1}}
	names := []string{"01-front.png", "02-middle.png", "03-back.png"}
	planes := make([]Plane, 0, 3)
	for i, s := range shifts {
		b, err := pngBytes(expose(scene, i, s))
		if err != nil {
			panic(err)
		}
		planes = append(planes, Plane{names[i], b})
	}
	return request{planes, 6, 3, "soft", 4.5, demoMarkers(names, shifts)}
}

// demoMarkers 在两个同名基准标记上为每张原片框出查找范围。
// 框中心相对真实标记位置故意留出偏移，证明框只限定查找范围。
func demoMarkers(names []string, shifts []intOffset) []MarkerBox {
	const size = 16
	jitter := []image.Point{{-2, 1}, {1, -1}, {2, 0}}
	var boxes []MarkerBox
	for pi, s := range shifts {
		for ai, center := range demoMarkerCenters {
			trueX := center.X + s.X
			trueY := center.Y + s.Y
			j := jitter[pi]
			boxes = append(boxes, MarkerBox{
				Plane:  names[pi],
				Name:   markerNames[ai],
				X:      trueX - size/2 + j.X,
				Y:      trueY - size/2 + j.Y,
				Width:  size,
				Height: size,
			})
		}
	}
	return boxes
}

var markerNames = []string{"edge-tl", "edge-br"}
