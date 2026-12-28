package protocol

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

func fieldPresent(raw json.RawMessage) bool {
	return len(raw) > 0 && !bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

func conversionObject(raw json.RawMessage, path, allowed string, ignored *[]string) (map[string]json.RawMessage, error) {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil || object == nil {
		return nil, fmt.Errorf("%s 必须是 JSON 对象", path)
	}
	var unsupported []string
	for field, value := range object {
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			continue
		}
		if field == "cache_control" && strings.Contains(" "+allowed+" ", " cache_control ") || field == "prompt_cache_key" && path == "$" {
			*ignored = append(*ignored, path+"."+field)
			continue
		}
		if field == "" || strings.Contains(field, " ") || !strings.Contains(" "+allowed+" ", " "+field+" ") {
			if field == "file_id" {
				return nil, fmt.Errorf("%s.file_id is not supported", path)
			}
			unsupported = append(unsupported, path+"."+field)
		}
	}
	if len(unsupported) > 0 {
		sort.Strings(unsupported)
		return nil, fmt.Errorf("不支持字段: %s", strings.Join(unsupported, ", "))
	}
	return object, nil
}

func fieldString(raw json.RawMessage) string {
	var value string
	_ = json.Unmarshal(raw, &value)
	return value
}

func validateConversionInput(body []byte, source, target string, ignored *[]string) error {
	fields := "model tools tool_choice stream temperature top_p prompt_cache_key"
	switch source {
	case Chat:
		fields += " messages max_tokens max_completion_tokens stop parallel_tool_calls stream_options"
	case Responses:
		fields += " input instructions max_output_tokens parallel_tool_calls store"
	case Messages:
		fields += " messages system max_tokens stop_sequences"
	default:
		return fmt.Errorf("不支持的客户端协议 %s", source)
	}
	if target != Antigravity {
		switch source {
		case Chat:
			fields += " reasoning_effort"
		case Responses:
			fields += " reasoning background"
		case Messages:
			fields += " output_config"
		}
	}
	root, err := conversionObject(body, "$", fields, ignored)
	if err != nil {
		return err
	}
	if fieldPresent(root["store"]) && string(root["store"]) != "false" {
		return fmt.Errorf("$.store 必须为 false")
	}
	for _, field := range []string{"reasoning", "output_config"} {
		if fieldPresent(root[field]) {
			if _, err := conversionObject(root[field], "$."+field, "effort", ignored); err != nil {
				return err
			}
		}
	}
	if fieldPresent(root["max_tokens"]) && fieldPresent(root["max_completion_tokens"]) {
		return fmt.Errorf("$.max_tokens 和 $.max_completion_tokens 不能同时提供")
	}
	if target == Antigravity && fieldPresent(root["parallel_tool_calls"]) && string(root["parallel_tool_calls"]) != "true" {
		return fmt.Errorf("$.parallel_tool_calls: Antigravity 无法保证禁止并行工具调用")
	}
	if fieldPresent(root["stream_options"]) {
		options, err := conversionObject(root["stream_options"], "$.stream_options", "include_usage", ignored)
		if err != nil {
			return err
		}
		if fieldPresent(options["include_usage"]) && string(options["include_usage"]) != "true" && string(options["include_usage"]) != "false" {
			return fmt.Errorf("$.stream_options.include_usage 必须为布尔值")
		}
	}
	for _, field := range []string{"instructions", "system"} {
		if fieldPresent(root[field]) {
			if err := validateContent(root[field], "$."+field, "", ignored); err != nil {
				return err
			}
		}
	}
	messageField := "messages"
	if source == Responses {
		messageField = "input"
	}
	raw := bytes.TrimSpace(root[messageField])
	if len(raw) == 0 {
		return fmt.Errorf("$.%s 不能为空", messageField)
	}
	if source != Responses || raw[0] != '"' {
		var messages []json.RawMessage
		if err := json.Unmarshal(raw, &messages); err != nil {
			return fmt.Errorf("$.%s 必须是数组", messageField)
		}
		seenContent := false
		for i, message := range messages {
			path := fmt.Sprintf("$.%s[%d]", messageField, i)
			allowed := "role content"
			if source == Chat {
				allowed += " tool_calls tool_call_id"
				if target != Antigravity {
					allowed += " reasoning_content"
				}
			}
			if source == Responses {
				var header struct {
					Type string `json:"type"`
				}
				if err := json.Unmarshal(message, &header); err != nil {
					return fmt.Errorf("%s: %w", path, err)
				}
				switch header.Type {
				case "custom_tool_call", "custom_tool_call_output", "shell_call", "shell_call_output", "apply_patch_call", "apply_patch_call_output":
					if target == Antigravity {
						return fmt.Errorf("%s.type: Antigravity 不支持特殊工具历史", path)
					}
					seenContent = true
					continue // 由 decodeSpecialHistory 逐类型校验。
				case "reasoning":
					if target == Antigravity {
						return fmt.Errorf("%s.type: Antigravity 不支持推理历史", path)
					}
					allowed = "type id summary content status"
				case "input_image":
					allowed = "type image_url detail"
				case "input_text":
					allowed = "type text"
				case "function_call":
					allowed = "type id call_id name arguments status"
				case "function_call_output":
					allowed = "type id call_id output status"
				default:
					allowed += " type id status"
				}
			}
			item, err := conversionObject(message, path, allowed, ignored)
			if err != nil {
				return err
			}
			role := fieldString(item["role"])
			if fieldPresent(item["status"]) && fieldString(item["status"]) != "completed" {
				return fmt.Errorf("%s.status: 需要已完成的历史", path)
			}
			if fieldPresent(item["reasoning_content"]) && (role != "assistant" || fieldString(item["reasoning_content"]) == "") {
				return fmt.Errorf("%s.reasoning_content: 需要 assistant 的非空明文", path)
			}
			if role == "system" || role == "developer" {
				if seenContent {
					return fmt.Errorf("%s.role: 不支持对话中途的 system/developer", path)
				}
			} else {
				seenContent = true
			}
			if source == Responses && fieldString(item["type"]) == "reasoning" {
				continue
			}
			for _, field := range []string{"content", "output"} {
				if fieldPresent(item[field]) {
					var history string
					if role == "assistant" && field == "content" && target != Antigravity {
						history = source
					}
					if err := validateContent(item[field], path+"."+field, history, ignored); err != nil {
						return err
					}
				}
			}
			if fieldPresent(item["tool_calls"]) {
				var calls []json.RawMessage
				if err := json.Unmarshal(item["tool_calls"], &calls); err != nil {
					return err
				}
				for j, call := range calls {
					cp := fmt.Sprintf("%s.tool_calls[%d]", path, j)
					obj, err := conversionObject(call, cp, "id type function", ignored)
					if err != nil {
						return err
					}
					if _, err := conversionObject(obj["function"], cp+".function", "name arguments", ignored); err != nil {
						return err
					}
				}
			}
		}
	}
	if fieldPresent(root["tools"]) {
		var tools []json.RawMessage
		if err := json.Unmarshal(root["tools"], &tools); err != nil {
			return err
		}
		for i, raw := range tools {
			path := fmt.Sprintf("$.tools[%d]", i)
			allowed := "type name description parameters strict"
			if source == Responses {
				var header struct {
					Type string `json:"type"`
				}
				if err := json.Unmarshal(raw, &header); err != nil {
					return fmt.Errorf("%s: %w", path, err)
				}
				switch header.Type {
				case "custom":
					allowed = "type name description format"
				case "shell":
					allowed = "type environment"
				case "apply_patch":
					allowed = "type"
				}
			}
			if source == Chat {
				allowed = "type function"
			}
			if source == Messages {
				allowed = "type name description input_schema cache_control"
			}
			tool, err := conversionObject(raw, path, allowed, ignored)
			if err != nil {
				return err
			}
			if source == Chat {
				tool, err = conversionObject(tool["function"], path+".function", "name description parameters strict", ignored)
				if err != nil {
					return err
				}
				path += ".function"
			}
			if target == Messages && string(tool["strict"]) == "true" {
				return fmt.Errorf("%s.strict 无等价的上游保证", path)
			}
			if fieldPresent(tool["strict"]) && string(tool["strict"]) != "true" && string(tool["strict"]) != "false" {
				return fmt.Errorf("%s.strict 必须为布尔值", path)
			}
		}
	}
	if choice := bytes.TrimSpace(root["tool_choice"]); fieldPresent(choice) && choice[0] == '"' {
		if source == Messages {
			return fmt.Errorf("$.tool_choice 必须是对象")
		}
		switch fieldString(choice) {
		case "auto", "required", "none":
		default:
			return fmt.Errorf("$.tool_choice 不受支持")
		}
	}
	if choice := bytes.TrimSpace(root["tool_choice"]); fieldPresent(choice) && choice[0] != '"' {
		allowed := "type name"
		if source == Chat {
			allowed = "type function"
		}
		if source == Messages {
			allowed += " disable_parallel_tool_use"
		}
		object, err := conversionObject(choice, "$.tool_choice", allowed, ignored)
		if err != nil {
			return err
		}
		if source == Chat && fieldPresent(object["function"]) {
			function, err := conversionObject(object["function"], "$.tool_choice.function", "name", ignored)
			if err != nil {
				return err
			}
			if fieldString(function["name"]) == "" {
				return fmt.Errorf("$.tool_choice.function.name 不能为空")
			}
		}
		kind := fieldString(object["type"])
		if source == Responses && (kind == "custom" || kind == "shell" || kind == "apply_patch") {
			if target == Antigravity {
				return fmt.Errorf("$.tool_choice.type: Antigravity 不支持特殊工具")
			}
			if kind == "custom" && fieldString(object["name"]) == "" || kind != "custom" && fieldPresent(object["name"]) {
				return fmt.Errorf("$.tool_choice.name: 特殊工具名称无效")
			}
		} else if source == Messages {
			if target == Antigravity && fieldPresent(object["disable_parallel_tool_use"]) && string(object["disable_parallel_tool_use"]) != "false" {
				return fmt.Errorf("$.tool_choice.disable_parallel_tool_use: Antigravity 无法保证禁止并行工具调用")
			}
			if kind != "auto" && kind != "any" && kind != "none" && kind != "tool" {
				return fmt.Errorf("$.tool_choice.type 不受支持")
			}
			if kind == "tool" && fieldString(object["name"]) == "" {
				return fmt.Errorf("$.tool_choice.name 不能为空")
			}
		} else {
			if kind != "function" {
				return fmt.Errorf("$.tool_choice.type 必须为 function")
			}
			if source == Responses && fieldString(object["name"]) == "" || source == Chat && !fieldPresent(object["function"]) {
				return fmt.Errorf("$.tool_choice 缺少工具名称")
			}
		}
	}
	sort.Strings(*ignored)
	return nil
}

func validateContent(raw json.RawMessage, path, history string, ignored *[]string) error {
	raw = bytes.TrimSpace(raw)
	if !fieldPresent(raw) || raw[0] == '"' {
		return nil
	}
	var blocks []json.RawMessage
	if err := json.Unmarshal(raw, &blocks); err != nil {
		return fmt.Errorf("%s 必须是文本或内容数组", path)
	}
	for i, raw := range blocks {
		bp := fmt.Sprintf("%s[%d]", path, i)
		var header struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(raw, &header); err != nil {
			return err
		}
		fields := "type"
		switch header.Type {
		case "thinking":
			if history != Messages {
				return fmt.Errorf("%s.type: 不支持转换 thinking", bp)
			}
			fields += " thinking"
		case "text", "input_text", "output_text":
			fields += " text cache_control"
			if history == Responses && header.Type == "output_text" {
				fields += " annotations"
			}
		case "image_url":
			fields += " image_url"
		case "input_image":
			fields += " image_url detail"
		case "image":
			fields += " source cache_control"
		case "tool_use":
			fields += " id name input cache_control"
		case "tool_result":
			fields += " tool_use_id content is_error cache_control"
		default:
			return fmt.Errorf("%s.type: 不支持 %q", bp, header.Type)
		}
		block, err := conversionObject(raw, bp, fields, ignored)
		if err != nil {
			return err
		}
		if fieldPresent(block["annotations"]) {
			var annotations []json.RawMessage
			if json.Unmarshal(block["annotations"], &annotations) != nil || len(annotations) != 0 {
				return fmt.Errorf("%s.annotations: 无法转换非空注释", bp)
			}
		}
		if header.Type == "image_url" {
			if _, err := conversionObject(block["image_url"], bp+".image_url", "url detail", ignored); err != nil {
				return err
			}
		}
		if header.Type == "image" {
			if _, err := conversionObject(block["source"], bp+".source", "type media_type data url", ignored); err != nil {
				return err
			}
		}
		if header.Type == "thinking" && fieldString(block["thinking"]) == "" {
			return fmt.Errorf("%s.thinking 必须是非空字符串", bp)
		}
		if header.Type == "tool_use" && (fieldString(block["name"]) == "" || fieldString(block["id"]) == "" || !bytes.HasPrefix(bytes.TrimSpace(block["input"]), []byte("{"))) {
			return fmt.Errorf("%s: tool_use 需要名称、ID 和对象参数", bp)
		}
		if header.Type == "tool_result" {
			if fieldString(block["tool_use_id"]) == "" {
				return fmt.Errorf("%s.tool_use_id 必须是非空字符串", bp)
			}
			if fieldPresent(block["is_error"]) && string(block["is_error"]) != "false" && string(block["is_error"]) != "true" {
				return fmt.Errorf("%s.is_error 必须为布尔值", bp)
			}
			if err := validateContent(block["content"], bp+".content", "", ignored); err != nil {
				return err
			}
		}
	}
	return nil
}
