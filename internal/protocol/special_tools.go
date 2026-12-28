package protocol

import (
	"encoding/json"
	"fmt"
	"strings"
)

const customSchema = `{"type":"object","properties":{"input":{"type":"string"}},"required":["input"],"additionalProperties":false}`
const shellSchema = `{"type":"object","properties":{"commands":{"type":"array","items":{"type":"string"},"minItems":1},"timeout_ms":{"type":"integer"},"max_output_length":{"type":"integer"}},"required":["commands"],"additionalProperties":false}`
const patchSchema = `{"type":"object","properties":{"type":{"type":"string","enum":["create_file","update_file","delete_file"]},"path":{"type":"string"},"diff":{"type":"string","description":"Required for create_file and update_file"}},"required":["type","path"],"additionalProperties":false}`

func validateToolOption(raw json.RawMessage, path, want string) error {
	if !fieldPresent(raw) {
		return nil
	}
	var ignored []string
	option, err := conversionObject(raw, path, "type", &ignored)
	if err != nil {
		return err
	}
	if fieldString(option["type"]) != want {
		return fmt.Errorf("%s.type: 仅支持 %s", path, want)
	}
	return nil
}

// 对工具调用的参数和历史使用相同约束，避免在回传时丢失执行参数。
func validateSpecialArguments(kind string, raw json.RawMessage, path string) error {
	allowed := map[string]string{"custom": "input", "shell": "commands timeout_ms max_output_length", "apply_patch": "type path diff"}
	var ignored []string
	args, err := conversionObject(raw, path, allowed[kind], &ignored)
	if err != nil {
		return err
	}
	switch kind {
	case "custom":
		if !isString(args["input"]) {
			return fmt.Errorf("%s.input: 需要字符串", path)
		}
	case "shell":
		var commands []json.RawMessage
		if json.Unmarshal(args["commands"], &commands) != nil || len(commands) == 0 {
			return fmt.Errorf("%s.commands: 需要非空命令数组", path)
		}
		for i, c := range commands {
			if !isString(c) {
				return fmt.Errorf("%s.commands[%d]: 需要字符串", path, i)
			}
		}
		for _, k := range []string{"timeout_ms", "max_output_length"} {
			var n int
			if fieldPresent(args[k]) && (json.Unmarshal(args[k], &n) != nil || n < 0) {
				return fmt.Errorf("%s.%s: 需要非负整数", path, k)
			}
		}
	case "apply_patch":
		if fieldString(args["path"]) == "" {
			return fmt.Errorf("%s.path: 缺少文件路径", path)
		}
		switch fieldString(args["type"]) {
		case "create_file", "update_file":
			if !isString(args["diff"]) {
				return fmt.Errorf("%s.diff: 缺少补丁", path)
			}
		case "delete_file":
			if fieldPresent(args["diff"]) {
				return fmt.Errorf("%s.diff: 删除文件不接受补丁", path)
			}
		default:
			return fmt.Errorf("%s.type: 无效的补丁操作", path)
		}
	}
	return nil
}

func isString(raw json.RawMessage) bool { return len(raw) > 0 && raw[0] == '"' }

func specialItem(kind, id, name string, args json.RawMessage) (map[string]any, error) {
	if id == "" {
		return nil, fmt.Errorf("%s: 上游未返回工具调用 ID", name)
	}
	if err := validateSpecialArguments(kind, args, "tool_call.arguments"); err != nil {
		return nil, err
	}
	switch kind {
	case "custom":
		var value struct {
			Input string `json:"input"`
		}
		if err := json.Unmarshal(args, &value); err != nil {
			return nil, err
		}
		return map[string]any{"type": "custom_tool_call", "id": newID("ctc"), "call_id": id, "name": name, "input": value.Input}, nil
	case "shell":
		return map[string]any{"type": "shell_call", "id": newID("sh"), "call_id": id, "status": "completed", "action": args}, nil
	case "apply_patch":
		return map[string]any{"type": "apply_patch_call", "id": newID("apc"), "call_id": id, "status": "completed", "operation": args}, nil
	}
	return nil, fmt.Errorf("unsupported Responses tool %q", kind)
}

func decodeSpecialHistory(item map[string]json.RawMessage, path string) (string, Block, error) {
	kind := fieldString(item["type"])
	id := fieldString(item["call_id"])
	if id == "" {
		return "", Block{}, fmt.Errorf("%s.call_id: 不能为空", path)
	}
	status := fieldString(item["status"])
	failed := kind == "apply_patch_call_output" && status == "failed"
	if fieldPresent(item["status"]) && status != "completed" && !failed {
		return "", Block{}, fmt.Errorf("%s.status: 工具调用未完成", path)
	}
	fields := " type id call_id status "
	switch kind {
	case "custom_tool_call":
		fields += "name input "
	case "shell_call":
		fields += "action environment "
	case "apply_patch_call":
		fields += "operation "
	case "shell_call_output":
		fields += "output max_output_length "
	default:
		fields += "output "
	}
	for key, value := range item {
		if fieldPresent(value) && (strings.Contains(key, " ") || !strings.Contains(fields, " "+key+" ")) {
			return "", Block{}, fmt.Errorf("%s.%s: 不支持的字段", path, key)
		}
	}
	if strings.HasSuffix(kind, "_output") {
		result := &ToolResult{CallID: id, IsError: failed}
		switch kind {
		case "shell_call_output":
			var outputs []json.RawMessage
			if json.Unmarshal(item["output"], &outputs) != nil || outputs == nil {
				return "", Block{}, fmt.Errorf("%s.output: 需要命令结果数组", path)
			}
			for i, raw := range outputs {
				p := fmt.Sprintf("%s.output[%d]", path, i)
				var ignored []string
				entry, err := conversionObject(raw, p, "stdout stderr outcome", &ignored)
				if err != nil {
					return "", Block{}, err
				}
				if !isString(entry["stdout"]) || !isString(entry["stderr"]) {
					return "", Block{}, fmt.Errorf("%s: 需要 stdout 和 stderr", p)
				}
				outcome, err := conversionObject(entry["outcome"], p+".outcome", "type exit_code", &ignored)
				if err != nil {
					return "", Block{}, err
				}
				var exit int
				switch fieldString(outcome["type"]) {
				case "exit":
					if !fieldPresent(outcome["exit_code"]) || json.Unmarshal(outcome["exit_code"], &exit) != nil {
						return "", Block{}, fmt.Errorf("%s.outcome.exit_code: 需要整数", p)
					}
				case "timeout":
					if fieldPresent(outcome["exit_code"]) {
						return "", Block{}, fmt.Errorf("%s.outcome.exit_code: 超时不接受退出码", p)
					}
				default:
					return "", Block{}, fmt.Errorf("%s.outcome.type: 未知执行结果", p)
				}
			}
			payload := map[string]json.RawMessage{"output": item["output"]}
			if fieldPresent(item["max_output_length"]) {
				var n int
				if json.Unmarshal(item["max_output_length"], &n) != nil || n < 0 {
					return "", Block{}, fmt.Errorf("%s.max_output_length: 需要非负整数", path)
				}
				payload["max_output_length"] = item["max_output_length"]
			}
			encoded, err := json.Marshal(payload)
			if err != nil {
				return "", Block{}, err
			}
			result.Content = string(encoded)
		case "apply_patch_call_output":
			if status == "" || fieldPresent(item["output"]) && !isString(item["output"]) {
				return "", Block{}, fmt.Errorf("%s: 补丁结果需要状态和可选文本", path)
			}
			encoded, err := json.Marshal(map[string]json.RawMessage{"status": item["status"], "output": item["output"]})
			if err != nil {
				return "", Block{}, err
			}
			result.Content = string(encoded)
		default:
			if !isString(item["output"]) {
				return "", Block{}, fmt.Errorf("%s.output: 需要字符串", path)
			}
			result.Content = fieldString(item["output"])
		}
		return "user", Block{Type: "tool_result", ToolResult: result}, nil
	}
	name := "shell"
	args := item["action"]
	switch kind {
	case "custom_tool_call":
		name = fieldString(item["name"])
		if name == "" || !isString(item["input"]) {
			return "", Block{}, fmt.Errorf("%s: 需要自定义工具名称和文本输入", path)
		}
		var err error
		args, err = json.Marshal(map[string]string{"input": fieldString(item["input"])})
		if err != nil {
			return "", Block{}, err
		}
	case "apply_patch_call":
		name = "apply_patch"
		args = item["operation"]
		if err := validateSpecialArguments(name, args, path+".operation"); err != nil {
			return "", Block{}, err
		}
	case "shell_call":
		if err := validateToolOption(item["environment"], path+".environment", "local"); err != nil {
			return "", Block{}, err
		}
		if err := validateSpecialArguments(name, args, path+".action"); err != nil {
			return "", Block{}, err
		}
	}
	return "assistant", Block{Type: "tool_call", ToolCall: &ToolCall{ID: id, Name: name, Arguments: args}}, nil
}
