package httptransport

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
)

// ReadJSON accepts one JSON value and rejects unknown fields.
func ReadJSON(w http.ResponseWriter, r *http.Request, target any, invalidMessage string) bool {
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(target) != nil || d.Decode(new(any)) != io.EOF {
		WriteRequestError(w, http.StatusBadRequest, "invalid_input", invalidMessage, false)
		return false
	}
	return true
}

type guardedJSON struct {
	http.ResponseWriter
	verify func() bool
}

// GuardJSON checks a successful response after serialization and immediately before writing headers.
func GuardJSON(w http.ResponseWriter, verify func() bool) http.ResponseWriter {
	return &guardedJSON{w, verify}
}

func WriteJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if guarded, ok := w.(*guardedJSON); ok && status >= 200 && status < 300 {
		data, err := json.Marshal(value)
		if err != nil {
			WriteAPIError(guarded.ResponseWriter, 500, "internal_error", "回應無法輸出。")
			return
		}
		if !guarded.verify() {
			return
		}
		w.WriteHeader(status)
		_, _ = w.Write(append(data, '\n'))
		return
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func WriteAPIError(w http.ResponseWriter, status int, code, message string) {
	writeError(w, status, code, message, nil)
}

// WriteRequestError adds recovery guidance for this attempt only.
func WriteRequestError(w http.ResponseWriter, status int, code, message string, retrySameRequest bool) {
	writeError(w, status, code, message, &retrySameRequest)
}

// A failed delivery check after a successful creation must preserve the client's retry key.
type committedCreationResponse struct{ http.ResponseWriter }

func writeError(w http.ResponseWriter, status int, code, message string, retrySameRequest *bool) {
	if _, committed := w.(committedCreationResponse); committed {
		retry := true
		retrySameRequest = &retry
	}
	type detail struct {
		RetrySameRequest *bool  `json:"retrySameRequest,omitempty"`
		Code             string `json:"code"`
		Message          string `json:"message"`
	}
	WriteJSON(w, status, struct {
		Error detail `json:"error"`
	}{Error: detail{Code: code, Message: message, RetrySameRequest: retrySameRequest}})
}

// WriteServiceError exposes the service message when running the local dev task.
func WriteServiceError(w http.ResponseWriter, status int, code, message string, err error) {
	logServiceError(w, status, code, err)
	if os.Getenv("DEV_ERROR_DETAILS") == "1" {
		message = err.Error()
	}
	WriteAPIError(w, status, code, message)
}

func WriteResourceError(w http.ResponseWriter, status int, code, message string, err error, retrySameRequest bool) {
	logServiceError(w, status, code, err)
	if os.Getenv("DEV_ERROR_DETAILS") == "1" {
		message = err.Error()
	}
	var committed interface{ WriteCommitted() }
	WriteRequestError(w, status, code, message, retrySameRequest || errors.As(err, &committed))
}

// Log only server failures and allowlisted metadata. Error messages may contain
// credentials, request bodies or personal data, including in wrapped errors.
func logServiceError(w http.ResponseWriter, status int, code string, err error) {
	if status < http.StatusInternalServerError {
		return
	}
	var types []string
	for current, depth := err, 0; current != nil && depth < 8; current, depth = errors.Unwrap(current), depth+1 {
		types = append(types, fmt.Sprintf("%T", current))
	}
	slog.Error("HTTP service failure", "request_id", w.Header().Get("X-Request-ID"),
		"trace_id", w.Header().Get("X-Trace-ID"), "status", status, "code", code, "error_types", types)
}

func ValidateUniqueQuery(w http.ResponseWriter, r *http.Request) bool {
	for _, values := range r.URL.Query() {
		if len(values) > 1 {
			WriteAPIError(w, http.StatusBadRequest, "invalid_input", "請勿重複查詢參數。")
			return false
		}
	}
	return true
}
