package architecture

import (
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// Every implementation package of a migrated module must live under internal,
// including packages that do not yet have a caller outside that module.
func TestPublicModuleBoundaries(t *testing.T) {
	for _, name := range []string{"topic", "weather"} {
		t.Run(name, func(t *testing.T) {
			root := filepath.Join("..", "..", "internal", "business", name)
			hasPublicPackage := false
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
				if filepath.Dir(path) == root {
					hasPublicPackage = true
				} else {
					t.Errorf("%s exposes another importable package", path)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if !hasPublicPackage {
				t.Fatal("missing public module package")
			}
		})
	}
}
