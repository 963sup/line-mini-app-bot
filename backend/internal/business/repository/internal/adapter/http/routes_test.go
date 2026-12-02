package repositoryhttp

import (
	"strings"
	"testing"

	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity"
)

func TestViewKeepsOwnerIdentityAndInteractionProjection(t *testing.T) {
	owner := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	group := "C" + strings.Repeat("b", 32)
	got := view(repositoryentity.Repository{OwnerType: repositoryentity.OwnerUser, OwnerID: owner, InteractionGroupID: group})
	if got.OwnerId != owner || got.OwnerType != "USER" {
		t.Fatalf("owner = %q %q", got.OwnerType, got.OwnerId)
	}
	if got.GroupId == nil || *got.GroupId != group {
		t.Fatalf("interaction group = %v", got.GroupId)
	}
}
