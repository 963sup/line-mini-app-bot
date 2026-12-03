package membershiphttp

import (
	"context"
	"github.com/963sup/line-mini-app-bot/internal/business/internal/adapter/governancehttp"
	membershipdomain "github.com/963sup/line-mini-app-bot/internal/business/membership/internal/domain"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
	"net/http"
)

func (h Handler) CreateRepositoryInvitation(w http.ResponseWriter, r *http.Request, repositoryId string, params publicapi.CreateRepositoryInvitationParams) {
	w.Header().Set("Cache-Control", "no-store")
	h.serve(w, r, h.Service != nil, func(ctx context.Context, actor string) (any, error) {
		var input publicapi.RepositoryInvitationTarget
		if err := governancehttp.Decode(r, w, &input); err != nil || !validInvitationRequest(params.IdempotencyKey) {
			return nil, membershipdomain.ErrInvalidQualification
		}
		code, err := h.Service.InviteRepository(ctx, actor, "http-"+params.IdempotencyKey, repositoryId, input.Handle, string(input.Role))
		return publicapi.InvitationSecret{Code: code}, err
	})
}
