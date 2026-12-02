package application

import (
	"context"

	objectdto "github.com/963sup/line-mini-app-bot/internal/business/object/internal/application/dto"
	objectport "github.com/963sup/line-mini-app-bot/internal/business/object/internal/application/port"
	"github.com/963sup/line-mini-app-bot/internal/business/object/internal/application/query"
)

type (
	DraftPreparation = objectport.DraftPreparation
	TemplatePreparer = objectport.TemplatePreparer
	TemplateDraft    = objectdto.TemplateDraft
)

func (s *Service) PrepareTemplateDraft(ctx context.Context, actor string, in DraftPreparation) (TemplateDraft, error) {
	var preparer objectport.TemplatePreparer
	if s != nil {
		preparer = s.TemplatePreparer
	}
	return query.PrepareTemplateDraft(ctx, preparer, actor, in)
}
