package firestore

import (
	projectApplicationPort "github.com/963sup/line-mini-app-bot/internal/business/project/internal/application/port"
	projectDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/project/internal/domain/entity"
)

import (
	"strings"
	"testing"
)

func TestProjectOwnershipIndependentOfSelectedRepository(t *testing.T) {
	owner := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	defaultRepo, otherRepo := strings.Repeat("b", 32), strings.Repeat("c", 32)
	doc := encodeProject(projectDomainEntity.Project{OwnerID: owner, DefaultRepositoryID: defaultRepo})
	if !doc.belongsTo(projectApplicationPort.Scope{OwnerType: "user", OwnerID: owner, DefaultRepositoryID: otherRepo}) {
		t.Fatal("selecting another repository changed ownership")
	}
	if doc.belongsTo(projectApplicationPort.Scope{OwnerType: "user", OwnerID: "C" + otherRepo, DefaultRepositoryID: defaultRepo}) {
		t.Fatal("default repository granted access across Groups")
	}
}
