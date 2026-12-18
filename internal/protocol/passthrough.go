package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
)

// 同协议只观察语义和终止事件。保留扩展字段、注释及 SSE 的非 data 行。
func (c *StreamConverter) passthrough(input SSEEvent) ([][]byte, bool, bool, error) {
	c.decoder.passthrough = true
	events, err := c.decoder.Decode(input)
	if err != nil {
		return nil, false, false, err
	}
	var content, done bool
	for _, event := range events {
		content = content || event.content()
		done = done || event.Kind == streamDone
	}
	if input.Name == "error" {
		return nil, false, false, errors.New("upstream stream returned an error")
	}
	if len(bytes.TrimSpace(input.Data)) == 0 || (done && c.decoder.protocol == Chat) {
		return [][]byte{input.Raw}, content, done, nil
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(input.Data, &root); err != nil {
		return nil, false, false, err
	}
	if root == nil {
		return nil, false, false, errors.New("expected SSE JSON object")
	}
	if c.decoder.protocol == Chat && c.encoder.omitChatUsage && len(root["usage"]) > 0 && string(root["usage"]) != "null" {
		var choices []json.RawMessage
		if json.Unmarshal(root["choices"], &choices) == nil && len(choices) == 0 {
			return nil, false, false, nil
		}
	}
	model, err := json.Marshal(c.encoder.model)
	if err != nil {
		return nil, false, false, err
	}
	changed := false
	if _, ok := root["model"]; ok {
		root["model"] = model
		changed = true
	}
	nested := ""
	switch c.decoder.protocol {
	case Responses:
		nested = "response"
	case Messages:
		nested = "message"
	}
	if nested != "" && len(root[nested]) > 0 && bytes.Contains(root[nested], []byte(`"model"`)) {
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(root[nested], &obj); err != nil {
			return nil, false, false, err
		}
		if _, ok := obj["model"]; ok {
			obj["model"] = model
			root[nested], err = json.Marshal(obj)
			if err != nil {
				return nil, false, false, err
			}
			changed = true
		}
	}
	if !changed {
		return [][]byte{input.Raw}, content, done, nil
	}
	data, err := json.Marshal(root)
	if err != nil {
		return nil, false, false, err
	}
	var out bytes.Buffer
	for line := range bytes.SplitAfterSeq(input.Raw, []byte("\n")) {
		if !bytes.HasPrefix(line, []byte("data:")) {
			out.Write(line)
			continue
		}
		if data != nil {
			out.WriteString("data: ")
			out.Write(data)
			if bytes.HasSuffix(line, []byte("\r\n")) {
				out.WriteByte('\r')
			}
			out.WriteByte('\n')
			data = nil
		}
	}
	return [][]byte{out.Bytes()}, content, done, nil
}
