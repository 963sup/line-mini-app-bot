package architecture

import (
	"bytes"
	"encoding/json"
	"io"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// Go rejects cycles between packages. Two business modules can still form a
// cycle through different packages without the compiler reporting an error.
func TestBusinessModuleImportGraph(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "go", "list", "-json=ImportPath,Imports", "./internal/business/...")
	cmd.Dir = "../.."
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	const prefix = "github.com/963sup/line-mini-app-bot/internal/business/"
	module := func(path string) string {
		rest, ok := strings.CutPrefix(path, prefix)
		if !ok {
			return ""
		}
		name, _, _ := strings.Cut(rest, "/")
		return name
	}
	edges := map[string][]string{}
	public := map[string]bool{}
	type dependency struct{ from, to string }
	var imports []dependency
	packages := 0
	decoder := json.NewDecoder(bytes.NewReader(out))
	for {
		var pkg struct {
			ImportPath string
			Imports    []string
		}
		err := decoder.Decode(&pkg)
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		source := module(pkg.ImportPath)
		if source == "" {
			t.Fatalf("unexpected package %s", pkg.ImportPath)
		}
		packages++
		if pkg.ImportPath == prefix+source {
			public[source] = true
		}
		for _, path := range pkg.Imports {
			target := module(path)
			if target == "" || target == source {
				continue
			}
			if !slices.Contains(edges[source], target) {
				edges[source] = append(edges[source], target)
			}
			if path != prefix+target {
				imports = append(imports, dependency{pkg.ImportPath, path})
			}
		}
	}
	if packages == 0 {
		t.Fatal("no business packages found")
	}
	for _, dep := range imports {
		if target := module(dep.to); public[target] {
			t.Errorf("%s bypasses the public %s package with %s", dep.from, target, dep.to)
		}
	}
	if cycle := moduleCycle(edges); cycle != nil {
		t.Fatalf("business module import cycle: %s", strings.Join(cycle, " -> "))
	}
}

func moduleCycle(edges map[string][]string) []string {
	visited := map[string]bool{}
	var visit func(string, []string) []string
	visit = func(name string, path []string) []string {
		if start := slices.Index(path, name); start >= 0 {
			return append(path[start:], name)
		}
		if visited[name] {
			return nil
		}
		path = append(path, name)
		for _, dependency := range edges[name] {
			if cycle := visit(dependency, path); cycle != nil {
				return cycle
			}
		}
		visited[name] = true
		return nil
	}
	for name := range edges {
		if cycle := visit(name, nil); cycle != nil {
			return cycle
		}
	}
	return nil
}

func TestModuleCycleThroughDifferentPackages(t *testing.T) {
	edges := map[string][]string{"a": {"b"}, "b": {"c"}, "c": {"a"}}
	cycle := moduleCycle(edges)
	if len(cycle) != 4 || cycle[0] != cycle[3] {
		t.Fatalf("cycle = %v", cycle)
	}
}
