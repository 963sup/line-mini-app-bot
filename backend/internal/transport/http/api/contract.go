package httpapi

import (
	"net/http"

	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

type ChangeServer interface {
	GetIssueChanges(w http.ResponseWriter, r *http.Request, repositoryId string, id string, params publicapi.GetIssueChangesParams)
	GetWikiChanges(w http.ResponseWriter, r *http.Request, repositoryId string, id string, params publicapi.GetWikiChangesParams)
}

type AuditServer interface {
	CreateOrganizationAuditExport(w http.ResponseWriter, r *http.Request, organizationId string, exportId string)
	DownloadOrganizationAuditExport(w http.ResponseWriter, r *http.Request, organizationId string, exportId string)
	CreateEnterpriseAuditExport(w http.ResponseWriter, r *http.Request, enterpriseId string, exportId string)
	DownloadEnterpriseAuditExport(w http.ResponseWriter, r *http.Request, enterpriseId string, exportId string)
	ListOrganizationAuditLog(w http.ResponseWriter, r *http.Request, organizationId string, params publicapi.ListOrganizationAuditLogParams)
	ListEnterpriseAuditLog(w http.ResponseWriter, r *http.Request, enterpriseId string, params publicapi.ListEnterpriseAuditLogParams)
}

type EnterpriseServer interface {
	GetEnterpriseMembershipState(w http.ResponseWriter, r *http.Request, enterpriseId string)
	SetEnterpriseMemberRole(w http.ResponseWriter, r *http.Request, enterpriseId string)
	GetEnterpriseOrganizationAffiliation(w http.ResponseWriter, r *http.Request, enterpriseId string, organizationId string)
	SetEnterpriseOrganizationAffiliation(w http.ResponseWriter, r *http.Request, enterpriseId string, organizationId string)
	GetEnterprise(w http.ResponseWriter, r *http.Request, enterpriseId string)
	CreateEnterprise(w http.ResponseWriter, r *http.Request)
}

type TeamServer interface {
	SetTeamParent(w http.ResponseWriter, r *http.Request, teamId string)
	RemoveTeamParent(w http.ResponseWriter, r *http.Request, teamId string)
	ListTeamAncestors(w http.ResponseWriter, r *http.Request, teamId string)
	GetGroupTeam(w http.ResponseWriter, r *http.Request, groupId string)
	SetTeamLineBinding(w http.ResponseWriter, r *http.Request, teamId string)
	GetTeamLineBinding(w http.ResponseWriter, r *http.Request, teamId string)
	RemoveEnterpriseTeam(w http.ResponseWriter, r *http.Request, organizationId string, teamId string)
	AssignEnterpriseTeam(w http.ResponseWriter, r *http.Request, organizationId string, teamId string)
	CreateOrganizationTeam(w http.ResponseWriter, r *http.Request, organizationId string)
	ListOrganizationTeams(w http.ResponseWriter, r *http.Request, organizationId string)
	SetTeamManagement(w http.ResponseWriter, r *http.Request, teamId string)
}

type OrganizationServer interface {
	GetOrganizationBasePermission(w http.ResponseWriter, r *http.Request, organizationId string)
	SetOrganizationBasePermission(w http.ResponseWriter, r *http.Request, organizationId string)
	GetOrganizationOwners(w http.ResponseWriter, r *http.Request, organizationId string)
	PromoteOrganizationOwner(w http.ResponseWriter, r *http.Request, organizationId string, memberId string, params publicapi.PromoteOrganizationOwnerParams)
	DemoteOrganizationOwner(w http.ResponseWriter, r *http.Request, organizationId string, memberId string, params publicapi.DemoteOrganizationOwnerParams)
	CreateOrganization(w http.ResponseWriter, r *http.Request)
	GetOrganizationContext(w http.ResponseWriter, r *http.Request)
	SelectOrganization(w http.ResponseWriter, r *http.Request)
}

type MembershipServer interface {
	CreateRepositoryInvitation(w http.ResponseWriter, r *http.Request, repositoryId string, params publicapi.CreateRepositoryInvitationParams)
	ListOrganizationInvitations(w http.ResponseWriter, r *http.Request, organizationId string)
	CreateOrganizationInvitation(w http.ResponseWriter, r *http.Request, organizationId string, params publicapi.CreateOrganizationInvitationParams)
	CancelOrganizationInvitation(w http.ResponseWriter, r *http.Request, organizationId string, invitationId string)
	AcceptInvitation(w http.ResponseWriter, r *http.Request, params publicapi.AcceptInvitationParams)
	DeclineInvitation(w http.ResponseWriter, r *http.Request)
	ListTeamMembers(w http.ResponseWriter, r *http.Request, teamId string)
	SetTeamMember(w http.ResponseWriter, r *http.Request, teamId string, userId string)
	ListOrganizationMembers(w http.ResponseWriter, r *http.Request, organizationId string)
	LeaveOrganization(w http.ResponseWriter, r *http.Request, organizationId string, params publicapi.LeaveOrganizationParams)
	RemoveOrganizationMember(w http.ResponseWriter, r *http.Request, organizationId string, memberId string, params publicapi.RemoveOrganizationMemberParams)
}

type PDFTextExtractionServer interface {
	ExtractPopplerText(w http.ResponseWriter, r *http.Request, params publicapi.ExtractPopplerTextParams)
}

type WeatherServer interface {
	LookupWeatherForecast(w http.ResponseWriter, r *http.Request, params publicapi.LookupWeatherForecastParams)
}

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

// IdentityServer is the generated operation subset owned by this capability.
type IdentityServer interface {
	GetOwnProfile(w http.ResponseWriter, r *http.Request)
	PutOwnProfile(w http.ResponseWriter, r *http.Request)
	GetPublicProfile(w http.ResponseWriter, r *http.Request, handle string)
	GetOwnPreferences(w http.ResponseWriter, r *http.Request)
	UpdateOwnPreferences(w http.ResponseWriter, r *http.Request)

	GetMiniAppConfig(w http.ResponseWriter, r *http.Request)
	GetCurrentUser(w http.ResponseWriter, r *http.Request)
	CreateSession(w http.ResponseWriter, r *http.Request, params publicapi.CreateSessionParams)
	DeleteSession(w http.ResponseWriter, r *http.Request, params publicapi.DeleteSessionParams)
	RefreshSession(w http.ResponseWriter, r *http.Request, params publicapi.RefreshSessionParams)
}

// RepositoryServer is the generated operation subset owned by this capability.
type RepositoryServer interface {
	DeleteRepository(w http.ResponseWriter, r *http.Request, id string)
	RestoreRepository(w http.ResponseWriter, r *http.Request, id string)
	ListDeletedRepositories(w http.ResponseWriter, r *http.Request, ownerType publicapi.ListDeletedRepositoriesParamsOwnerType, ownerId string, params publicapi.ListDeletedRepositoriesParams)
	GetRepositoryVisibility(w http.ResponseWriter, r *http.Request, id string)
	UpdateRepositoryVisibility(w http.ResponseWriter, r *http.Request, id string)
	ListRepositoryTeamGrantOptions(w http.ResponseWriter, r *http.Request, id string)
	ListTeamRepositories(w http.ResponseWriter, r *http.Request, teamId string, params publicapi.ListTeamRepositoriesParams)
	SetRepositoryTeamGrant(w http.ResponseWriter, r *http.Request, id string, teamId string, params publicapi.SetRepositoryTeamGrantParams)
	RemoveRepositoryTeamGrant(w http.ResponseWriter, r *http.Request, id string, teamId string, params publicapi.RemoveRepositoryTeamGrantParams)
	GetRepositoryOverview(w http.ResponseWriter, r *http.Request, id string)
	GetGroupRepository(w http.ResponseWriter, r *http.Request, groupId string)
	CreateRepository(w http.ResponseWriter, r *http.Request, id string)
	SetRepositoryLineBinding(w http.ResponseWriter, r *http.Request, id string)
	GetRepositoryLineBinding(w http.ResponseWriter, r *http.Request, id string)
	ListRepositories(w http.ResponseWriter, r *http.Request, params publicapi.ListRepositoriesParams)
	GetRepository(w http.ResponseWriter, r *http.Request, id string)
	ResolveRepository(w http.ResponseWriter, r *http.Request, ownerType publicapi.ResolveRepositoryParamsOwnerType, ownerKey publicapi.OwnerId, slug publicapi.RepositorySlug)
	ResolveRepositoryResource(w http.ResponseWriter, r *http.Request, ownerType string, ownerKey publicapi.OwnerId, slug publicapi.RepositorySlug, kind string, number string)
	SetRepositoryArchive(w http.ResponseWriter, r *http.Request, id string)
	RenameRepository(w http.ResponseWriter, r *http.Request, id string)
	UpdateRepositoryAddress(w http.ResponseWriter, r *http.Request, id string)
	ListOrganizationOutsideCollaborators(w http.ResponseWriter, r *http.Request, organizationId string, params publicapi.ListOrganizationOutsideCollaboratorsParams)
	ListRepositoryCollaborations(w http.ResponseWriter, r *http.Request, id string, params publicapi.ListRepositoryCollaborationsParams)
	GrantRepositoryCollaboration(w http.ResponseWriter, r *http.Request, id string)
	ChangeRepositoryCollaborationRole(w http.ResponseWriter, r *http.Request, id string, userId string)
	RevokeRepositoryCollaboration(w http.ResponseWriter, r *http.Request, id string, userId string)
}

// ExploreServer owns the cross-context, read-only discovery query.
type ExploreServer interface {
	SearchExplore(w http.ResponseWriter, r *http.Request, params publicapi.SearchExploreParams)
}

type LabelServer interface {
	ListLabels(w http.ResponseWriter, r *http.Request, repositoryId string, params publicapi.ListLabelsParams)
	RenameLabel(w http.ResponseWriter, r *http.Request, repositoryId string, id string)
	CreateLabel(w http.ResponseWriter, r *http.Request, repositoryId string, params publicapi.CreateLabelParams)
}

type IssueServer interface {
	ListIssueComments(w http.ResponseWriter, r *http.Request, repositoryId string, id string, params publicapi.ListIssueCommentsParams)
	CreateIssueComment(w http.ResponseWriter, r *http.Request, repositoryId string, id string, params publicapi.CreateIssueCommentParams)
	ListIssues(w http.ResponseWriter, r *http.Request, repositoryId string, params publicapi.ListIssuesParams)
	CreateIssue(w http.ResponseWriter, r *http.Request, repositoryId string, params publicapi.CreateIssueParams)
	GetIssue(w http.ResponseWriter, r *http.Request, repositoryId string, id string)
	UpdateIssue(w http.ResponseWriter, r *http.Request, repositoryId string, id string, params publicapi.UpdateIssueParams)
}

type DiscussionServer interface {
	ListDiscussions(w http.ResponseWriter, r *http.Request, repositoryId string, params publicapi.ListDiscussionsParams)
	CreateDiscussion(w http.ResponseWriter, r *http.Request, repositoryId string, params publicapi.CreateDiscussionParams)
	GetDiscussion(w http.ResponseWriter, r *http.Request, repositoryId string, id string)
	UpdateDiscussion(w http.ResponseWriter, r *http.Request, repositoryId string, id string, params publicapi.UpdateDiscussionParams)
	ListDiscussionComments(w http.ResponseWriter, r *http.Request, repositoryId string, id string, params publicapi.ListDiscussionCommentsParams)
	CreateDiscussionComment(w http.ResponseWriter, r *http.Request, repositoryId string, id string, params publicapi.CreateDiscussionCommentParams)
	UpdateDiscussionComment(w http.ResponseWriter, r *http.Request, repositoryId string, id string, commentId string, params publicapi.UpdateDiscussionCommentParams)
}

// AttendanceServer is the generated operation subset owned by this capability.
type AttendanceServer interface {
	ProposeAttendanceCorrection(w http.ResponseWriter, r *http.Request, params publicapi.ProposeAttendanceCorrectionParams)
	GetAttendanceCorrectionStatus(w http.ResponseWriter, r *http.Request, id string)
	ApproveAttendanceCorrection(w http.ResponseWriter, r *http.Request, id string, params publicapi.ApproveAttendanceCorrectionParams)
	GetAttendanceCorrectionReview(w http.ResponseWriter, r *http.Request, id string)
	ListAttendanceGroups(w http.ResponseWriter, r *http.Request)
	ListAttendanceGroupPage(w http.ResponseWriter, r *http.Request, params publicapi.ListAttendanceGroupPageParams)
	ExchangeAttendanceLaunch(w http.ResponseWriter, r *http.Request, params publicapi.ExchangeAttendanceLaunchParams)
	GetAttendanceMonthlyReport(w http.ResponseWriter, r *http.Request, params publicapi.GetAttendanceMonthlyReportParams)
	GetAttendanceMonthlySummary(w http.ResponseWriter, r *http.Request, params publicapi.GetAttendanceMonthlySummaryParams)
	SubmitAttendancePunch(w http.ResponseWriter, r *http.Request, params publicapi.SubmitAttendancePunchParams)
	GetAttendanceDailyHeadcount(w http.ResponseWriter, r *http.Request, params publicapi.GetAttendanceDailyHeadcountParams)
	ListAttendanceRecords(w http.ResponseWriter, r *http.Request, params publicapi.ListAttendanceRecordsParams)
	GetAttendanceRecord(w http.ResponseWriter, r *http.Request, id string, params publicapi.GetAttendanceRecordParams)
	ListOwnLeaveRequests(w http.ResponseWriter, r *http.Request)
	SubmitLeaveRequest(w http.ResponseWriter, r *http.Request, params publicapi.SubmitLeaveRequestParams)
	PreflightAttendancePunch(w http.ResponseWriter, r *http.Request, params publicapi.PreflightAttendancePunchParams)
	RejectAttendanceCorrection(w http.ResponseWriter, r *http.Request, id string, params publicapi.RejectAttendanceCorrectionParams)
	CancelAttendanceCorrection(w http.ResponseWriter, r *http.Request, id string, params publicapi.CancelAttendanceCorrectionParams)
	ListAttendanceCorrections(w http.ResponseWriter, r *http.Request, params publicapi.ListAttendanceCorrectionsParams)
	ListAttendanceReviewerGroups(w http.ResponseWriter, r *http.Request)
}

type MilestoneServer interface {
	ListMilestones(w http.ResponseWriter, r *http.Request, repositoryId string, params publicapi.ListMilestonesParams)
	CreateMilestone(w http.ResponseWriter, r *http.Request, repositoryId string, params publicapi.CreateMilestoneParams)
	GetMilestone(w http.ResponseWriter, r *http.Request, repositoryId string, id string)
	UpdateMilestone(w http.ResponseWriter, r *http.Request, repositoryId string, id string, params publicapi.UpdateMilestoneParams)
}
type StatisticsServer interface {
	GetRepositoryStatistics(w http.ResponseWriter, r *http.Request, repositoryId string)
}

type RoomApprovalServer interface {
	SetGroupBindingRequest(w http.ResponseWriter, r *http.Request, id string, requestId string)
}

type GroupServer interface {
	ListGroups(w http.ResponseWriter, r *http.Request, params publicapi.ListGroupsParams)
	GetGroup(w http.ResponseWriter, r *http.Request, id string)
}
type OwnerProjectServer interface {
	SetProjectAccess(w http.ResponseWriter, r *http.Request, ownerType publicapi.ProjectOwnerTypePath, ownerId publicapi.ProjectOwnerIdPath, id string, params publicapi.SetProjectAccessParams)
	ListProjectGrants(w http.ResponseWriter, r *http.Request, ownerType publicapi.ProjectOwnerTypePath, ownerId publicapi.ProjectOwnerIdPath, id string)
	SetProjectGrant(w http.ResponseWriter, r *http.Request, ownerType publicapi.ProjectOwnerTypePath, ownerId publicapi.ProjectOwnerIdPath, id string, subjectType publicapi.ProjectGrantSubjectType, subjectId string, params publicapi.SetProjectGrantParams)
	RemoveProjectGrant(w http.ResponseWriter, r *http.Request, ownerType publicapi.ProjectOwnerTypePath, ownerId publicapi.ProjectOwnerIdPath, id string, subjectType publicapi.ProjectGrantSubjectType, subjectId string, params publicapi.RemoveProjectGrantParams)
	GetProjectReferenceState(w http.ResponseWriter, r *http.Request, ownerType publicapi.ProjectOwnerTypePath, ownerId publicapi.ProjectOwnerIdPath, id string, params publicapi.GetProjectReferenceStateParams)
	ListInspectionSubmissions(w http.ResponseWriter, r *http.Request, ownerType publicapi.ProjectOwnerTypePath, ownerId publicapi.ProjectOwnerIdPath, id string, itemId string)
	SubmitInspection(w http.ResponseWriter, r *http.Request, ownerType publicapi.ProjectOwnerTypePath, ownerId publicapi.ProjectOwnerIdPath, id string, itemId string, params publicapi.SubmitInspectionParams)
	ListProjectReferences(w http.ResponseWriter, r *http.Request, ownerType publicapi.ProjectOwnerTypePath, ownerId publicapi.ProjectOwnerIdPath, id string, params publicapi.ListProjectReferencesParams)
	AddProjectReference(w http.ResponseWriter, r *http.Request, ownerType publicapi.ProjectOwnerTypePath, ownerId publicapi.ProjectOwnerIdPath, id string, params publicapi.AddProjectReferenceParams)
	RemoveProjectReference(w http.ResponseWriter, r *http.Request, ownerType publicapi.ProjectOwnerTypePath, ownerId publicapi.ProjectOwnerIdPath, id string, itemId string, params publicapi.RemoveProjectReferenceParams)
	ListOwnerProjects(w http.ResponseWriter, r *http.Request, ownerType publicapi.ProjectOwnerTypePath, ownerId publicapi.ProjectOwnerIdPath, params publicapi.ListOwnerProjectsParams)
	CreateOwnerProject(w http.ResponseWriter, r *http.Request, ownerType publicapi.ProjectOwnerTypePath, ownerId publicapi.ProjectOwnerIdPath, params publicapi.CreateOwnerProjectParams)
	GetOwnerProject(w http.ResponseWriter, r *http.Request, ownerType publicapi.ProjectOwnerTypePath, ownerId publicapi.ProjectOwnerIdPath, id string)
	UpdateOwnerProject(w http.ResponseWriter, r *http.Request, ownerType publicapi.ProjectOwnerTypePath, ownerId publicapi.ProjectOwnerIdPath, id string, params publicapi.UpdateOwnerProjectParams)
	ListOwnerProjectItems(w http.ResponseWriter, r *http.Request, ownerType publicapi.ProjectOwnerTypePath, ownerId publicapi.ProjectOwnerIdPath, id string, params publicapi.ListOwnerProjectItemsParams)
	AddOwnerProjectItem(w http.ResponseWriter, r *http.Request, ownerType publicapi.ProjectOwnerTypePath, ownerId publicapi.ProjectOwnerIdPath, id string, params publicapi.AddOwnerProjectItemParams)
	RemoveOwnerProjectItem(w http.ResponseWriter, r *http.Request, ownerType publicapi.ProjectOwnerTypePath, ownerId publicapi.ProjectOwnerIdPath, id string, itemId string, params publicapi.RemoveOwnerProjectItemParams)
}

type ObjectServer interface {
	PrepareObjectTemplateDraft(w http.ResponseWriter, r *http.Request, params publicapi.PrepareObjectTemplateDraftParams)
	ListPersonalObjectTemplates(w http.ResponseWriter, r *http.Request, params publicapi.ListPersonalObjectTemplatesParams)
	CreatePersonalObjectTemplate(w http.ResponseWriter, r *http.Request, params publicapi.CreatePersonalObjectTemplateParams)
	CreateObjectTemplate(w http.ResponseWriter, r *http.Request, repositoryId string, params publicapi.CreateObjectTemplateParams)
	ListObjectTemplates(w http.ResponseWriter, r *http.Request, repositoryId string, params publicapi.ListObjectTemplatesParams)
	GetObjectTemplate(w http.ResponseWriter, r *http.Request, repositoryId string, id string)
	InstantiateObjectTemplate(w http.ResponseWriter, r *http.Request, repositoryId string, id string, params publicapi.InstantiateObjectTemplateParams)
	ExtractObjectCandidates(w http.ResponseWriter, r *http.Request, repositoryId string, params publicapi.ExtractObjectCandidatesParams)
	ListObjectQuantityChanges(w http.ResponseWriter, r *http.Request, repositoryId string, params publicapi.ListObjectQuantityChangesParams)
	ListObjects(w http.ResponseWriter, r *http.Request, repositoryId string, params publicapi.ListObjectsParams)
	CreateObject(w http.ResponseWriter, r *http.Request, repositoryId string, params publicapi.CreateObjectParams)
	GetObject(w http.ResponseWriter, r *http.Request, repositoryId string, id string)
	UpdateObject(w http.ResponseWriter, r *http.Request, repositoryId string, id string, params publicapi.UpdateObjectParams)
}

// RepositorySpaceServer owns real business spaces; GroupServer handles Project-owning LINE groups.
type RepositorySpaceServer interface {
	ListRepositorySpaces(w http.ResponseWriter, r *http.Request, repositoryId string, params publicapi.ListRepositorySpacesParams)
	CreateRepositorySpace(w http.ResponseWriter, r *http.Request, repositoryId string, params publicapi.CreateRepositorySpaceParams)
	GetRepositorySpace(w http.ResponseWriter, r *http.Request, repositoryId string, id string)
}

type JournalServer interface {
	ListJournals(w http.ResponseWriter, r *http.Request, params publicapi.ListJournalsParams)
	GetJournal(w http.ResponseWriter, r *http.Request, journalId string)
	CreateJournal(w http.ResponseWriter, r *http.Request, params publicapi.CreateJournalParams)
}

type WikiServer interface {
	ListWikiPages(w http.ResponseWriter, r *http.Request, repositoryId string, params publicapi.ListWikiPagesParams)
	CreateWikiPage(w http.ResponseWriter, r *http.Request, repositoryId string, params publicapi.CreateWikiPageParams)
	GetWikiPage(w http.ResponseWriter, r *http.Request, repositoryId string, id string)
	UpdateWikiPage(w http.ResponseWriter, r *http.Request, repositoryId string, id string)
	ListWikiRevisions(w http.ResponseWriter, r *http.Request, repositoryId string, id string, params publicapi.ListWikiRevisionsParams)
}
