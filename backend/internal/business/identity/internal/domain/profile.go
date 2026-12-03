package domain

import (
	"errors"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	ErrInvalidProfile  = errors.New("invalid account profile")
	ErrProfileConflict = errors.New("profile revision or handle conflict")
	profileHandle      = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
)

// Attribution contains only the fields approved for a collaboration byline.
type Attribution struct {
	DisplayName string
	Handle      string
}

type Profile struct {
	Attribution
	Bio      string
	Visible  bool
	Revision int64
}

func (p Profile) Valid() bool {
	return p.Revision > 0 && ValidHandle(p.Handle) &&
		utf8.RuneCountInString(p.DisplayName) <= 120 && utf8.RuneCountInString(p.Bio) <= 1000 && p.DisplayName != "" && strings.TrimSpace(p.DisplayName) == p.DisplayName &&
		strings.IndexFunc(p.DisplayName, unicode.IsControl) < 0 && utf8.ValidString(p.DisplayName) && utf8.ValidString(p.Bio)
}

// Byline evaluates the current profile even when the source content is historical.
func (p Profile) Byline(readerActive, authorActive bool) *Attribution {
	if !readerActive || !authorActive || !p.Visible || !p.Valid() {
		return nil
	}
	byline := p.Attribution
	return &byline
}

// ValidHandle excludes reserved names and the fixed segments used by application routes.
func ValidHandle(handle string) bool {
	if len(handle) > 39 || !profileHandle.MatchString(handle) {
		return false
	}
	switch handle {
	case "admin",
		"ancestors",
		"api",
		"approve",
		"assets",
		"attendance",
		"base-permission",
		"binding-requests",
		"cancel",
		"candidates",
		"collaborations",
		"comments",
		"config",
		"correction",
		"corrections",
		"daily-headcount",
		"dashboard",
		"delivery",
		"discussions",
		"document-recognition",
		"enterprise-teams",
		"enterprises",
		"explore",
		"extractions",
		"feed",
		"forecasts",
		"weather",
		"geolocation-test",
		"groups",
		"healthz",
		"index",
		"inspection-submissions",
		"instances",
		"internal",
		"issues",
		"items",
		"journals",
		"labels",
		"launch",
		"leave",
		"leaves",
		"line-binding",
		"login",
		"logout",
		"management",
		"me",
		"members",
		"membership",
		"milestones",
		"miniapp",
		"missing-punch",
		"monthly",
		"name",
		"o",
		"object-quantity-changes",
		"object-template-drafts",
		"object-templates",
		"objects",
		"organization-context",
		"organizations",
		"overview",
		"owners",
		"page",
		"parent",
		"pdf-text-extraction",
		"poppler",
		"preflight",
		"profile",
		"profiles",
		"projects",
		"punch",
		"punches",
		"readyz",
		"records",
		"reference-state",
		"references",
		"refresh",
		"reject",
		"repositories",
		"repository",
		"project-overview",
		"repository-overview",
		"review",
		"reviewer-groups",
		"revisions",
		"revoke",
		"session",
		"settings",
		"spaces",
		"statistics",
		"summary",
		"team",
		"team-grants",
		"teams",
		"tools",
		"u",
		"v1",
		"visibility",
		"webhooks",
		"wiki-pages":
		return false
	}
	return true
}
