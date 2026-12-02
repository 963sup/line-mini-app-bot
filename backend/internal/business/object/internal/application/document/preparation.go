package document

import (
	"bytes"
	"context"
	"errors"

	objectdto "github.com/963sup/line-mini-app-bot/internal/business/object/internal/application/dto"
	objectport "github.com/963sup/line-mini-app-bot/internal/business/object/internal/application/port"
)

type Procedures interface {
	SuggestProcedures(context.Context, string, string) ([]Candidate, error)
}

type Preparation struct {
	Extract    CandidateExtractor
	Text       DocumentTextExtractor
	Procedures Procedures
}

var (
	_ objectport.CandidatePreparer = (*Preparation)(nil)
	_ objectport.TemplatePreparer  = (*Preparation)(nil)
)

func (b *Preparation) PrepareCandidates(ctx context.Context, actor, repository string, doc objectdto.Document) (objectdto.CandidateResult, error) {
	if actor == "" || repository == "" {
		return objectdto.CandidateResult{}, objectport.ErrPreparationInvalidDocument
	}
	return b.extract(ctx, doc)
}

func (b *Preparation) extract(ctx context.Context, doc objectdto.Document) (objectdto.CandidateResult, error) {
	if b == nil || b.Extract == nil {
		return objectdto.CandidateResult{}, objectport.ErrPreparationProvider
	}
	input := Document{Filename: doc.Filename, Data: doc.Data}
	var readText func(context.Context) (string, error)
	if b.Text != nil && bytes.HasPrefix(input.Data, []byte("%PDF-")) {
		readText = func(ctx context.Context) (string, error) { return b.Text.ExtractText(ctx, input) }
	}
	result, err := recognizeDocumentObjects(ctx, b.Extract, input, readText)
	return objectdto.CandidateResult{RawResponse: result.RawResponse, Candidates: mapCandidates(result.Candidates)}, preparationError(err)
}

func (b *Preparation) PrepareTemplate(ctx context.Context, actor string, in objectport.DraftPreparation) ([]objectdto.Candidate, error) {
	if in.Source == "procedure" {
		if b == nil || b.Procedures == nil {
			return nil, objectport.ErrPreparationProvider
		}
		if actor == "" {
			return nil, objectport.ErrPreparationInvalidDocument
		}
		result, err := b.Procedures.SuggestProcedures(ctx, in.Name, in.Conditions)
		if err != nil {
			return nil, preparationError(err)
		}
		return mapCandidates(result), nil
	}
	if actor == "" {
		return nil, objectport.ErrPreparationInvalidDocument
	}
	result, err := b.extract(ctx, objectdto.Document{Filename: in.Filename, Data: in.Data})
	return result.Candidates, err
}

func mapCandidates(items []Candidate) []objectdto.Candidate {
	result := make([]objectdto.Candidate, len(items))
	for i, candidate := range items {
		result[i] = objectdto.Candidate(candidate)
	}
	return result
}

func preparationError(err error) error {
	switch {
	case errors.Is(err, ErrInvalidDocument):
		return objectport.ErrPreparationInvalidDocument
	case errors.Is(err, ErrIncomplete):
		return objectport.ErrPreparationIncomplete
	case errors.Is(err, ErrRefused):
		return objectport.ErrPreparationRefused
	case errors.Is(err, ErrInvalidOutput):
		return objectport.ErrPreparationInvalidOutput
	case errors.Is(err, ErrProvider):
		return objectport.ErrPreparationProvider
	default:
		return err
	}
}
