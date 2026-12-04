package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestDependencyBoundaries(t *testing.T) {
	// Keep scan paths and allowlist keys relative to internal/.
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	core := map[string][]string{
		"business/repository": {"business/identity", "business/organization"},

		"business/explore": {"business/search"},
		"business/project/internal/adapter/repository":   {"business/project/internal/domain/entity", "business/project"},
		"business/organization/internal/application/dto": {"business/authorization"},

		"business/authorization/internal/domain": {"business/identity"},
		// Issue uses Repository scope and Label classification values.
		"business/issue/internal/application/command": {"business/authorization", "business/repository"},
		"business/issue/internal/application/port":    {"business/authorization", "business/repository"},
		"business/issue/internal/application/query":   {"business/repository"},
		"business/issue/internal/domain/entity":       {"business/label", "business/identity"},

		"business/team/internal/application":           {"business/authorization"},
		"business/repository/internal/application":     {"business/authorization"},
		"business/label/internal/application":          {"business/repository"},
		"business/label/internal/application/port":     {"business/repository"},
		"business/label":                               {"business/repository"},
		"business/milestone/internal/application":      {"business/repository"},
		"business/milestone/internal/application/port": {"business/repository"},
		"business/milestone":                           {"business/identity"},
		"business/wiki/internal/application":           {"business/repository"},
		"business/wiki/internal/application/port":      {"business/repository"},
		"business/wiki/internal/domain":                {"business/identity"},
		"business/project/internal/application":        {"business/authorization"},
		// Organization owns transfers; Membership owns opaque member references.

		"business/internal/creationkey":                    {},
		"business/internal/resourceid":                     {},
		"business/internal/number":                         {},
		"platform/line/lineid":                             {},
		"business/project/internal/domain/entity":          {"business/identity", "business/organization"},
		"business/repository/internal/domain/entity":       {"business/authorization", "business/identity", "business/organization"},
		"business/discussion/internal/domain/entity":       {"business/label"},
		"business/discussion/internal/application/port":    {"business/authorization", "business/repository"},
		"business/discussion/internal/application/command": {"business/authorization", "business/repository"},
		"business/discussion/internal/application/query":   {"business/repository"},
		"business/discussion":                              {"business/identity"},
		"business/issue":                                   {"business/identity"},
		"business/change":                                  {"business/identity"},
		"business/object/internal/application":             {"business/repository"},
		"business/object/internal/application/command":     {"business/repository"},
		"business/object/internal/application/query":       {"business/repository"},
		"business/object/internal/application/port":        {"business/repository"},
		"platform/authentication":                          {},
	}
	allowedTransport := map[string][]string{
		"transport/line":            {"platform/authentication", "platform/line", "platform/line/lineid"},
		"transport/http/api":        {"transport/http", "transport/http/api/generated/public"},
		"transport/line/navigation": {"transport/line"},
	}

	used := map[[2]string]bool{}
	const module = "github.com/963sup/line-mini-app-bot/internal/"
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			switch entry.Name() {
			case "vendor", "node_modules", ".git", "bin":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		dir := strings.TrimPrefix(filepath.ToSlash(filepath.Dir(rel)), "internal/")
		parts := strings.Split(dir, "/")
		if parts[0] == "identity" {
			t.Errorf("%s belongs in a platform, transport, bootstrap or business package", rel)
		}
		publicContract := len(parts) == 2 && parts[0] == "business" && parts[1] != "internal"
		businessCore := len(parts) >= 4 && parts[0] == "business" && parts[2] == "internal" && (parts[3] == "application" || parts[3] == "domain")
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok || len(call.Args) != 1 {
				return true
			}
			fn, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || fn.Sel.Name != "Collection" {
				return true
			}
			name, ok := call.Args[0].(*ast.BasicLit)
			if !ok || name.Kind != token.STRING {
				return true
			}
			collection, _ := strconv.Unquote(name.Value)
			var owner string
			switch collection {
			case "attendance", "attendanceEvents", "attendanceLaunches", "attendanceCorrections",
				"attendanceCorrectionReceipts", "attendanceCorrectionRequests", "attendanceGroups",
				"attendanceRawEvents", "attendanceReviewers", "attendanceStates", "leaveLaunches", "leaveRequests", "punchRequests":
				owner = "attendance"
			case "issues", "issueComments", "issueCommentCreationReceipts":
				owner = "issue"
			case "discussions", "comments", "commentCreationReceipts":
				owner = "discussion"
			case "objects", "objectTemplates", "objectQuantityOutbox", "objectCreationReceipts",
				"objectTemplateCreationReceipts", "objectTemplateInstanceReceipts", "personalObjectTemplateLibraries":
				owner = "object"
			case "projects", "projectCreationScopes", "linkedRepositories":
				owner = "project"
			case "journalReceipts", "journalRepositories":
				owner = "journal"
			case "summaryGroups", "summaryJobs", "summaryMessages":
				owner = "summary"
			case "repositoryLineBindings", "repositoryUsers", "repositorySlugs", "collaborations", "counters", "resourceNumbers",
				"resourceCreationReceipts", "spaces", "spaceCreationReceipts":
				owner = "repository"
			case "organizationPreferences", "ownerChanges", "basePermissionChanges", "enterpriseLinkChanges":
				owner = "organization"
			case "bindingRequests", "operatorChanges", "lineGroupSetupOperators":
				owner = "authorization"
			case "externalIdentities", "sessions":
				owner = "identity"
			case "enterprises", "enterpriseEntitlements":
				owner = "enterprise"
			case "resourceMembershipStates":
				if dir != "business/internal/testfixture" {
					owner = "organization"
				}
			case "memberships", "membershipInvitations", "membershipDepartures":
				if dir != "business/internal/testfixture" {
					owner = "membership"
				}
			case "enterpriseTeams", "teamLineGroups":
				owner = "team"
			case "users":
				// channels/{channel}/users is a separate project/attendance namespace.
				if recv, ok := fn.X.(*ast.SelectorExpr); ok && recv.Sel.Name == "Client" {
					owner = "identity"
				}
			case "labels", "labelNames", "labelCreationReceipts":
				owner = "label"
			case "milestones", "milestonesCreationReceipts":
				owner = "milestone"
			case "wikiPages", "wikiTitles":
				owner = "wiki"
			}
			if owner != "" && !strings.HasPrefix(dir+"/", "business/"+owner+"/internal/adapter/firestore/") {
				t.Errorf("%s accesses %s directly; use the %s module's transaction operation", rel, collection, owner)
			}
			if dir != "business/project/internal/adapter/firestore" {
				return true
			}
			switch collection {
			case "repositories":
				t.Errorf("%s accesses %s directly; use the source owner's transaction reader", rel, collection)
			}
			return true
		})
		for _, spec := range file.Imports {
			dependency, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			if dependency == module+"business/internal/testfixture" || strings.HasPrefix(dependency, module+"business/internal/testfixture/") {
				t.Errorf("%s imports test fixture %s", rel, dependency)
			}
			if target, ok := strings.CutPrefix(dependency, module); ok {
				used[[2]string{dir, target}] = true
			}
			lineFeatureAdapter := len(parts) >= 5 && parts[0] == "business" && parts[2] == "internal" && parts[3] == "adapter" && parts[4] == "line"
			attendanceMenu := dir == "business/attendance/composition" && dependency == "github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
			if strings.HasPrefix(dependency, "github.com/line/line-bot-sdk-go/") && !attendanceMenu && parts[0] != "bootstrap" && !strings.HasPrefix(dir+"/", "platform/line/") && !strings.HasPrefix(dir+"/", "transport/line/") && !lineFeatureAdapter {
				t.Errorf("%s imports LINE SDK outside its adapter boundary", rel)
			}
			if (businessCore || publicContract) && !strings.HasPrefix(dependency, module) &&
				(strings.Contains(strings.Split(dependency, "/")[0], ".") || strings.HasPrefix(dependency+"/", "net/http/") || strings.HasPrefix(dependency+"/", "database/sql/")) {
				t.Errorf("%s imports infrastructure %s", rel, dependency)
			}
			if businessCore {
				target := strings.TrimPrefix(dependency, module)
				// The LINE group ID format is a pure protocol value with no I/O.
				approvedProtocolValue := target == "platform/line/lineid" && slices.Contains(core[dir], target)
				platformAdapter := strings.HasPrefix(target, "platform/") && !approvedProtocolValue
				if strings.HasPrefix(dependency, module) && (strings.Contains(target+"/", "/adapter/") || platformAdapter || strings.HasPrefix(target+"/", "transport/") || parts[3] == "domain" && strings.Contains(target+"/", "/application/")) {
					t.Errorf("%s imports outer layer %s", rel, dependency)
				}
			}
			if allowed, known := core[dir]; known || publicContract || businessCore {
				target := strings.TrimPrefix(dependency, module)
				sameCore := false
				if businessCore || publicContract {
					contract := "business/" + parts[1]
					sameCore = strings.HasPrefix(target+"/", contract+"/internal/domain/")
					if businessCore {
						sameCore = sameCore || target == contract ||
							parts[3] == "application" && strings.HasPrefix(target+"/", contract+"/internal/application/")
					}
				}
				permitted := strings.HasPrefix(dependency, module) && (sameCore || sharedBusinessValues(target) || slices.Contains(allowed, target))
				if strings.Contains(strings.Split(dependency, "/")[0], ".") && !permitted {
					t.Errorf("core %s imports non-core implementation %s", rel, dependency)
				}
			}
			if strings.HasPrefix(dir, "business/summary/internal/application/messagecollection") && strings.HasPrefix(dependency, module+"business/summary/internal/application/summarization") {
				t.Errorf("message collection %s depends on summarization %s", rel, dependency)
			}
			if strings.Contains(dir+"/", "/adapter/http/") || strings.HasSuffix(dir, "/http") && dir != "transport/http" {
				if dependency == module+"platform/line" {
					t.Errorf("HTTP adapter %s imports the LINE provider client", rel)
				}
				for _, outgoing := range []string{"/firestore", "/cloudtasks", "/summarizer", "/cwa", "/poppler", "/openai"} {
					if strings.HasPrefix(dependency, module) && strings.Contains(dependency, outgoing) {
						t.Errorf("HTTP adapter %s constructs outgoing adapter %s", rel, dependency)
					}
				}
				for _, sdk := range []string{"cloud.google.com/", "google.golang.org/", "github.com/line/line-bot-sdk", "github.com/openai/"} {
					if strings.HasPrefix(dependency, sdk) {
						t.Errorf("HTTP adapter %s depends directly on SDK %s", rel, dependency)
					}
				}
			}
			if strings.HasPrefix(dir, "platform/") && strings.HasPrefix(dependency, module) && !strings.HasPrefix(dependency, module+"platform/") {
				t.Errorf("platform %s imports %s", rel, dependency)
			}
			if strings.HasPrefix(dependency, module+"bootstrap") && (rel != "main.go" || file.Name.Name != "main") {
				t.Errorf("%s imports composition root", rel)
			}
			allowed := allowedTransport[dir]

			if strings.HasPrefix(dir, "transport/") && strings.HasPrefix(dependency, module) && !slices.Contains(allowed, strings.TrimPrefix(dependency, module)) {
				t.Errorf("transport depends on application feature: %s", dependency)
			}
		}
		if _, isCore := core[dir]; isCore || publicContract || businessCore {
			ast.Inspect(file, func(node ast.Node) bool {
				field, ok := node.(*ast.Field)
				if ok && field.Tag != nil {
					tag, _ := strconv.Unquote(field.Tag.Value)
					if strings.Contains(tag, "firestore:") || strings.Contains(tag, "json:") {
						t.Errorf("core %s owns serialization tag %s", rel, tag)
					}
				}
				return true
			})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Run("allowance inventory", func(t *testing.T) {
		for _, allowances := range []map[string][]string{core, allowedTransport} {
			for dir, targets := range allowances {
				for _, target := range targets {
					if !used[[2]string{dir, target}] {
						t.Errorf("remove unused dependency allowance %s -> %s", dir, target)
					}
				}
			}
		}
	})
}

func sharedBusinessValues(path string) bool {
	return path == "business/internal/creationkey" || path == "business/internal/number" || path == "business/internal/resourceid"
}
