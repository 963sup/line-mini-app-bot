package document

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	documentapp "github.com/963sup/line-mini-app-bot/internal/business/object/internal/application/document"
	"github.com/963sup/line-mini-app-bot/internal/platform/authentication"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

type failedExtraction struct{ err error }

func (f failedExtraction) ExtractText(context.Context, documentapp.Document) (string, error) {
	return "", f.err
}

type documentActor string

func (a documentActor) Authenticate(w http.ResponseWriter, _ *http.Request) (string, string, bool) {
	if a == "" {
		w.WriteHeader(http.StatusUnauthorized)
		return "", "", false
	}
	return string(a), "", true
}

type captureExtraction func(context.Context, documentapp.Document) (string, error)

func (f captureExtraction) ExtractText(ctx context.Context, doc documentapp.Document) (string, error) {
	return f(ctx, doc)
}

func TestPDFExtractionAuthorizesAndProcessesOnlyCurrentUpload(t *testing.T) {
	var actors []string
	extract := &documentapp.DocumentTextService{Extractor: captureExtraction(func(ctx context.Context, doc documentapp.Document) (string, error) {
		actors = append(actors, authentication.UserID(ctx))
		if doc.Filename != "sample.pdf" {
			t.Fatalf("incorrect document: %s", doc.Filename)
		}
		return string(doc.Data), nil
	})}
	call := func(actor documentActor, body, origin string, want int, text string) {
		t.Helper()
		mux := http.NewServeMux()
		Register(mux, extract, actor)
		r := httptest.NewRequest(http.MethodPost, "https://miniapp.example/api/v1/tools/poppler/extractions", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		var output publicapi.PopplerText
		if w.Code != want || text != "" && (json.Unmarshal(w.Body.Bytes(), &output) != nil || output.Text != text || w.Header().Get("Cache-Control") != "no-store") {
			t.Fatalf("as %s: status %d, response %s", actor, w.Code, w.Body)
		}
	}
	const first = `{"filename":"sample.pdf","data":"JVBERi1maXJzdA=="}`
	const second = `{"filename":"sample.pdf","data":"JVBERi1zZWNvbmQ="}`
	call("", first, "", http.StatusUnauthorized, "")
	call("a", first, "https://foreign.example", http.StatusForbidden, "")
	call("a", `{"filename":"sample.pdf","data":""}`, "", http.StatusBadRequest, "")
	call("a", first, "https://miniapp.example", http.StatusOK, "%PDF-first")
	call("b", second, "https://miniapp.example", http.StatusOK, "%PDF-second")
	call("", first, "", http.StatusUnauthorized, "")
	if len(actors) != 2 || actors[0] != "a" || actors[1] != "b" {
		t.Fatalf("denied actor reached extractor or wrong actor attribution: %v", actors)
	}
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
