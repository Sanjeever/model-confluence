package gateway

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Sanjeever/model-confluence/internal/httpx"
	"github.com/Sanjeever/model-confluence/internal/protocol"
	"github.com/Sanjeever/model-confluence/internal/store"
)

func TestResponsesSpecialToolTurn(t *testing.T) {
	for _, target := range []string{protocol.Chat, protocol.Messages} {
		for _, stream := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/stream=%t", target, stream), func(t *testing.T) {
				upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					body, err := io.ReadAll(r.Body)
					if err != nil {
						t.Error(err)
						return
					}
					req, err := protocol.DecodeRequest(body, target)
					if err != nil {
						t.Error(err)
						return
					}
					if len(req.Messages) > 1 {
						var ids []string
						for _, msg := range req.Messages[2:] {
							for _, block := range msg.Blocks {
								if block.ToolResult != nil {
									ids = append(ids, block.ToolResult.CallID)
								}
							}
						}
						blocks := req.Messages[1].Blocks
						if len(blocks) != 4 || blocks[0].Text != "note" || blocks[1].ToolCall == nil || blocks[1].ToolCall.ID != "c" || blocks[3].ToolCall == nil || blocks[3].ToolCall.Name != "apply_patch" || strings.Join(ids, ",") != "c,s,p" {
							t.Errorf("history: %s", body)
						}
						out, err := protocol.EncodeResponse(protocol.Response{Model: "real", Blocks: []protocol.Block{{Type: "text", Text: "ok"}}}, target)
						if err != nil {
							t.Error(err)
						}
						w.Write(out)
						return
					}
					if len(req.Tools) != 3 {
						t.Errorf("tools: %s", body)
					}
					calls := []*protocol.ToolCall{
						{ID: "c", Name: "write_text", Arguments: json.RawMessage(`{"input":"abc\nxyz"}`)},
						{ID: "s", Name: "shell", Arguments: json.RawMessage(`{"commands":["echo ok"]}`)},
						{ID: "p", Name: "apply_patch", Arguments: json.RawMessage(`{"type":"delete_file","path":"test"}`)},
					}
					if !stream {
						out := protocol.Response{Model: "real", StopReason: "tool_use", Blocks: []protocol.Block{{Type: "reasoning", Text: "note"}}}
						for _, call := range calls {
							out.Blocks = append(out.Blocks, protocol.Block{Type: "tool_call", ToolCall: call})
						}
						payload, err := protocol.EncodeResponse(out, target)
						if err != nil {
							t.Error(err)
						}
						w.Write(payload)
						return
					}
					w.Header().Set("Content-Type", "text/event-stream")
					if target == protocol.Chat {
						fmt.Fprint(w, "data: "+`{"choices":[{"delta":{"reasoning_content":"note"}}]}`+"\n\n")
						for i, c := range calls {
							fmt.Fprintf(w, "data: "+`{"choices":[{"delta":{"tool_calls":[{"index":%d,"id":%q,"function":{"name":%q,"arguments":%q}}]}}]}`+"\n\n", i, c.ID, c.Name, string(c.Arguments[:14]))
						}
						for i, c := range calls {
							fmt.Fprintf(w, "data: "+`{"choices":[{"delta":{"tool_calls":[{"index":%d,"function":{"arguments":%q}}]}}]}`+"\n\n", i, string(c.Arguments[14:]))
						}
						fmt.Fprint(w, "data: "+`{"choices":[{"delta":{},"finish_reason":"tool_calls"}]}`+"\n\ndata: [DONE]\n\n")
					} else {
						fmt.Fprint(w, "data: "+`{"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":"note"}}`+"\n\ndata: "+`{"type":"content_block_stop","index":0}`+"\n\n")
						for i, c := range calls {
							fmt.Fprintf(w, "data: "+`{"type":"content_block_start","index":%d,"content_block":{"type":"tool_use","name":%q,"id":%q,"input":%s}}`+"\n\ndata: "+`{"type":"content_block_stop","index":%d}`+"\n\n", i+1, c.Name, c.ID, c.Arguments, i+1)
						}
						fmt.Fprint(w, "data: "+`{"type":"message_stop"}`+"\n\n")
					}
				}))
				defer upstream.Close()
				db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
				if err != nil {
					t.Fatal(err)
				}
				defer db.Close()
				p, err := db.CreateProvider(store.CreateProviderInput{Name: "demo", AuthType: "bearer", Endpoints: map[string]string{target: upstream.URL}, Keys: []store.CreateUpstreamKeyInput{{Secret: "test"}}})
				if err != nil {
					t.Fatal(err)
				}
				_, err = db.CreateVirtualModel(store.CreateVirtualModelInput{Name: "virtual", Candidates: []store.CreateCandidateInput{{ProviderID: p.ID, UpstreamModel: "real", DefaultMaxOutputTokens: 256, MaxOutputTokens: 512, Protocols: []store.CandidateProtocol{{Protocol: target, SupportsStream: true, SupportsTools: true, SupportsParallelTools: true}}}}})
				if err != nil {
					t.Fatal(err)
				}
				resolver, err := httpx.NewClientIPResolver(nil)
				if err != nil {
					t.Fatal(err)
				}
				h := Handler{store: db, client: upstream.Client(), clientIP: resolver, maxBody: 1 << 20}
				send := func(input string, sse bool) []byte {
					body := fmt.Sprintf(`{"model":"virtual","input":%s,"stream":%t,"tools":[{"type":"custom","name":"write_text"},{"type":"shell"},{"type":"apply_patch"}]}`, input, sse)
					w := httptest.NewRecorder()
					r := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(body))
					h.generateAuthorized(w, r, protocol.Responses, nil, "test")
					if w.Code != 200 {
						t.Fatalf("%d %s", w.Code, w.Body.String())
					}
					return w.Body.Bytes()
				}
				raw := send(`"hi"`, stream)
				if stream {
					summary := protocol.SummarizeStream(raw, protocol.Responses)
					if summary.ParseStatus != "ok" || !summary.Completed || len(summary.Blocks) != 4 || !bytes.Contains(raw, []byte("response.custom_tool_call_input.delta")) || !bytes.Contains(raw, []byte("response.shell_call_command.done")) || bytes.Contains(raw, []byte("response.function_call_arguments")) {
						t.Fatalf("%+v %s", summary, raw)
					}
					reader := bufio.NewReader(bytes.NewReader(raw))
					for {
						event, err := protocol.ReadSSEEvent(reader)
						if err != nil {
							t.Fatal(err)
						}
						if event.Name == "response.completed" {
							var done struct{ Response json.RawMessage }
							if err := json.Unmarshal(event.Data, &done); err != nil {
								t.Fatal(err)
							}
							raw = done.Response
							break
						}
					}
				}
				var out struct{ Output []json.RawMessage }
				if json.Unmarshal(raw, &out) != nil || len(out.Output) != 4 {
					t.Fatalf("%s", raw)
				}
				for i, kind := range []string{"reasoning", "custom_tool_call", "shell_call", "apply_patch_call"} {
					var item struct{ Type string }
					if json.Unmarshal(out.Output[i], &item) != nil || item.Type != kind {
						t.Fatalf("%s", raw)
					}
				}
				history := `[{"role":"user","content":"hi"}`
				for _, item := range out.Output {
					history += "," + string(item)
				}
				history += `,{"type":"custom_tool_call_output","call_id":"c","output":"done"},{"type":"shell_call_output","call_id":"s","output":[{"stdout":"ok","stderr":"","outcome":{"type":"exit","exit_code":0}}]},{"type":"apply_patch_call_output","call_id":"p","status":"completed"}]`
				if next := send(history, false); !bytes.Contains(next, []byte(`"text":"ok"`)) {
					t.Fatalf("%s", next)
				}
			})
		}
	}
}
