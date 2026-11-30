package workbench

type offset struct {
	X int `json:"x"`
	Y int `json:"y"`
}

func magnitude(s offset) int { return s.X*s.X + s.Y*s.Y }
