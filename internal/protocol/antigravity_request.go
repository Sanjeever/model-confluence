package protocol

import (
	"encoding/json"
	"fmt"
	"regexp"

	"strings"
)

var antigravityToolName = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_.-]{0,63}$`)

// PrepareAntigravityRequest 在进入公共解码器前检查本适配器支持的字段。
func PrepareAntigravityRequest(body []byte, source, model string, defaultMax, max int) (Request, []string, error) {
	var ignored []string
	if err := validateConversionInput(body, source, Antigravity, &ignored); err != nil {
		return Request{}, nil, err
	}
	request, err := DecodeRequest(body, source)
	if err != nil {
		return Request{}, nil, err
	}
	request.Model = model
	if request.MaxOutputTokens == nil {
		request.MaxOutputTokens = &defaultMax
	}
	if *request.MaxOutputTokens <= 0 || *request.MaxOutputTokens > max {
		return Request{}, nil, fmt.Errorf("最大输出 Token 须在 1 至 %d 之间", max)
	}
	for _, tool := range request.Tools {
		if !antigravityToolName.MatchString(tool.Name) {
			return Request{}, nil, fmt.Errorf("Antigravity 工具名无效: %q", tool.Name)
		}
		if tool.Kind != "function" {
			return Request{}, nil, fmt.Errorf("Antigravity 尚不支持 %s 工具", tool.Kind)
		}
		if tool.Strict != nil && *tool.Strict {
			return Request{}, nil, fmt.Errorf("tools.%s.strict 无等价的上游保证", tool.Name)
		}
	}
	if request.ToolChoice.Mode != "" && request.ToolChoice.Mode != "auto" && request.ToolChoice.Mode != "none" && request.ToolChoice.Mode != "required" && request.ToolChoice.Mode != "tool" {
		return Request{}, nil, fmt.Errorf("不支持的 tool_choice: %s", request.ToolChoice.Mode)
	}
	if request.ToolChoice.Mode == "tool" {
		found := false
		for _, tool := range request.Tools {
			found = found || tool.Name == request.ToolChoice.Name
		}
		if !found {
			return Request{}, nil, fmt.Errorf("tool_choice 引用了未声明的工具 %q", request.ToolChoice.Name)
		}
	}

	return request, ignored, nil
}

func EncodeAntigravityRequest(request Request, project, requestID string) ([]byte, error) {
	contents := make([]any, 0, len(request.Messages))
	calls := make(map[string]ToolCall)
	previousResults := false
	for mi, message := range request.Messages {
		if len(message.AntigravityContent) > 0 {
			previousResults = false
			contents = append(contents, message.AntigravityContent)
			for _, block := range message.Blocks {
				if block.ToolCall != nil {
					if _, exists := calls[block.ToolCall.ID]; exists {
						return nil, fmt.Errorf("messages[%d]: 重复工具调用 ID", mi)
					}
					calls[block.ToolCall.ID] = *block.ToolCall
				}
			}
			continue
		}
		role := "user"
		if message.Role == "assistant" {
			role = "model"
		}
		parts := make([]any, 0, len(message.Blocks))
		for bi, block := range message.Blocks {
			path := fmt.Sprintf("messages[%d].content[%d]", mi, bi)
			switch block.Type {
			case "text":
				parts = append(parts, map[string]string{"text": block.Text})
			case "image":
				if block.Image == nil || block.Image.Source.Kind != ImageBase64 {
					return nil, fmt.Errorf("%s: Antigravity 图片输入目前要求 base64 或 data URL", path)
				}
				if block.Image.Detail != nil && *block.Image.Detail != "auto" {
					return nil, fmt.Errorf("%s.detail 无等价上游字段", path)
				}
				parts = append(parts, map[string]any{"inlineData": map[string]string{"mimeType": block.Image.Source.MediaType, "data": block.Image.Source.Data}})
			case "tool_call":
				call := block.ToolCall
				if call.ID == "" || call.Name == "" || !json.Valid(call.Arguments) {
					return nil, fmt.Errorf("%s: 工具调用缺少 ID、名称或有效 JSON 参数", path)
				}
				if _, exists := calls[call.ID]; exists {
					return nil, fmt.Errorf("%s: 重复工具调用 ID", path)
				}
				calls[call.ID] = *call
				parts = append(parts, map[string]any{"functionCall": map[string]any{"id": call.ID, "name": call.Name, "args": call.Arguments}})
			case "tool_result":
				result := block.ToolResult
				call, ok := calls[result.CallID]
				if !ok {
					return nil, fmt.Errorf("%s: 找不到工具结果对应的历史调用 %q", path, result.CallID)
				}
				field := "result"
				if result.IsError {
					field = "error"
				}
				response := map[string]any{"name": call.Name, "response": map[string]string{field: result.Content}}
				if call.UpstreamID != "" {
					response["id"] = call.UpstreamID
				} else if !strings.HasPrefix(call.ID, "call_ag_") {
					response["id"] = call.ID
				}
				parts = append(parts, map[string]any{"functionResponse": response})
			default:
				return nil, fmt.Errorf("%s: Antigravity 不支持历史内容类型 %s", path, block.Type)
			}
		}
		onlyResults := len(message.Blocks) > 0
		for _, block := range message.Blocks {
			onlyResults = onlyResults && block.Type == "tool_result"
		}
		if onlyResults && previousResults {
			previous := contents[len(contents)-1].(map[string]any)
			previous["parts"] = append(previous["parts"].([]any), parts...)
		} else {
			contents = append(contents, map[string]any{"role": role, "parts": parts})
		}
		previousResults = onlyResults
	}
	generation := map[string]any{"maxOutputTokens": request.MaxOutputTokens}
	if request.Temperature != nil {
		generation["temperature"] = request.Temperature
	}
	if request.TopP != nil {
		generation["topP"] = request.TopP
	}
	if len(request.Stop) > 0 {
		generation["stopSequences"] = request.Stop
	}
	inner := map[string]any{"contents": contents, "generationConfig": generation}
	if len(request.Instructions) > 0 {
		parts := make([]any, 0, len(request.Instructions))
		for _, instruction := range request.Instructions {
			parts = append(parts, map[string]string{"text": instruction})
		}
		inner["systemInstruction"] = map[string]any{"role": "user", "parts": parts}
	}
	if len(request.Tools) > 0 {
		declarations := make([]any, 0, len(request.Tools))
		for _, tool := range request.Tools {
			declaration := map[string]any{"name": tool.Name, "description": tool.Description}
			if len(tool.Parameters) > 0 {
				declaration["parameters"] = tool.Parameters
			}
			declarations = append(declarations, declaration)
		}
		inner["tools"] = []any{map[string]any{"functionDeclarations": declarations}}
		mode := "AUTO"
		switch request.ToolChoice.Mode {
		case "none":
			mode = "NONE"
		case "required", "tool":
			mode = "ANY"
		}
		choice := map[string]any{"mode": mode}
		if request.ToolChoice.Mode == "tool" {
			choice["allowedFunctionNames"] = []string{request.ToolChoice.Name}
		}
		inner["toolConfig"] = map[string]any{"functionCallingConfig": choice}
	}
	return json.Marshal(map[string]any{"project": project, "model": request.Model, "requestId": requestID, "userAgent": "antigravity", "request": inner})
}

func agPresent(raw json.RawMessage) bool {
	return fieldPresent(raw)
}
