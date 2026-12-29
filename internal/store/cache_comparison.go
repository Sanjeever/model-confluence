package store

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"reflect"

	"github.com/Sanjeever/model-confluence/internal/protocol"
)

type CacheComparison struct {
	// Available 要求两个请求仍有可比较的同协议上游载荷。
	Available bool `json:"available"`
	// SystemChanged 表示系统指令或开发者消息发生变化。
	SystemChanged bool `json:"system_changed,omitempty"`
	// ToolsChanged 表示工具声明发生变化。
	ToolsChanged bool `json:"tools_changed,omitempty"`
}

// CompareCacheInputs 仅在管理员查看时解压指定的两个上游请求，不在转发路径中解析正文。
func (s *Store) CompareCacheInputs(ctx context.Context, id, previous string) (CacheComparison, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT a.upstream_protocol, a.request_body, a.request_body_encoding
		FROM requests r JOIN attempts a ON a.id=(
			SELECT id FROM attempts WHERE request_id=r.id AND status='completed' ORDER BY position DESC LIMIT 1)
		WHERE r.id IN (?,?) AND r.status='completed' AND a.payload_pruned_at IS NULL
		AND r.session_ref=(SELECT session_ref FROM requests WHERE id=?)`, id, previous, id)
	if err != nil {
		return CacheComparison{}, err
	}
	defer rows.Close()
	var source string
	var systems, tools []any
	for rows.Next() {
		var body []byte
		var name, encoding string
		if err := rows.Scan(&name, &body, &encoding); err != nil {
			return CacheComparison{}, err
		}
		if source != "" && source != name {
			return CacheComparison{}, nil
		}
		source = name
		raw, err := decodePayload(body, encoding)
		if err != nil {
			return CacheComparison{}, err
		}
		instructions, declarations, err := cacheInputs(source, raw)
		if err != nil {
			return CacheComparison{}, fmt.Errorf("read cache inputs: %w", err)
		}
		systems = append(systems, instructions)
		tools = append(tools, declarations)
	}
	if err := rows.Err(); err != nil {
		return CacheComparison{}, err
	}
	if len(systems) != 2 {
		return CacheComparison{}, nil
	}
	return CacheComparison{Available: true, SystemChanged: !reflect.DeepEqual(systems[0], systems[1]), ToolsChanged: !reflect.DeepEqual(tools[0], tools[1])}, nil
}

func cacheInputs(source string, body []byte) (any, any, error) {
	var payload map[string]any
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	if err := decoder.Decode(&payload); err != nil {
		return nil, nil, err
	}
	switch source {
	case protocol.Messages:
		return payload["system"], payload["tools"], nil
	case protocol.Antigravity:
		request, ok := payload["request"].(map[string]any)
		if !ok {
			return nil, nil, fmt.Errorf("missing Antigravity request")
		}
		return request["systemInstruction"], request["tools"], nil
	case protocol.Chat, protocol.Responses:
		messages, _ := payload["messages"].([]any)
		var instructions []any
		if source == protocol.Responses {
			instructions = append(instructions, payload["instructions"])
			messages, _ = payload["input"].([]any)
		}
		for _, value := range messages {
			message, _ := value.(map[string]any)
			if role := message["role"]; role == "system" || role == "developer" {
				instructions = append(instructions, message)
			}
		}
		return instructions, payload["tools"], nil
	default:
		return nil, nil, fmt.Errorf("unknown upstream protocol %q", source)
	}
}
