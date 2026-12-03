package workbench

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
)

// maskSwitch 兼容请求中 “masks” 键的两种自然写法：
//   - "masks": true：仅打开像素有效标注功能，遮罩放在各 plane 的 mask 字段；
//   - "masks": ["<base64 PNG>", ...]：顶层按 planes 顺序直接给出每张遮罩。
type maskSwitch struct {
	On    bool
	Files [][]byte
}

func (m maskSwitch) MarshalJSON() ([]byte, error) {
	if len(m.Files) > 0 {
		return json.Marshal(m.Files)
	}
	return json.Marshal(m.On)
}

func (m *maskSwitch) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		var encoded []string
		if err := json.Unmarshal(trimmed, &encoded); err != nil {
			return err
		}
		m.Files = make([][]byte, len(encoded))
		for i, s := range encoded {
			raw, err := base64.StdEncoding.DecodeString(s)
			if err != nil {
				return err
			}
			m.Files[i] = raw
		}
		m.On = true
		return nil
	}
	var on bool
	if err := json.Unmarshal(trimmed, &on); err != nil {
		return err
	}
	m.On = on
	m.Files = nil
	return nil
}
