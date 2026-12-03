package workbench

import (
	"image"
	"sort"
)

// channelStat 是一个卡面框在单通道上的稳健统计。
type channelStat struct {
	median  float64
	clipped bool // 中位数触顶（255），该阶在该通道不可用于标定
}

// boxStats 收集框内各通道像素并取中位数。中位数能压制框内少数局部反光点。
func boxStats(img *image.NRGBA, rect image.Rectangle) [3]channelStat {
	w := img.Rect.Dx()
	var collect [3][]uint8
	area := rect.Dx() * rect.Dy()
	for c := 0; c < 3; c++ {
		collect[c] = make([]uint8, 0, area)
	}
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			pix := img.Pix[4*(y*w+x):]
			for c := 0; c < 3; c++ {
				collect[c] = append(collect[c], pix[c])
			}
		}
	}
	var out [3]channelStat
	for c := 0; c < 3; c++ {
		values := collect[c]
		sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
		n := len(values)
		med := float64(values[n/2])
		if n%2 == 0 {
			med = (med + float64(values[n/2-1])) / 2
		}
		out[c] = channelStat{median: med, clipped: med >= 255}
	}
	return out
}
