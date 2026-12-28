package protocol

import (
	"encoding/json"
	"strings"
	"testing"
)

const specialDefinitions = `[{"type":"custom","name":"write_text","format":{"type":"text"}},{"type":"shell","environment":{"type":"local"}},{"type":"apply_patch"},{"type":"function","name":"normal","parameters":{"type":"object"}}]`
const specialResults = `{"type":"custom_tool_call_output","call_id":"c","output":"ok"},{"type":"shell_call_output","call_id":"s","output":[{"stdout":"abc","stderr":"","outcome":{"type":"exit","exit_code":0}}]},{"type":"apply_patch_call_output","call_id":"p","status":"failed","output":"conflict"}`

func TestSpecialToolHistory(t *testing.T) {
	body := []byte(`{"model":"m","tools":` + specialDefinitions + `,"tool_choice":{"type":"shell"},"input":[
{"type":"custom_tool_call","call_id":"c","input":"a\nb","name":"write_text"},
{"type":"shell_call","call_id":"s","action":{"commands":["echo abc"],"timeout_ms":10}},
{"type":"apply_patch_call","call_id":"p","operation":{"type":"update_file","path":"a","diff":"@@ example"}},
` + specialResults + `]}`)
	for _, target := range []string{Chat, Messages} {
		raw, err := ConvertRequest(body, Responses, target, "real", 512)
		if err != nil {
			t.Fatal(err)
		}
		req, err := DecodeRequest(raw, target)
		if err != nil || req.ToolChoice.Name != "shell" || len(req.Tools) != 4 || len(req.Messages) < 2 {
			t.Fatalf("%s: %v", raw, err)
		}
		var calls []*ToolCall
		var results []*ToolResult
		for _, m := range req.Messages {
			for _, b := range m.Blocks {
				if b.ToolCall != nil {
					calls = append(calls, b.ToolCall)
				}
				if b.ToolResult != nil {
					results = append(results, b.ToolResult)
				}
			}
		}
		if len(calls) != 3 || len(results) != 3 {
			t.Fatalf("missing history: %s", raw)
		}
		for i, name := range []string{"write_text", "shell", "apply_patch"} {
			if calls[i].Name != name || calls[i].ID != results[i].CallID || !json.Valid(calls[i].Arguments) {
				t.Fatalf("%s", raw)
			}
		}
		if string(calls[0].Arguments) != `{"input":"a\nb"}` || !strings.Contains(results[1].Content, "abc") || !strings.Contains(results[2].Content, "failed") {
			t.Fatalf("%s", raw)
		}
	}
}
func TestSpecialToolRejections(t *testing.T) {
	for _, tc := range []struct{ input, path string }{
		{`"input":"hi","tools":[{"type":"shell"},{"type":"function","name":"shell"}]`, "$.tools[1].name"},
		{`"input":"hi","tools":[{"type":"shell","environment":{"type":"container_auto"}}]`, "$.tools[0].environment"},
		{`"input":"hi","tools":[{"type":"custom","name":"x","format":{"type":"grammar"}}]`, "$.tools[0].format"},
		{`"input":[{"type":"shell_call","call_id":"x","action":{"commands":[]}}]`, "$.input[0].action.commands"},
		{`"input":[{"type":"apply_patch_call","call_id":"x","operation":{"type":"create_file","path":"file"}}]`, "$.input[0].operation.diff"},
		{`"input":[{"type":"custom_tool_call","call_id":"x","name":"test","input":"a","extra":true}]`, "$.input[0].extra"},
	} {
		_, err := ConvertRequest([]byte(`{"model":"m",`+tc.input+`}`), Responses, Chat, "real", 512)
		if err == nil || !strings.Contains(err.Error(), tc.path) {
			t.Fatalf("%s: %v", tc.input, err)
		}
	}
}
