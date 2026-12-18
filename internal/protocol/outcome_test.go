package protocol

import "testing"

func TestOutcomeIndependentOfTerminal(t *testing.T) {
	start := `data: {"type":"message_start","message":{"usage":{"input_tokens":21,"output_tokens":1}}}` + "\n\n"
	final := `data: {"type":"message_delta","delta":{"stop_reason":"max_tokens"},"usage":{"output_tokens":8}}` + "\n\n"
	for _, tc := range []struct {
		suffix, status, terminal, reason string
		output                           int
		malformed                        bool
	}{
		{"", "partial", "", "", 1, false},
		{"data: broken\n\n", "partial", "", "", 1, true},
		{"data: {\"type\":\"message_stop\"}\n\n", "partial", "message_stop", "", 1, false},
		{final + "data: {\"type\":\"error\"}\n\n", "reported", "error", "max_tokens", 8, false},
	} {
		var o Outcome
		usage, raw, err := o.ExtractUsage([]byte(start+tc.suffix), Messages, true)
		if (err != nil) != tc.malformed || raw == "" || o.UsageStatus != tc.status || o.TerminalEvent != tc.terminal || o.FinishReason != tc.reason || usage.InputTokens == nil || *usage.InputTokens != 21 || usage.OutputTokens == nil || *usage.OutputTokens != tc.output {
			t.Errorf("%+v %s %v", o, raw, err)
		}
	}
}
func TestOutcomeMetadata(t *testing.T) {
	for _, tc := range []struct{ source, body, status, terminal, reason string }{
		{Chat, "data: [DONE]\n\n", "missing", "[DONE]", ""},
		{Chat, `data: {"choices":[{"finish_reason":"private message"}]}` + "\n\n", "missing", "", ""},
		{Responses, `data: {"type":"response.incomplete","response":{"incomplete_details":{"reason":"max_output_tokens"},"usage":{"output_tokens":5}}}` + "\n\n", "reported", "response.incomplete", "max_output_tokens"},
	} {
		var o Outcome
		_, _, err := o.ExtractUsage([]byte(tc.body), tc.source, true)
		if err != nil || o.UsageStatus != tc.status || o.TerminalEvent != tc.terminal || o.FinishReason != tc.reason {
			t.Errorf("%+v %v", o, err)
		}
	}
}
