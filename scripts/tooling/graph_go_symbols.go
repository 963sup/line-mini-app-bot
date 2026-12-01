// graph_go_symbols emits package-level Go declarations and type-resolved uses.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
)

type symbol struct {
	ID   string `json:"id"`
	File string `json:"file"`
	Name string `json:"name"`
	Line int    `json:"line"`
	Kind string `json:"kind"`
}

type reference struct {
	ID   string `json:"id"`
	File string `json:"file"`
	Line int    `json:"line"`
}

type result struct {
	Symbols    []symbol    `json:"symbols"`
	References []reference `json:"references"`
}

type listedPackage struct {
	Dir, ImportPath, Export string
	GoFiles                 []string
}

func packages() ([]listedPackage, error) {
	cmd := exec.Command("go", "list", "-deps", "-export", "-json", "./...")
	cmd.Stderr = os.Stderr
	data, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var packages []listedPackage
	decoder := json.NewDecoder(bytes.NewReader(data))
	for {
		var pkg listedPackage
		if err := decoder.Decode(&pkg); err != nil {
			if errors.Is(err, io.EOF) {
				return packages, nil
			}
			return nil, err
		}
		packages = append(packages, pkg)
	}
}

func scan(root string, input []string) (result, error) {
	out := result{Symbols: []symbol{}, References: []reference{}}
	allowed := make(map[string]bool, len(input))
	for _, name := range input {
		allowed[filepath.Join(root, name)] = true
	}
	pkgs, err := packages()
	if err != nil {
		return out, err
	}
	exports := make(map[string]string, len(pkgs))
	for _, pkg := range pkgs {
		exports[pkg.ImportPath] = pkg.Export
	}
	for _, pkg := range pkgs {
		hasSource := false
		for _, name := range pkg.GoFiles {
			hasSource = hasSource || allowed[filepath.Join(pkg.Dir, name)]
		}
		if !hasSource {
			continue
		}
		fset := token.NewFileSet()
		var files []*ast.File
		for _, name := range pkg.GoFiles {
			file, err := parser.ParseFile(fset, filepath.Join(pkg.Dir, name), nil, parser.SkipObjectResolution)
			if err != nil {
				return out, err
			}
			files = append(files, file)
		}
		info := types.Info{Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}}
		config := types.Config{Importer: importer.ForCompiler(fset, "gc", func(path string) (io.ReadCloser, error) {
			return os.Open(exports[path])
		})}
		if _, err := config.Check(pkg.ImportPath, fset, files, &info); err != nil {
			return out, err
		}
		for ident, obj := range info.Defs {
			id, kind := symbolID(obj)
			pos := fset.Position(ident.Pos())
			if id != "" && allowed[pos.Filename] {
				rel, err := filepath.Rel(root, pos.Filename)
				if err != nil {
					return out, err
				}
				out.Symbols = append(out.Symbols, symbol{id, filepath.ToSlash(rel), ident.Name, pos.Line, kind})
			}
		}
		for ident, obj := range info.Uses {
			id, _ := symbolID(obj)
			pos := fset.Position(ident.Pos())
			if id != "" && allowed[pos.Filename] {
				rel, err := filepath.Rel(root, pos.Filename)
				if err != nil {
					return out, err
				}
				out.References = append(out.References, reference{id, filepath.ToSlash(rel), pos.Line})
			}
		}
	}
	return out, nil
}

func symbolID(obj types.Object) (string, string) {
	if obj == nil || obj.Pkg() == nil || obj.Parent() != obj.Pkg().Scope() {
		return "", ""
	}
	id := obj.Pkg().Path() + "." + obj.Name()
	switch obj.(type) {
	case *types.Var:
		return id, "variable"
	case *types.Const:
		return id, "constant"
	default:
		return "", ""
	}
}

func run() error {
	var input []string
	if err := json.NewDecoder(os.Stdin).Decode(&input); err != nil {
		return err
	}
	out, err := scan(os.Args[1], input)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(out)
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
