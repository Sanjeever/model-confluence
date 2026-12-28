package protocol

import (
	"encoding/json"
	"maps"
)

func specialResponseType(kind string) bool {
	return kind == "custom_tool_call" || kind == "shell_call" || kind == "apply_patch_call"
}

// 函数参数可能在转义序列中间分片。待参数完整后再发原生事件，避免暴露 JSON 包装。
func (e *streamEncoder) closeSpecialTool(tool *encodedTool, kind string) ([][]byte, error) {
	args := json.RawMessage(tool.arguments.String())
	item, err := specialItem(kind, tool.callID, tool.name, args)
	if err != nil {
		return nil, err
	}
	tool.specialItem = item
	start := maps.Clone(item)
	var chunks [][]byte
	emit := func(event string, fields map[string]any) error {
		fields["output_index"] = tool.targetIndex
		data, err := e.responsesEvent(event, fields)
		if err != nil {
			return err
		}
		chunks = append(chunks, data)
		return nil
	}
	switch kind {
	case "custom":
		start["input"] = ""
	case "shell":
		start["status"] = "in_progress"
		start["action"] = map[string]any{"commands": []string{}}
	case "apply_patch":
		start["status"] = "in_progress"
	}
	if err := emit("response.output_item.added", map[string]any{"item": start}); err != nil {
		return nil, err
	}
	switch kind {
	case "custom":
		if err := emit("response.custom_tool_call_input.delta", map[string]any{"item_id": item["id"], "delta": item["input"]}); err != nil {
			return nil, err
		}
		if err := emit("response.custom_tool_call_input.done", map[string]any{"item_id": item["id"], "input": item["input"]}); err != nil {
			return nil, err
		}
	case "shell":
		var action struct {
			Commands []string `json:"commands"`
		}
		if err := json.Unmarshal(args, &action); err != nil {
			return nil, err
		}
		for i, cmd := range action.Commands {
			if err := emit("response.shell_call_command.added", map[string]any{"command_index": i, "command": ""}); err != nil {
				return nil, err
			}
			if err := emit("response.shell_call_command.delta", map[string]any{"command_index": i, "delta": cmd}); err != nil {
				return nil, err
			}
			if err := emit("response.shell_call_command.done", map[string]any{"command_index": i, "command": cmd}); err != nil {
				return nil, err
			}
		}
	}
	if err := emit("response.output_item.done", map[string]any{"item": item}); err != nil {
		return nil, err
	}
	e.emittedSpecial = true
	return chunks, nil
}
