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
		{"consumer cannot import source persistence", "business/journal/adapter/firestore", "business/object/adapter/firestore", true},
		{"new domain cannot import another domain", "business/future/domain", "business/repository/domain/entity", true},
		{"new application cannot import another use case", "business/future/application", "business/project/application", true},
		{"existing unlisted domain cannot import another domain", "business/membership/domain", "business/organization/domain/entity", true},
		{"approved issue repository scope", "business/issue/domain/entity", "business/repository/domain/entity/labels", false},
		{"known package cannot add another context", "business/issue/domain/entity", "business/organization/domain/entity", true},
		{"new domain cannot import LINE identifiers", "business/future/domain", "platform/line/lineid", true},
		{"new attendance domain package follows domain boundary", "business/attendance/domain/calendar", "business/attendance/domain/valueobject", false},
		{"known core can use new domain package", "business/attendance/application/query", "business/attendance/domain/calendar", false},
		{"domain cannot use application", "business/attendance/domain/calendar", "business/attendance/application/query", true},
		{"same context remains local", "business/future/application", "business/future/domain", false},
		{"approved ownership member reference", "business/organization/application", "business/membership/domain", false},
		{"enterprise cannot borrow organization core errors", "business/enterprise/application/command", "business/organization/domain/entity", true},
		{"enterprise owns its operation errors", "business/enterprise/application/command", "business/enterprise/domain", false},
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
				boundaryViolation := strings.Contains(string(output), "unapproved cross-domain dependency") || strings.Contains(string(output), "imports outer layer")
				if err == nil || !boundaryViolation {
					t.Fatalf("expected boundary rejection, got %v:\n%s", err, output)
				}
			} else if err != nil {
				t.Fatalf("valid boundary rejected: %v\n%s", err, output)
			}
		})
	}
}
