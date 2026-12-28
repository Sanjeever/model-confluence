package protocol

import (
	"encoding/json"
	"testing"
)

func TestPlainReasoningHistoryWithToolResult(t *testing.T) {
	body := []byte(`{"model":"m","messages":[{"role":"user","content":"q"},{"role":"assistant","reasoning_content":"first","content":"answer","tool_calls":[{"type":"function","id":"one","function":{"name":"lookup","arguments":"{}"}}]},{"role":"tool","tool_call_id":"one","content":"ok"},{"role":"assistant","reasoning_content":"second","content":"done"}]}`)
	for _, route := range [][]string{{Chat, Responses, Messages, Chat}, {Chat, Messages, Responses, Chat}} {
		raw := body
		for i := 1; i < len(route); i++ {
			next, err := ConvertRequest(raw, route[i-1], route[i], "m", 256)
			if err != nil {
				t.Fatalf("%v step %d: %v / %s", route, i, err, raw)
			}
			req, err := DecodeRequest(next, route[i])
			if err != nil || len(req.Messages) != 4 {
				t.Fatalf("%v %v: %s", route, err, next)
			}
			b := req.Messages[1].Blocks
			if len(b) != 3 || b[0].Type != "reasoning" || b[0].Text != "first" || b[1].Text != "answer" || b[2].ToolCall.ID != "one" || req.Messages[2].Blocks[0].ToolResult.CallID != "one" || req.Messages[3].Blocks[0].Text != "second" {
				t.Fatalf("%v: %s", route, next)
			}
			raw = next
		}
	}
}
func TestResponsesOutputAsHistory(t *testing.T) {
	raw, err := ConvertResponse([]byte(`{"choices":[{"message":{"reasoning_content":"analysis","content":"answer","tool_calls":[{"id":"x","function":{"name":"find","arguments":"{}"}}]}}]}`), Chat, Responses, "m")
	if err != nil {
		t.Fatal(err)
	}
	var out struct{ Output json.RawMessage }
	if err = json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{Chat, Messages} {
		body := []byte(`{"model":"m","input":` + string(out.Output) + `}`)
		next, err := ConvertRequest(body, Responses, target, "m", 256)
		if err != nil {
			t.Fatal(err)
		}
		req, err := DecodeRequest(next, target)
		if err != nil || len(req.Messages) != 1 || len(req.Messages[0].Blocks) != 3 || req.Messages[0].Blocks[0].Text != "analysis" {
			t.Fatalf("%s %v", next, err)
		}
	}
}
