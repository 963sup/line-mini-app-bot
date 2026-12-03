package architecture

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Every implementation package of a migrated module must live under internal,
// including packages that do not yet have a caller outside that module.
func TestPublicModuleBoundaries(t *testing.T) {
	modules := []struct {
		name                  string
		contract, composition bool
	}{{"attendance", false, true}, {"audit", true, true}, {"authorization", true, true}, {"discussion", true, true}, {"enterprise", true, true}, {"explore", true, true}, {"identity", true, true}, {"issue", true, true}, {"journal", true, true}, {"label", true, true}, {"membership", true, true}, {"milestone", true, true}, {"object", true, true}, {"organization", true, true}, {"project", true, true}, {"repository", true, true}, {"search", true, true}, {"summary", true, true}, {"team", true, true}, {"topic", true, false}, {"weather", true, false}, {"wiki", false, true}}
	business := filepath.Join("..", "..", "internal", "business")
	entries, err := os.ReadDir(business)
	if err != nil {
		t.Fatal(err)
	}
	declared := make(map[string]bool, len(modules))
	for _, module := range modules {
		if declared[module.name] {
			t.Fatalf("duplicate boundary declaration for %s", module.name)
		}
		declared[module.name] = true
	}
	for _, entry := range entries {
		if entry.IsDir() && entry.Name() != "internal" && !declared[entry.Name()] {
			t.Errorf("business module %s has no boundary declaration", entry.Name())
		}
	}
	for _, module := range modules {
		name := module.name
		t.Run(name, func(t *testing.T) {
			root := filepath.Join(business, name)
			hasPublicPackage, hasComposition := false, false
			err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if path == filepath.Join(root, "internal") && entry.IsDir() {
					return filepath.SkipDir
				}
				if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
					return nil
				}
				if module.contract && filepath.Dir(path) == root {
					hasPublicPackage = true
				} else if module.composition && filepath.Dir(path) == filepath.Join(root, "composition") {
					hasComposition = true
				} else {
					t.Errorf("%s is outside the declared contract and composition packages", path)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if module.contract && !hasPublicPackage {
				t.Fatal("missing public module package")
			}
			if module.composition && !hasComposition {
				t.Fatal("missing module composition package")
			}
		})
	}
}

// Composition is reserved for process entry points and explicit integration
// fixtures. Business packages may depend on other business contracts.
func TestCompositionAndContractDependencies(t *testing.T) {
	const business = "github.com/963sup/line-mini-app-bot/internal/business/"
	const root = "../.."
	compositionEntrypoints := map[string]map[string]bool{
		"attendance": {"internal/business/organization/internal/adapter/http/team_browser_test.go": true},
		"label":      {"internal/business/repository/internal/adapter/firestore/store_test.go": true},
		"milestone": {
			"internal/business/project/internal/adapter/firestore/access_test.go":      true,
			"internal/business/project/internal/adapter/firestore/performance_test.go": true,
		},
		"discussion": {
			"internal/business/project/internal/adapter/firestore/access_test.go":      true,
			"internal/business/project/internal/adapter/firestore/performance_test.go": true,
		},
		"issue": {
			"internal/business/milestone/internal/adapter/firestore/milestones_test.go": true,
			"internal/business/project/internal/adapter/firestore/access_test.go":       true,
			"internal/business/project/internal/adapter/firestore/performance_test.go":  true,
		},
		"repository": {
			"internal/business/journal/internal/adapter/firestore/store_test.go":        true,
			"internal/business/label/internal/adapter/firestore/labels_test.go":         true,
			"internal/business/milestone/internal/adapter/firestore/milestones_test.go": true,
			"internal/business/object/internal/adapter/firestore/store_test.go":         true,
			"internal/business/organization/internal/adapter/http/routes_test.go":       true,
			"internal/business/organization/internal/adapter/http/team_browser_test.go": true,
			"internal/business/project/internal/adapter/firestore/access_test.go":       true,
			"internal/business/project/internal/adapter/firestore/browser_test.go":      true,
			"internal/business/project/internal/adapter/firestore/performance_test.go":  true,
			"internal/business/wiki/internal/adapter/http/routes_test.go":               true,
		},
		"project": {"internal/business/journal/internal/adapter/firestore/store_test.go": true},
		"explore": {"internal/business/organization/internal/adapter/http/team_browser_test.go": true},
		"summary": {"internal/business/project/internal/adapter/firestore/performance_test.go": true},
		"search": {
			"internal/business/organization/internal/adapter/http/team_browser_test.go": true,
			"internal/business/project/internal/adapter/firestore/performance_test.go":  true,
		},
		"team": {
			"internal/business/organization/internal/adapter/http/routes_test.go":       true,
			"internal/business/organization/internal/adapter/http/team_browser_test.go": true,
		},
		"identity": {
			"internal/business/attendance/internal/adapter/http/identity_test.go":       true,
			"internal/business/organization/internal/adapter/http/routes_test.go":       true,
			"internal/business/organization/internal/adapter/http/team_browser_test.go": true,
		},
		"authorization": {
			"cmd/group-binding-admin/main.go":                                       true,
			"internal/business/organization/internal/adapter/http/routes_test.go":   true,
			"internal/business/repository/internal/adapter/firestore/store_test.go": true,
			"internal/business/team/internal/adapter/firestore/activation_test.go":  true,
		},
		"enterprise": {
			"internal/business/organization/internal/adapter/firestore/conversation_test.go": true,
			"internal/business/organization/internal/adapter/http/routes_test.go":            true,
			"internal/business/team/internal/adapter/firestore/activation_test.go":           true,
			"internal/business/team/internal/adapter/firestore/assignment_lifecycle_test.go": true,
		},
		"membership": {
			"internal/business/enterprise/internal/adapter/firestore/provisioning_test.go":   true,
			"internal/business/journal/internal/adapter/firestore/store_test.go":             true,
			"internal/business/object/internal/adapter/firestore/store_test.go":              true,
			"internal/business/organization/internal/adapter/firestore/conversation_test.go": true,
			"internal/business/organization/internal/adapter/http/routes_test.go":            true,
			"internal/business/project/internal/adapter/firestore/access_test.go":            true,
			"internal/business/project/internal/adapter/firestore/browser_test.go":           true,
			"internal/business/project/internal/adapter/firestore/references_test.go":        true,
			"internal/business/repository/internal/adapter/firestore/store_test.go":          true,
			"internal/business/team/internal/adapter/firestore/activation_test.go":           true,
			"internal/business/team/internal/adapter/firestore/assignment_lifecycle_test.go": true,
			"internal/business/team/internal/adapter/firestore/group_catalog_test.go":        true,
			"internal/business/wiki/internal/adapter/http/routes_test.go":                    true,
		},
		"object": {
			"internal/business/journal/internal/adapter/firestore/store_test.go":  true,
			"internal/business/project/internal/adapter/firestore/access_test.go": true,
		},
		"organization": {
			"internal/business/enterprise/internal/adapter/http/responses_test.go":           true,
			"internal/business/journal/internal/adapter/firestore/store_test.go":             true,
			"internal/business/membership/internal/adapter/firestore/invitations_test.go":    true,
			"internal/business/object/internal/adapter/firestore/store_test.go":              true,
			"internal/business/project/internal/adapter/firestore/access_test.go":            true,
			"internal/business/project/internal/adapter/firestore/browser_test.go":           true,
			"internal/business/project/internal/adapter/firestore/references_test.go":        true,
			"internal/business/repository/internal/adapter/firestore/store_test.go":          true,
			"internal/business/team/internal/adapter/firestore/activation_test.go":           true,
			"internal/business/team/internal/adapter/firestore/assignment_lifecycle_test.go": true,
			"internal/business/wiki/internal/adapter/http/routes_test.go":                    true,
		},
	}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if strings.HasPrefix(entry.Name(), ".") && path != root || entry.Name() == "node_modules" || entry.Name() == "vendor" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		source, businessSource := strings.CutPrefix(rel, "internal/business/")
		sourceModule, sourceFile, _ := strings.Cut(source, "/")
		contract := businessSource && !strings.Contains(sourceFile, "/") && !strings.HasSuffix(sourceFile, "_test.go")
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, spec := range file.Imports {
			dependency, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			if target, ok := strings.CutPrefix(dependency, business); ok {
				module, suffix, _ := strings.Cut(target, "/")
				if (suffix == "composition" || strings.HasPrefix(suffix, "composition/")) &&
					!strings.HasPrefix(rel, "internal/bootstrap/") && !compositionEntrypoints[module][rel] {
					t.Errorf("%s imports %s composition outside an approved entry point", rel, module)
				}
			}
			if contract && !allowedBusinessContractImport(business, sourceModule, dependency) {
				t.Errorf("%s imports %s from the %s business contract", rel, dependency, sourceModule)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func allowedBusinessContractImport(business, module, dependency string) bool {
	first, _, _ := strings.Cut(dependency, "/")
	if !strings.Contains(first, ".") {
		return true
	}
	target, local := strings.CutPrefix(dependency, business)
	if local && !strings.Contains(target, "/") && target != "internal" {
		return true
	}
	if module == "identity" && dependency == business+"identity/internal/domain" {
		return true
	}
	// Weather exposes a LINE handler and has no Go business consumer.
	return module == "weather" && (dependency == business+"weather/internal/adapter/cwa/forecast" ||
		dependency == business+"weather/internal/adapter/line/forecast" ||
		dependency == "github.com/963sup/line-mini-app-bot/internal/transport/line")
}
