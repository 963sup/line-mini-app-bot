package membershiphttp

import (
	"context"
	"encoding/base64"
	"net/http"

	"github.com/963sup/line-mini-app-bot/internal/business/internal/adapter/governancehttp"
	membershipapp "github.com/963sup/line-mini-app-bot/internal/business/membership/internal/application"
	membershipdomain "github.com/963sup/line-mini-app-bot/internal/business/membership/internal/domain"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
	"github.com/google/uuid"
)

func (h Handler) ListOrganizationInvitations(w http.ResponseWriter, r *http.Request, organizationID string) {
	w.Header().Set("Cache-Control", "no-store")
	h.serve(w, r, h.Service != nil, func(ctx context.Context, actor string) (any, error) {
		items, err := h.Service.ListInvitations(ctx, actor, organizationID)
		if err != nil {
			return nil, err
		}
		out := publicapi.PendingInvitations{Invitations: make([]publicapi.PendingInvitation, 0, len(items))}
		for _, i := range items {
			out.Invitations = append(out.Invitations, publicapi.PendingInvitation{Id: i.ID, Target: i.Target, ExpiresAt: i.ExpiresAt})
		}
		return out, nil
	})
}
func (h Handler) CreateOrganizationInvitation(w http.ResponseWriter, r *http.Request, organizationID string, params publicapi.CreateOrganizationInvitationParams) {
	w.Header().Set("Cache-Control", "no-store")
	h.serve(w, r, h.Service != nil, func(ctx context.Context, actor string) (any, error) {
		var input publicapi.InvitationHandle
		if err := governancehttp.Decode(r, w, &input); err != nil || !validInvitationRequest(params.IdempotencyKey) {
			return nil, membershipdomain.ErrInvalidQualification
		}
		code, err := h.Service.Invite(ctx, actor, "http-"+params.IdempotencyKey, organizationID, input.Handle)
		return publicapi.InvitationSecret{Code: code}, err
	})
}
func validInvitationRequest(key string) bool {
	id, err := uuid.Parse(key)
	return err == nil && id != uuid.Nil && id.String() == key
}
func (h Handler) CancelOrganizationInvitation(w http.ResponseWriter, r *http.Request, org, id string) {
	w.Header().Set("Cache-Control", "no-store")
	h.serve(w, r, h.Service != nil, func(ctx context.Context, actor string) (any, error) {
		return nil, h.Service.CancelOrganization(ctx, actor, org, id)
	})
}
func invitationCode(w http.ResponseWriter, r *http.Request) (string, error) {
	var input publicapi.InvitationSecret
	if err := governancehttp.Decode(r, w, &input); err != nil {
		return "", membershipdomain.ErrInvalidQualification
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(input.Code)
	if err != nil || len(input.Code) != 43 || len(raw) != 32 {
		return "", membershipapp.ErrUnavailableInvitation
	}
	return input.Code, nil
}
func (h Handler) AcceptInvitation(w http.ResponseWriter, r *http.Request, params publicapi.AcceptInvitationParams) {
	w.Header().Set("Cache-Control", "no-store")
	h.serve(w, r, h.Service != nil, func(ctx context.Context, actor string) (any, error) {
		if !validInvitationRequest(params.IdempotencyKey) {
			return nil, membershipdomain.ErrInvalidQualification
		}
		code, err := invitationCode(w, r)
		if err != nil {
			return nil, err
		}
		return nil, h.Service.Accept(ctx, actor, "http-"+params.IdempotencyKey, code)
	})
}
func (h Handler) DeclineInvitation(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	h.serve(w, r, h.Service != nil, func(ctx context.Context, actor string) (any, error) {
		code, err := invitationCode(w, r)
		if err != nil {
			return nil, err
		}
		return nil, h.Service.Decline(ctx, actor, code)
	})
}
