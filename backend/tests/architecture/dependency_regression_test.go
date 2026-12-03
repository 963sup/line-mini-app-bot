package architecture

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Run the real scanner on a miniature repository, so a new core package cannot
// bypass the same boundary merely by being absent from the named package map.
func TestUnregisteredBusinessContextBoundaries(t *testing.T) {
	scanner, err := os.ReadFile("dependency_test.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, source, dependency string
		denied                   bool
	}{
		{"HTTP entry cannot import its own outgoing provider", "business/explore/internal/adapter/http", "business/explore/internal/adapter/cwa/forecast", true},
		{"new domain cannot import another domain", "business/future/internal/domain", "business/repository/internal/domain/entity", true},
		{"new application cannot import another use case", "business/future/internal/application", "business/project/internal/application", true},
		{"existing unlisted domain cannot import another domain", "business/membership/internal/domain", "business/organization/internal/domain/entity", true},
		{"wiki store port sees only repository content scope", "business/wiki/internal/application/port", "business/repository", false},
		{"wiki store port cannot import repository DTOs", "business/wiki/internal/application/port", "business/repository/internal/application/dto", true},
		{"wiki store port cannot import the repository aggregate", "business/wiki/internal/application/port", "business/repository/internal/domain/entity", true},
		{"approved issue label value", "business/issue/internal/domain/entity", "business/label", false},
		{"known package cannot add an unapproved public contract", "business/issue/internal/domain/entity", "business/organization", true},
		{"new domain cannot import LINE identifiers", "business/future/internal/domain", "platform/line/lineid", true},
		{"new attendance domain package follows domain boundary", "business/attendance/internal/domain/calendar", "business/attendance/internal/domain/valueobject", false},
		{"known core can use new domain package", "business/attendance/internal/application/query", "business/attendance/internal/domain/calendar", false},
		{"domain cannot use application", "business/attendance/internal/domain/calendar", "business/attendance/internal/application/query", true},
		{"same context remains local", "business/future/internal/application", "business/future/internal/domain", false},
		{"domain can use the shared browser integer limit", "business/future/internal/domain", "business/internal/number", false},
		{"new core package can use its own public contract", "business/future/internal/domain", "business/future", false},
		{"public contract can expose its own domain value", "business/future", "business/future/internal/domain", false},
		{"public contract cannot expose an application implementation", "business/future", "business/future/internal/application", true},
		{"public contract cannot import a foreign implementation", "business/future", "business/project/internal/domain", true},
		{"organization core takes owner qualification through a port", "business/organization/internal/application", "business/membership", true},
		{"enterprise cannot borrow organization core errors", "business/enterprise/internal/application/command", "business/organization/internal/domain/entity", true},
		{"enterprise owns its operation errors", "business/enterprise/internal/application/command", "business/enterprise/internal/domain", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			files := map[string][]byte{
				"go.mod":                                []byte("module boundary-fixture\n\ngo 1.27\n"),
				"tests/architecture/dependency_test.go": scanner,
				"internal/" + tc.source + "/probe.go":   []byte("package probe\nimport _ \"github.com/963sup/line-mini-app-bot/internal/" + tc.dependency + "\"\n"),
			}
			for path, content := range files {
				target := filepath.Join(root, path)
				if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(target, content, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.CommandContext(t.Context(), "go", "test", "-count=1", "-run", "^TestDependencyBoundaries$", "-skip", "^TestDependencyBoundaries$/^allowance_inventory$", ".")
			cmd.Dir = filepath.Join(root, "tests", "architecture")
			output, err := cmd.CombinedOutput()
			if tc.denied {
				boundaryViolation := strings.Contains(string(output), "constructs outgoing adapter") || strings.Contains(string(output), "imports outer layer") || strings.Contains(string(output), "imports non-core implementation")
				if err == nil || !boundaryViolation {
					t.Fatalf("expected boundary rejection, got %v:\n%s", err, output)
				}
			} else if err != nil {
				t.Fatalf("valid boundary rejected: %v\n%s", err, output)
			}
		})
	}
}

// Private Go packages are rejected by the compiler even outside the core scanner.
func TestBusinessInternalEnforcedByGo(t *testing.T) {
	root := t.TempDir()
	const module = "boundary-fixture"
	const private = "internal/business/repository/internal/"
	files := map[string]string{
		"go.mod":                                                        "module " + module + "\n\ngo 1.27\n",
		private + "adapter/firestore/store.go":                          "package firestore\n",
		private + "domain/entity/repository.go":                         "package entity\ntype Repository struct{}\n",
		"internal/business/repository/composition/probe.go":             "package composition\nimport _ \"" + module + "/" + private + "adapter/firestore\"\n",
		"internal/business/journal/internal/adapter/firestore/probe.go": "package firestore\nimport _ \"" + module + "/" + private + "adapter/firestore\"\n",
		"internal/business/issue/internal/adapter/http/probe.go":        "package httpadapter\nimport \"" + module + "/" + private + "domain/entity\"\nvar _ entity.Repository\n",
	}
	for path, content := range files {
		target := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	build := func(path string) (string, error) {
		cmd := exec.CommandContext(t.Context(), "go", "build", path)
		cmd.Dir = root
		output, err := cmd.CombinedOutput()
		return string(output), err
	}
	if output, err := build("./internal/business/repository/composition"); err != nil {
		t.Fatalf("the owning module cannot import its adapter: %v\n%s", err, output)
	}
	for _, path := range []string{
		"./internal/business/journal/internal/adapter/firestore",
		"./internal/business/issue/internal/adapter/http",
	} {
		output, err := build(path)
		if err == nil || !strings.Contains(output, "use of internal package "+module+"/"+private) {
			t.Fatalf("expected Go internal visibility to reject %s: %v\n%s", path, err, output)
		}
	}
}

func TestCollectionsHaveSingleOwners(t *testing.T) {
	root := t.TempDir()
	scanner, err := os.ReadFile("dependency_test.go")
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"go.mod":                                "module fixture\n\ngo 1.27\n",
		"tests/architecture/dependency_test.go": string(scanner),
		"cmd/group-binding-admin/main.go": `package main
func inspect(root client) { root.Collection("lineGroupSetupOperators") }
`,
		"internal/business/membership/internal/adapter/firestore/probe.go": `package membershipdb
func inspect(root client) { root.Collection("enterprises"); root.Collection("resourceMembershipStates") }
`,
		"internal/business/organization/internal/adapter/firestore/probe.go": `package organizationdb
func inspect(root client) { root.Collection("memberships"); root.Collection("enterpriseTeams"); root.Collection("objectTemplates") }
`,
	}
	for name, data := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.CommandContext(t.Context(), "go", "test", "-run", "^TestDependencyBoundaries$", "-skip", "allowance_inventory", ".")
	cmd.Dir = filepath.Join(root, "tests", "architecture")
	output, err := cmd.CombinedOutput()
	for _, violation := range []string{
		"cmd/group-binding-admin/main.go accesses lineGroupSetupOperators directly",
		"membership/internal/adapter/firestore/probe.go accesses enterprises directly",
		"membership/internal/adapter/firestore/probe.go accesses resourceMembershipStates directly",
		"organization/internal/adapter/firestore/probe.go accesses memberships directly",
		"organization/internal/adapter/firestore/probe.go accesses enterpriseTeams directly",
		"organization/internal/adapter/firestore/probe.go accesses objectTemplates directly",
	} {
		if err == nil || !strings.Contains(string(output), violation) {
			t.Errorf("expected %q, got %v: %s", violation, err, output)
		}
	}
}
