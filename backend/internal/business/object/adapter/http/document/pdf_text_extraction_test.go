package document

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	documentapp "github.com/963sup/line-mini-app-bot/internal/business/object/application/document"
	"github.com/963sup/line-mini-app-bot/internal/platform/authentication"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

type failedExtraction struct{ err error }

func (f failedExtraction) ExtractText(context.Context, documentapp.Document) (string, error) {
	return "", f.err
}

func TestExtractionErrorResponses(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
		code   string
	}{
		{errors.Join(documentapp.ErrProvider, documentapp.ErrExtractorUnavailable), 503, "tool_unavailable"},
		{errors.Join(documentapp.ErrInvalidDocument, documentapp.ErrTextLimit), 422, "output_limit"},
		{errors.Join(documentapp.ErrInvalidDocument, documentapp.ErrDocumentPermission), 422, "pdf_permission"},
		{errors.Join(documentapp.ErrProvider, documentapp.ErrTextOutput), 500, "output_failed"},
		{errors.Join(documentapp.ErrProvider, documentapp.ErrTextEncoding), 500, "invalid_encoding"},
	} {
		t.Run(tc.code, func(t *testing.T) {
			h := Handler{Service: &documentapp.DocumentTextService{Extractor: failedExtraction{tc.err}}}
			req := httptest.NewRequest("POST", "/", strings.NewReader(`{"filename":"sample.pdf","data":"JVBERi0="}`))
			req = req.WithContext(authentication.WithPrincipal(req.Context(), authentication.Principal{ID: "actor"}))
			w := httptest.NewRecorder()
			h.ExtractPopplerText(w, req, publicapi.ExtractPopplerTextParams{})
			var result struct{ Error struct{ Code string } }
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || w.Code != tc.status || result.Error.Code != tc.code {
				t.Fatalf("response %d %s", w.Code, w.Body.String())
			}
		})
	}
}
