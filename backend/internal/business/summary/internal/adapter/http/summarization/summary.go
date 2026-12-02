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
		var input workerapi.SummaryJob
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
		decoder.DisallowUnknownFields()
		if e := decoder.Decode(&input); e != nil || !lineid.ValidGroup(input.Group) || !requestIDPattern.MatchString(input.Id) {
			http.Error(w, "invalid job", http.StatusBadRequest)
			return
		}
		if decoder.Decode(new(any)) != io.EOF {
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
