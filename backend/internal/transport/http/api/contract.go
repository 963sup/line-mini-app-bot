package httpapi

import "github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"

type contractServer struct {
	WeatherServer
	ChangeServer
	AuditServer
	PDFTextExtractionServer
	EnterpriseServer
	TeamServer
	OrganizationServer
	MembershipServer
	JournalServer
	IdentityServer
	AttendanceServer
	RepositoryServer
	ExploreServer
	IssueServer
	ObjectServer
	RepositorySpaceServer
	DiscussionServer
	WikiServer
	LabelServer
	MilestoneServer
	StatisticsServer
	GroupServer
	RoomApprovalServer
	OwnerProjectServer
}

var _ publicapi.ServerInterface = contractServer{}
