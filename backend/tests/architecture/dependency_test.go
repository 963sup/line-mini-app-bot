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
		"business/object":                                     {},
		"business/object/domain/entity":                       {"business/object"},
		"business/object/domain/template":                     {"business/object"},
		"business/object/application/dto":                     {"business/object"},
		"business/summary":                                    {},
		"business/summary/domain/entity/summarization":        {"business/summary"},
		"business/summary/domain/entity/messagecollection":    {"business/summary"},
		"business/summary/application/port/messagecollection": {"business/summary"},
		"business/summary/application/port/summarization":     {"business/summary"},
		"business/summary/application/summarization":          {"business/summary"},
		"business/journal":                                    {},
		"business/repository":                                 {"business/identity", "business/organization"},
		"business/journal/application/query":                  {"business/journal"},
		"business/journal/domain/entity":                      {"business/journal"},
		"business/project":                                    {},
		"business/search":                                     {},
		"business/explore":                                    {"business/search"},
		"business/team":                                       {},
		"business/project/adapter/repository":                 {"business/project/domain/entity", "business/project"},
		"business/organization":                               {},
		"business/organization/domain/entity":                 {"business/organization"},
		"business/organization/application/dto":               {"business/authorization"},
		"business/membership":                                 {},
		"business/membership/domain":                          {"business/membership"},
		"business/membership/application":                     {"business/membership"},
		"business/enterprise":                                 {},
		"business/enterprise/application/command":             {"business/enterprise"},
		"business/enterprise/application/port":                {"business/enterprise"},
		"business/enterprise/application/dto":                 {"business/enterprise"},
		"business/authorization/application":                  {"business/authorization"},
		"business/authorization":                              {},
		"business/repository/application/dto":                 {},
		"business/authorization/domain":                       {"business/identity", "business/authorization"},
		// Issue uses Repository scope and Label classification values.
		"business/issue/application/command": {"business/authorization", "business/repository", "business/issue"},
		"business/issue/application/port":    {"business/authorization", "business/repository", "business/issue"},
		"business/issue/application/query":   {"business/repository", "business/issue"},
		"business/issue/domain/entity":       {"business/repository", "business/label", "business/identity", "business/issue"},

		"business/team/application":           {"business/authorization"},
		"business/repository/application":     {"business/authorization", "business/repository"},
		"business/label/application":          {"business/repository", "business/label"},
		"business/label/application/dto":      {"business/label"},
		"business/label/application/port":     {"business/repository", "business/label"},
		"business/label/domain":               {"business/label"},
		"business/label":                      {"business/repository"},
		"business/milestone/application":      {"business/repository", "business/milestone"},
		"business/milestone/application/port": {"business/repository", "business/milestone"},
		"business/milestone/domain":           {"business/repository", "business/milestone"},
		"business/milestone":                  {"business/identity"},
		"business/wiki/application":           {"business/repository"},
		"business/wiki/application/port":      {"business/repository"},
		"business/wiki/domain":                {"business/repository", "business/identity"},
		"business/project/application":        {"business/authorization", "business/project"},
		// Organization owns transfers; Membership owns opaque member references.

		"platform/line/lineid":                    {},
		"business/team/application/query":         {"platform/line/lineid"},
		"business/project/domain/entity":          {"business/identity", "business/organization"},
		"business/repository/domain/entity":       {"business/authorization", "business/identity", "business/organization", "business/repository"},
		"business/discussion/domain/entity":       {"business/repository", "business/label", "business/discussion"},
		"business/discussion/application/port":    {"business/authorization", "business/repository", "business/discussion"},
		"business/discussion/application/command": {"business/authorization", "business/repository", "business/discussion"},
		"business/discussion/application/query":   {"business/repository", "business/discussion"},
		"business/discussion":                     {"business/identity"},
		"business/issue":                          {"business/identity"},
		"business/change":                         {"business/identity"},
		"business/object/application":             {"business/repository"},
		"business/object/application/command":     {"business/repository"},
		"business/object/application/query":       {"business/repository"},
		"business/object/application/port":        {"business/repository"},
		"platform/authentication":                 {},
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
		dir = moduleLayerPath(dir)
		parts := strings.Split(dir, "/")
		if parts[0] == "identity" {
			t.Errorf("%s belongs in a platform, transport, bootstrap or business package", rel)
		}
		businessCore := len(parts) >= 3 && parts[0] == "business" && (parts[2] == "application" || parts[2] == "domain")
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
			case "journalReceipts", "journalGroups", "journalRepositories":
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
			if owner != "" && !strings.HasPrefix(dir+"/", "business/"+owner+"/adapter/firestore/") {
				t.Errorf("%s accesses %s directly; use the %s module's transaction operation", rel, collection, owner)
			}
			if dir != "business/project/adapter/firestore" {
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
			if local, ok := strings.CutPrefix(dependency, module); ok {
				dependency = module + moduleLayerPath(local)
			}
			if dependency == module+"business/repository/domain/entity" && len(parts) >= 2 && parts[0] == "business" && slices.Contains([]string{"label", "milestone", "wiki", "issue", "discussion", "object"}, parts[1]) {
				alias := "entity"
				if spec.Name != nil {
					alias = spec.Name.Name
				}
				if alias == "." {
					t.Errorf("%s dot-imports repository internals", rel)
				}
				ast.Inspect(file, func(n ast.Node) bool {
					sel, ok := n.(*ast.SelectorExpr)
					if !ok || sel.Sel.Name != "Repository" {
						return true
					}
					ident, ok := sel.X.(*ast.Ident)
					if ok && ident.Name == alias {
						t.Errorf("%s imports unapproved cross-domain dependency on the Repository aggregate; use ContentScope", rel)
					}
					return true
				})
			}
			if dependency == module+"business/internal/testfixture" || strings.HasPrefix(dependency, module+"business/internal/testfixture/") {
				t.Errorf("%s imports test fixture %s", rel, dependency)
			}
			if target, ok := strings.CutPrefix(dependency, module); ok {
				used[[2]string{dir, target}] = true
			}
			targetParts := strings.Split(strings.TrimPrefix(dependency, module), "/")
			if len(parts) >= 2 && parts[0] == "business" &&
				strings.HasPrefix(dependency, module) && len(targetParts) >= 4 && targetParts[0] == "business" &&
				targetParts[1] != "internal" && targetParts[1] != parts[1] && targetParts[2] == "adapter" {
				t.Errorf("%s imports unapproved cross-domain dependency %s; inject the owner's capability through bootstrap", rel, dependency)
			}
			lineFeatureAdapter := len(parts) >= 4 && parts[0] == "business" && parts[2] == "adapter" && parts[3] == "line"
			attendanceMenu := dir == "business/attendance/composition" && dependency == "github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
			if strings.HasPrefix(dependency, "github.com/line/line-bot-sdk-go/") && !attendanceMenu && parts[0] != "bootstrap" && !strings.HasPrefix(dir+"/", "platform/line/") && !strings.HasPrefix(dir+"/", "transport/line/") && !lineFeatureAdapter {
				t.Errorf("%s imports LINE SDK outside its adapter boundary", rel)
			}
			if businessCore {
				if !strings.HasPrefix(dependency, module) && (strings.Contains(strings.Split(dependency, "/")[0], ".") || strings.HasPrefix(dependency+"/", "net/http/") || strings.HasPrefix(dependency+"/", "database/sql/")) {
					t.Errorf("%s imports infrastructure %s", rel, dependency)
				}
				target := strings.TrimPrefix(dependency, module)
				targetParts := strings.Split(target, "/")
				if strings.HasPrefix(dependency, module) && len(targetParts) >= 2 && targetParts[0] == "business" && targetParts[1] != parts[1] && !slices.Contains(core[dir], target) {
					t.Errorf("%s imports unapproved cross-domain dependency %s", rel, dependency)
				}
				// The LINE group ID format is a pure protocol value with no I/O.
				approvedProtocolValue := target == "platform/line/lineid" && slices.Contains(core[dir], target)
				platformAdapter := strings.HasPrefix(target, "platform/") && !approvedProtocolValue
				if strings.HasPrefix(dependency, module) && (strings.Contains(target+"/", "/adapter/") || platformAdapter || strings.HasPrefix(target+"/", "transport/") || parts[2] == "domain" && strings.Contains(target+"/", "/application/")) {
					t.Errorf("%s imports outer layer %s", rel, dependency)
				}
			}
			if allowed, known := core[dir]; known || businessCore {
				target := strings.TrimPrefix(dependency, module)
				sameCore := false
				if businessCore {
					context := "business/" + parts[1] + "/"
					sameCore = strings.HasPrefix(target+"/", context+"domain/") ||
						parts[2] == "application" && strings.HasPrefix(target+"/", context+"application/")
				}
				permitted := strings.HasPrefix(dependency, module) && (sameCore || slices.Contains(allowed, target))
				if strings.Contains(strings.Split(dependency, "/")[0], ".") && !permitted {
					t.Errorf("core %s imports non-core implementation %s", rel, dependency)
				}
			}
			if strings.HasPrefix(dir, "business/summary/application/messagecollection") && strings.HasPrefix(dependency, module+"business/summary/application/summarization") {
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
		if _, isCore := core[dir]; isCore || businessCore {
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

// moduleLayerPath applies the same architecture checks on either side of a
// module migration to Go's compiler-enforced internal directory.
func moduleLayerPath(path string) string {
	rest, ok := strings.CutPrefix(path, "business/")
	if !ok {
		return path
	}
	name, rest, _ := strings.Cut(rest, "/")
	if layer, ok := strings.CutPrefix(rest, "internal/"); ok {
		return "business/" + name + "/" + layer
	}
	return path
}
