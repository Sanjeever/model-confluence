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
func TestSpecialToolJSONRoundTrip(t *testing.T) {
	for _, target := range []string{Chat, Messages} {
		var conversion Conversion
		_, _, err := conversion.Request([]byte(`{"model":"m","input":"hi","tools":`+specialDefinitions+`}`), Responses, target, "real", 512)
		if err != nil {
			t.Fatal(err)
		}
		upstream := Response{Model: "real", StopReason: "tool_use"}
		for _, call := range []*ToolCall{
			{ID: "c", Name: "write_text", Arguments: json.RawMessage(`{"input":"raw\ntext"}`)},
			{ID: "s", Name: "shell", Arguments: json.RawMessage(`{"commands":["echo ok"]}`)},
			{ID: "p", Name: "apply_patch", Arguments: json.RawMessage(`{"type":"delete_file","path":"test"}`)},
			{ID: "f", Name: "normal", Arguments: json.RawMessage(`{}`)},
		} {
			upstream.Blocks = append(upstream.Blocks, Block{Type: "tool_call", ToolCall: call})
		}
		body, err := EncodeResponse(upstream, target)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := conversion.Response(body, target, Responses, "m")
		if err != nil {
			t.Fatal(err)
		}
		var output struct{ Output []json.RawMessage }
		if json.Unmarshal(raw, &output) != nil || len(output.Output) != 4 {
			t.Fatalf("%s", raw)
		}
		for i, kind := range []string{"custom_tool_call", "shell_call", "apply_patch_call", "function_call"} {
			var item struct{ Type string }
			if json.Unmarshal(output.Output[i], &item) != nil || item.Type != kind {
				t.Fatalf("%s", raw)
			}
		}
		history := `{"model":"m","input":[` + string(output.Output[0]) + "," + string(output.Output[1]) + "," + string(output.Output[2]) + "," + specialResults + `]}`
		next, err := ConvertRequest([]byte(history), Responses, target, "real", 256)
		if err != nil || !strings.Contains(string(next), "raw") {
			t.Fatalf("%s: %v", next, err)
		}
		plain, err := ConvertResponse(body, target, Responses, "m")
		if err != nil || strings.Contains(string(plain), "shell_call") {
			t.Fatalf("leaked tool context: %s %v", plain, err)
		}
	}
}

func TestInvalidSpecialArgumentsStayUncommitted(t *testing.T) {
	var conversion Conversion
	if _, _, err := conversion.Request([]byte(`{"model":"m","input":"hi","tools":`+specialDefinitions+`}`), Responses, Chat, "real", 256); err != nil {
		t.Fatal(err)
	}
	stream, err := conversion.Stream(Chat, Responses, "m")
	if err != nil {
		t.Fatal(err)
	}
	_, content, done, err := stream.Convert(SSEEvent{Data: []byte(`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c","function":{"name":"shell","arguments":"{}"}}]}}]}`)})
	if err != nil || content || done {
		t.Fatalf("premature output %v %v %v", content, done, err)
	}
	_, content, done, err = stream.Convert(SSEEvent{Data: []byte(`{"choices":[{"delta":{},"finish_reason":"tool_calls"}]}`)})
	if err == nil || !strings.Contains(err.Error(), "commands") || content || done {
		t.Fatalf("invalid tool accepted: %v", err)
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
