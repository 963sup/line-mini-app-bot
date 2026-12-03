package summaryhttp

import (
	summaryapp "github.com/963sup/line-mini-app-bot/internal/business/summary/internal/application/summarization"
	"github.com/963sup/line-mini-app-bot/internal/platform/line/lineid"
)

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/worker"
)

var requestIDPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

type WorkerVerifier interface {
	Verify(context.Context, string) error
}

func SummaryWorker(service *summaryapp.Service, verifier WorkerVerifier) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 80*time.Second)
		defer cancel()
		parts := strings.Fields(r.Header.Get("Authorization"))
		if len(r.Header.Values("Authorization")) != 1 || len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if verifier == nil || verifier.Verify(ctx, parts[1]) != nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		input, ok := decodeSummaryJob(http.MaxBytesReader(w, r.Body, 2048))
		if !ok {
			http.Error(w, "invalid job", http.StatusBadRequest)
			return
		}
		if e := service.Run(ctx, input.Group, input.Id); e != nil {
			http.Error(w, "summary temporarily unavailable", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// Decode member names explicitly because encoding/json matches struct fields without regard to case.
func decodeSummaryJob(r io.Reader) (workerapi.SummaryJob, bool) {
	var job workerapi.SummaryJob
	dec := json.NewDecoder(r)
	if token, err := dec.Token(); err != nil || token != json.Delim('{') {
		return job, false
	}
	for dec.More() {
		name, err := dec.Token()
		if err != nil {
			return job, false
		}
		value, err := dec.Token()
		if err != nil {
			return job, false
		}
		s, ok := value.(string)
		if !ok {
			return job, false
		}
		switch name {
		case "group":
			if job.Group != "" || !lineid.ValidGroup(s) {
				return job, false
			}
			job.Group = s
		case "id":
			if job.Id != "" || !requestIDPattern.MatchString(s) {
				return job, false
			}
			job.Id = s
		default:
			return job, false
		}
	}
	if token, err := dec.Token(); err != nil || token != json.Delim('}') {
		return job, false
	}
	_, err := dec.Token()
	return job, err == io.EOF && job.Group != "" && job.Id != ""
}
