package workbench

import "fmt"

func validate(r request) error {
	if len(r.Planes) < 2 || len(r.Planes) > 8 || r.Shift < 0 || r.Shift > 10 || r.Radius < 1 || r.Radius > 8 || (r.Mode != "hard" && r.Mode != "soft") || r.Sharpness < 1 || r.Sharpness > 8 {
		return fmt.Errorf("焦平面数量或融合参数超出范围")
	}
	names := map[string]bool{}
	for _, p := range r.Planes {
		if p.Name == "" || names[p.Name] {
			return fmt.Errorf("文件名不能为空或重复")
		}
		names[p.Name] = true
	}
	return nil
}

// validateGroups 校验短时复拍请求：2–8 个焦层高度，每个高度 1–3 张按序原片。
func validateGroups(r request) error {
	if r.Shift < 0 || r.Shift > 10 || r.Radius < 1 || r.Radius > 8 || (r.Mode != "hard" && r.Mode != "soft") || r.Sharpness < 1 || r.Sharpness > 8 {
		return fmt.Errorf("融合参数超出范围")
	}
	if len(r.Groups) < 2 || len(r.Groups) > 8 {
		return fmt.Errorf("焦层高度数量必须为 2–8 个")
	}
	names := map[string]bool{}
	for _, g := range r.Groups {
		if g.Name == "" || names[g.Name] {
			return fmt.Errorf("焦层高度名不能为空或重复")
		}
		names[g.Name] = true
		if len(g.Shots) < 1 || len(g.Shots) > 3 {
			return fmt.Errorf("焦层 %q 的复拍数量必须为 1–3 张", g.Name)
		}
		for si, s := range g.Shots {
			if len(s.PNG) == 0 {
				return fmt.Errorf("焦层 %q 的第 %d 张复拍缺少 PNG", g.Name, si+1)
			}
		}
	}
	return nil
}
