package workbench

// intOffset 只用于无标记时的整像素平移搜索；最终帧位移统一用浮点 shift。
type intOffset struct {
	X int
	Y int
}

func magnitude(s intOffset) int { return s.X*s.X + s.Y*s.Y }
