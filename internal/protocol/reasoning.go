package protocol

import (
	"encoding/json"
	"fmt"
)

// 仅提取可见文本。签名与加密状态不能作为其他协议的推理历史。
func plainReasoning(item map[string]json.RawMessage, path string) ([]Block, error) {
	var result []Block
	for _, field := range []string{"summary", "content"} {
		if !fieldPresent(item[field]) {
			continue
		}
		var parts []json.RawMessage
		if err := json.Unmarshal(item[field], &parts); err != nil {
			return nil, fmt.Errorf("%s.%s: %w", path, field, err)
		}
		for i, raw := range parts {
			p := fmt.Sprintf("%s.%s[%d]", path, field, i)
			var ignored []string
			part, err := conversionObject(raw, p, "type text", &ignored)
			if err != nil {
				return nil, err
			}
			kind := "summary_text"
			if field == "content" {
				kind = "reasoning_text"
			}
			if fieldString(part["type"]) != kind {
				return nil, fmt.Errorf("%s.type: 需要 %s", p, kind)
			}
			text := fieldString(part["text"])
			if text == "" {
				return nil, fmt.Errorf("%s.text: 需要非空明文", p)
			}
			result = append(result, Block{Type: "reasoning", Text: text})
		}
	}
	return result, nil
}
