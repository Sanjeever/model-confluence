package gateway

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Sanjeever/model-confluence/internal/protocol"
)

func TestCompatibilityFailureRetainsCodeAndMessage(t *testing.T) {
	h := &Handler{}
	result := h.CheckCompatibility(context.Background(), "virtual", CompatibilityInput{Protocol: protocol.Chat, Scenario: "invalid"})
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var history CompatibilityResult
	if err := json.Unmarshal(data, &history); err != nil {
		t.Fatal(err)
	}
	if history.Passed || history.Code != "bad_check_scenario" || history.Message != "无效测试场景" || len(history.RequestIDs) != 0 {
		t.Fatalf("unexpected validation result: %+v", history)
	}
}
