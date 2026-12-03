package summaryhttp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSummaryWorkerRequiresAuthentication(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/internal/summary", strings.NewReader(`{"group":"g","id":"job"}`))
	w := httptest.NewRecorder()
	SummaryWorker(nil, nil)(w, r)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d", w.Code)
	}
}

type workerCheck func(context.Context, string) error

func (f workerCheck) Verify(ctx context.Context, token string) error { return f(ctx, token) }

func TestWorkerAuthenticatesBeforeParsingJob(t *testing.T) {
	for _, tc := range []struct {
		name          string
		headers       []string
		calls, status int
	}{
		{"ambiguous", []string{"Bearer approved", "Bearer rejected"}, 0, 401},
		{"verifier rejection", []string{"Bearer rejected"}, 1, 401},
		{"verified malformed job", []string{"Bearer approved"}, 1, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			verify := workerCheck(func(_ context.Context, token string) error {
				calls++
				if token != "approved" {
					return errors.New("rejected")
				}
				return nil
			})
			r := httptest.NewRequest(http.MethodPost, "/internal/summary", strings.NewReader("{}"))
			for _, v := range tc.headers {
				r.Header.Add("Authorization", v)
			}
			w := httptest.NewRecorder()
			SummaryWorker(nil, verify)(w, r)
			if w.Code != tc.status || calls != tc.calls {
				t.Fatalf("status=%d calls=%d", w.Code, calls)
			}
		})
	}
}

func TestSummaryWorkerRejectsNoncanonicalJobs(t *testing.T) {
	const group = `"C0123456789abcdef0123456789abcdef"`
	id := `"` + strings.Repeat("b", 64) + `"`
	valid := `{"group":` + group + `,"id":` + id + `}`
	for name, body := range map[string]string{
		"uppercase group":      `{"GROUP":` + group + `,"id":` + id + `}`,
		"mixed-case id":        `{"group":` + group + `,"Id":` + id + `}`,
		"duplicate group":      `{"group":` + group + `,"group":` + group + `,"id":` + id + `}`,
		"escaped duplicate id": `{"group":` + group + `,"id":` + id + `,"\u0069d":` + id + `}`,
		"extra field":          strings.TrimSuffix(valid, "}") + `,"extra":null}`,
		"null group":           `{"group":null,"id":` + id + `}`,
		"null id":              `{"group":` + group + `,"id":null}`,
		"missing group":        `{"id":` + id + `}`,
		"missing id":           `{"group":` + group + `}`,
		"null document":        "null",
		"trailing object":      valid + "{}",
		"over size":            valid + strings.Repeat(" ", 2049-len(valid)),
	} {
		t.Run(name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/internal/summary", strings.NewReader(body))
			r.Header.Set("Authorization", "Bearer worker")
			w := httptest.NewRecorder()
			SummaryWorker(nil, workerCheck(func(context.Context, string) error { return nil }))(w, r)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("status=%d", w.Code)
			}
		})
	}
	ordered := `{"id":` + id + `,"group":` + group + `}`
	job, ok := decodeSummaryJob(strings.NewReader(ordered + strings.Repeat(" ", 2048-len(ordered))))
	if !ok || job.Id != strings.Trim(id, `"`) || job.Group != strings.Trim(group, `"`) {
		t.Fatalf("reordered canonical job: %v, %t", job, ok)
	}
}
