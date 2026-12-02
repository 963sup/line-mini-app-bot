package openai

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	documentapp "github.com/963sup/line-mini-app-bot/internal/business/object/internal/application/document"
	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
)

func TestFileResponseContract(t *testing.T) {
	for _, tc := range []struct {
		name, status, kind, value string
		filename, media           string
		want                      error
		count                     int
	}{
		{"candidate", "completed", "output_text", `{"candidates":[{"categoryPath":["電氣"],"name":"電纜","quantity":"2.50","unit":"M","location":"1F","quote":"電纜 2.50 M"}]}`, "工項.txt", "text/plain", nil, 1},
		{"empty", "completed", "output_text", `{"candidates":[]}`, "工項.pptx", "application/vnd.openxmlformats-officedocument.presentationml.presentation", nil, 0},
		{"refused", "completed", "refusal", "refused", "工項.xls", "application/vnd.ms-excel", documentapp.ErrRefused, 0},
		{"truncated", "incomplete", "output_text", "{", "工項.html", "text/html", documentapp.ErrIncomplete, 0},
		{"invalid", "completed", "output_text", "{}", "工項.unknown-format", "application/octet-stream", documentapp.ErrInvalidOutput, 0},
		{"invalid later row", "completed", "output_text", `{"candidates":[{"name":"電纜","quote":"source"},{"name":"","quote":"invalid"}]}`, "工項.txt", "text/plain", documentapp.ErrInvalidOutput, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body struct {
					Input []struct {
						Content []struct {
							Type, Filename string
							FileData       string `json:"file_data"`
						}
					}
					Text struct {
						Format struct {
							Type   string
							Strict bool
							Schema map[string]any
						}
					}
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
					return
				}
				if r.Method != "POST" || r.URL.Path != "/responses" || len(body.Input) != 1 || len(body.Input[0].Content) != 1 {
					t.Error("unexpected file request")
					return
				}
				file := body.Input[0].Content[0]
				if file.Type != "input_file" || file.Filename != tc.filename || file.FileData != "data:"+tc.media+";base64,YWJj" || body.Text.Format.Type != "json_schema" || !body.Text.Format.Strict || body.Text.Format.Schema["additionalProperties"] != false {
					t.Error("unexpected file or output format")
				}
				part := map[string]string{"type": tc.kind, "text": tc.value}
				if tc.kind == "refusal" {
					part = map[string]string{"type": "refusal", "refusal": tc.value}
				}
				w.Header().Set("Content-Type", "application/json")
				err := json.NewEncoder(w).Encode(map[string]any{"id": "resp_test", "status": tc.status, "output": []any{map[string]any{"type": "message", "role": "assistant", "content": []any{part}}}})
				if err != nil {
					t.Error(err)
				}
			}))
			defer server.Close()
			client := openai.NewClient(option.WithAPIKey("test"), option.WithBaseURL(server.URL), option.WithMaxRetries(0))
			extractor := Extractor{Responses: client.Responses, Model: "test"}
			result, err := extractor.ExtractCandidates(t.Context(), documentapp.Document{Filename: tc.filename, Data: []byte("abc")})
			if !errors.Is(err, tc.want) || len(result.Candidates) != tc.count || !json.Valid(result.RawResponse) {
				t.Fatalf("candidates=%v error=%v", result.Candidates, err)
			}
			if tc.count == 1 {
				c := result.Candidates[0]
				if len(c.CategoryPath) != 1 || c.CategoryPath[0] != "電氣" || c.Name != "電纜" || c.Quantity == nil || *c.Quantity != "2.50" || c.Unit == nil || *c.Unit != "M" || c.Location == nil || *c.Location != "1F" || c.Quote != "電纜 2.50 M" {
					t.Fatalf("provider fields lost: %+v", c)
				}
			}
		})
	}
}
