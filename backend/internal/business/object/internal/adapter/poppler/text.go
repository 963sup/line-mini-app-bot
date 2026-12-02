// Package poppler implements PDF text extraction using the runtime's pdftotext.
package poppler

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os/exec"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	documentapp "github.com/963sup/line-mini-app-bot/internal/business/object/internal/application/document"
)

const maxTextBytes = 8 << 20

// Extraction errors can be inspected with errors.Is without exposing PDF content.
var (
	ErrOpenPDF    = errors.New("pdftotext cannot open PDF")
	ErrConversion = errors.New("pdftotext conversion failed")
)

type Extractor struct{}

var _ documentapp.DocumentTextExtractor = (*Extractor)(nil)

// cappedOutput bounds memory even for PDFs whose text expands far beyond input.
type cappedOutput struct {
	bytes.Buffer
	exceeded bool
}

func (w *cappedOutput) Write(p []byte) (int, error) {
	if len(p) > maxTextBytes-w.Len() {
		w.exceeded = true
		return 0, io.ErrShortBuffer
	}
	return w.Buffer.Write(p)
}

func (*Extractor) ExtractText(ctx context.Context, doc documentapp.Document) (string, error) {
	if len(doc.Data) == 0 || len(doc.Data) > 8<<20 || !bytes.HasPrefix(doc.Data, []byte("%PDF-")) {
		return "", documentapp.ErrInvalidDocument
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	// stdin/stdout avoid temporary files and untrusted filenames in arguments.
	cmd := exec.CommandContext(ctx, "pdftotext", "-layout", "-enc", "UTF-8", "-eol", "unix", "-", "-")
	cmd.Stdin = bytes.NewReader(doc.Data)
	var output cappedOutput
	cmd.Stdout = &output
	err := cmd.Run()
	if ctx.Err() != nil {
		return "", errors.Join(documentapp.ErrProvider, ctx.Err())
	}
	// Check the writer separately: process exit errors may mask a copy failure.
	if output.exceeded {
		return "", errors.Join(documentapp.ErrInvalidDocument, documentapp.ErrTextLimit)
	}
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return "", errors.Join(documentapp.ErrProvider, documentapp.ErrExtractorUnavailable)
		}
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			switch exit.ExitCode() {
			case 1:
				return "", errors.Join(documentapp.ErrInvalidDocument, ErrOpenPDF)
			case 2:
				return "", errors.Join(documentapp.ErrProvider, documentapp.ErrTextOutput)
			case 3:
				return "", errors.Join(documentapp.ErrInvalidDocument, documentapp.ErrDocumentPermission)
			}
		}
		return "", errors.Join(documentapp.ErrProvider, ErrConversion)
	}
	if !utf8.Valid(output.Bytes()) {
		return "", errors.Join(documentapp.ErrProvider, documentapp.ErrTextEncoding)
	}
	return cleanText(output.String()), nil
}

// cleanText preserves layout and page boundaries; it does not normalize Unicode
// or collapse whitespace. C0/C1 controls other than LF, TAB and FF are removed.
func cleanText(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' && r != '\f' {
			return -1
		}
		return r
	}, text)
}
