package admin

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestQueryErrorIncludesCodeAndOriginalMessage(t *testing.T) {
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/?page_size=-1", nil)
	if _, ok := positiveQuery(w, r, "page_size", 10, 100); ok || w.Code != 400 {
		t.Fatalf("expected rejected page size, got %d", w.Code)
	}
	var body struct {
		Code    string            `json:"error_code"`
		Message string            `json:"error"`
		Params  map[string]string `json:"error_params"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Code != "invalid_parameter" || body.Message != "page_size 参数无效" || body.Params["name"] != "page_size" {
		t.Fatalf("unexpected error response: %+v", body)
	}
}
