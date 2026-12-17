package gateway

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

func applyOpenCodeHeaders(header http.Header, body []byte, accessKeyID *int64, requestID string) {
	header.Set("User-Agent", "model-confluence")
	for _, name := range []string{"X-OpenCode-Session", "X-Session-ID", "Session_id", "X-Claude-Code-Session-Id"} {
		if id := strings.TrimSpace(header.Get(name)); id != "" {
			header.Set("X-OpenCode-Session", id)
			return
		}
	}
	var payload struct {
		Messages []json.RawMessage
		Input    json.RawMessage
	}
	_ = json.Unmarshal(body, &payload)
	items := payload.Messages
	var seed json.RawMessage
	if len(payload.Input) > 0 && payload.Input[0] == '"' {
		seed = payload.Input
	} else if len(payload.Input) > 0 {
		_ = json.Unmarshal(payload.Input, &items)
	}
	for _, item := range items {
		var message struct {
			Role    string
			Content json.RawMessage
		}
		if json.Unmarshal(item, &message) == nil && message.Role == "user" {
			seed = message.Content
			break
		}
	}
	id := requestID
	if len(seed) > 0 {
		var scope int64
		if accessKeyID != nil {
			scope = *accessKeyID
		}
		id = fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "%d:%s", scope, seed)))
	}
	header.Set("X-OpenCode-Session", id)
}
