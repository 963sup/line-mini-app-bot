package audit

import (
	"errors"
	"time"
)

var ErrExportPolicy = errors.New("approved export policy required")
var ErrExportConflict = errors.New("export scope conflict")

type Export struct {
	ID                   string
	Watermark, ExpiresAt time.Time
	Count                int
}

type ExportResult struct {
	Export Export
	Events []Event
}
