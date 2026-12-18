package protocol

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
)

type Outcome struct {
	UsageStatus   string `json:"usage_status,omitempty"`
	TerminalEvent string `json:"terminal_event,omitempty"`
	FinishReason  string `json:"finish_reason,omitempty"`
}

func ExtractUsage(body []byte, source string, stream bool) (Usage, string, error) {
	var outcome Outcome
	return outcome.ExtractUsage(body, source, stream)
}

func (o *Outcome) ExtractUsage(body []byte, source string, stream bool) (Usage, string, error) {
	*o = Outcome{UsageStatus: "missing"}
	if !stream {
		usage, raw, err := o.extractDocumentUsage(body, source, "", false)
		if err == nil && usage.TotalTokens == nil {
			usage.TotalTokens = sumPointers(usage.InputTokens, usage.CacheReadTokens, usage.CacheWriteTokens, usage.OutputTokens)
		}
		return usage, string(raw), err
	}

	reader := bufio.NewReader(bytes.NewReader(body))
	var result Usage
	var parseErr error
	for {
		event, err := ReadSSEEvent(reader)
		if data := bytes.TrimSpace(event.Data); bytes.Equal(data, []byte("[DONE]")) {
			if source == Chat {
				o.TerminalEvent = "[DONE]"
			}
		} else if len(data) > 0 {
			usage, _, usageErr := o.extractDocumentUsage(data, source, event.Name, true)
			if usageErr != nil {
				parseErr = usageErr
				break
			}
			mergeExtractedUsage(&result, usage)
		}
		if err != nil {
			if !errors.Is(err, io.EOF) {
				parseErr = err
			}
			break
		}
	}
	if result.TotalTokens == nil {
		result.TotalTokens = sumPointers(result.InputTokens, result.CacheReadTokens, result.CacheWriteTokens, result.OutputTokens)
	}
	if !usagePresent(result) {
		return Usage{}, "", parseErr
	}
	raw, err := json.Marshal(usageMap(result))
	if err != nil {
		return Usage{}, "", err
	}
	return result, string(raw), parseErr
}

func (o *Outcome) extractDocumentUsage(body []byte, source, event string, stream bool) (Usage, json.RawMessage, error) {
	if source == Antigravity {
		document, err := decodeAntigravityDocument(body)
		if err != nil {
			return Usage{}, nil, err
		}
		usage, err := antigravityUsage(document.Usage)
		return usage, document.Usage, err
	}
	var value map[string]json.RawMessage
	if err := json.Unmarshal(body, &value); err != nil {
		return Usage{}, nil, err
	}
	if kind := fieldString(value["type"]); kind != "" {
		event = kind
	}
	if source == Responses && len(value["response"]) > 0 {
		nested := value["response"]
		value = nil
		if err := json.Unmarshal(nested, &value); err != nil {
			return Usage{}, nil, err
		}
	} else if source == Messages && len(value["message"]) > 0 {
		nested := value["message"]
		value = nil
		if err := json.Unmarshal(nested, &value); err != nil {
			return Usage{}, nil, err
		}
	}
	final := !stream
	switch source {
	case Chat:
		var choices []struct {
			Finish string `json:"finish_reason"`
		}
		if json.Unmarshal(value["choices"], &choices) == nil {
			for _, choice := range choices {
				if choice.Finish != "" {
					o.finish(choice.Finish)
				}
			}
			final = final || len(choices) == 0 || o.FinishReason != ""
		}
		if fieldPresent(value["error"]) || event == "error" {
			o.TerminalEvent = "error"
		}
	case Responses:
		switch event {
		case "response.completed", "response.incomplete", "response.failed", "response.cancelled", "error":
			o.TerminalEvent = event
			final = event == "response.completed" || event == "response.incomplete"
		}
		if fieldPresent(value["incomplete_details"]) {
			var details struct {
				Reason string `json:"reason"`
			}
			if json.Unmarshal(value["incomplete_details"], &details) == nil {
				o.finish(details.Reason)
			}
		} else {
			o.finish(fieldString(value["status"]))
		}
	case Messages:
		if event == "message_stop" || event == "error" {
			o.TerminalEvent = event
		}
		if event == "message_delta" {
			var delta struct {
				StopReason string `json:"stop_reason"`
			}
			if json.Unmarshal(value["delta"], &delta) == nil {
				o.finish(delta.StopReason)
				final = delta.StopReason != ""
			}
		} else {
			o.finish(fieldString(value["stop_reason"]))
			final = final || event == "message_stop"
		}
	}
	raw := value["usage"]
	if len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return Usage{}, nil, nil
	}
	var usage Usage
	switch source {
	case Chat:
		var decoded chatStreamUsage
		if err := json.Unmarshal(raw, &decoded); err != nil {
			return Usage{}, nil, err
		}
		usage = decoded.canonical()
	case Responses:
		var decoded responsesStreamUsage
		if err := json.Unmarshal(raw, &decoded); err != nil {
			return Usage{}, nil, err
		}
		usage = decoded.canonical()
	case Messages:
		var decoded messagesStreamUsage
		if err := json.Unmarshal(raw, &decoded); err != nil {
			return Usage{}, nil, err
		}
		usage = decoded.canonical()
	default:
		return Usage{}, nil, errors.New("unsupported usage protocol")
	}
	if usagePresent(usage) {
		if final && (source != Messages || usage.OutputTokens != nil) {
			o.UsageStatus = "reported"
		} else if o.UsageStatus != "reported" {
			o.UsageStatus = "partial"
		}
	}
	return usage, raw, nil
}

// 诊断元数据会在载荷清理后保留，只记录已知协议值。
func (o *Outcome) finish(reason string) {
	switch reason {
	case "stop", "length", "tool_calls", "function_call", "content_filter", "end_turn", "tool_use", "max_tokens", "stop_sequence", "pause_turn", "refusal", "completed", "max_output_tokens", "failed", "cancelled", "incomplete":
		o.FinishReason = reason
	}
}

func mergeExtractedUsage(destination *Usage, source Usage) {
	if source.InputTokens != nil {
		destination.InputTokens = source.InputTokens
	}
	if source.CacheReadTokens != nil {
		destination.CacheReadTokens = source.CacheReadTokens
	}
	if source.CacheWriteTokens != nil {
		destination.CacheWriteTokens = source.CacheWriteTokens
	}
	if source.OutputTokens != nil {
		destination.OutputTokens = source.OutputTokens
	}
	if source.ReasoningTokens != nil {
		destination.ReasoningTokens = source.ReasoningTokens
	}
	if source.TotalTokens != nil {
		destination.TotalTokens = source.TotalTokens
	}
}

func usageMap(usage Usage) map[string]any {
	return map[string]any{
		"input_tokens":       usage.InputTokens,
		"cache_read_tokens":  usage.CacheReadTokens,
		"cache_write_tokens": usage.CacheWriteTokens,
		"output_tokens":      usage.OutputTokens,
		"reasoning_tokens":   usage.ReasoningTokens,
		"total_tokens":       usage.TotalTokens,
	}
}
