package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestLINEFlexUsesAreDocumentedExceptions(t *testing.T) {
	policy, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "standards", "line_interactions.md"))
	if err != nil {
		t.Fatal(err)
	}
	allowed := map[string]bool{}
	_, exceptions, ok := strings.Cut(string(policy), "\n## Flex 例外\n")
	if !ok {
		t.Fatal("missing Flex exception table")
	}
	exceptions, _, _ = strings.Cut(exceptions, "\n## ")
	for _, row := range strings.Split(exceptions, "\n") {
		if strings.HasPrefix(row, "| `business/") || strings.HasPrefix(row, "| `transport/") {
			fields := strings.Split(row, "`")
			if len(fields) >= 3 {
				allowed[fields[1]] = true
			}
		}
	}
	root := filepath.Join("..", "..", "internal")
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			name := ""
			if ok {
				name = fn.Name.Name
			}
			ast.Inspect(decl, func(node ast.Node) bool {
				literal, ok := node.(*ast.CompositeLit)
				if !ok {
					return true
				}
				selector, ok := literal.Type.(*ast.SelectorExpr)
				if ok && selector.Sel.Name == "FlexMessage" && !allowed[filepath.ToSlash(filepath.Dir(rel))+"."+name] {
					t.Errorf("%s: undocumented Flex message in %s", rel, name)
				}
				return true
			})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestLINEResponsibilitiesHaveSingleAuthorities(t *testing.T) {
	const module = "github.com/963sup/line-mini-app-bot/internal/"
	root := filepath.Join("..", "..", "internal")
	outbound := map[string]bool{
		"ReplyMessageWithHttpInfo": true, "PushMessageWithHttpInfo": true,
		"CreateRichMenu": true, "CreateRichMenuAlias": true, "DeleteRichMenu": true,
		"RichMenuBatchWithHttpInfo": true, "SetDefaultRichMenu": true,
		"SetRichMenuImage": true, "UpdateRichMenuAlias": true,
	}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		dir := filepath.ToSlash(filepath.Dir(rel))
		parts := strings.Split(dir, "/")
		parserNames := map[string]bool{}
		for _, spec := range file.Imports {
			dependency, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			if dependency == module+"transport/line" {
				alias := "line"
				if spec.Name != nil {
					alias = spec.Name.Name
				}
				parserNames[alias] = true
			}
			target := strings.TrimPrefix(dependency, module)
			if strings.HasPrefix(dir+"/", "platform/line/") && (strings.HasPrefix(target, "transport/") || strings.HasPrefix(target, "business/")) {
				t.Errorf("%s reverses the LINE platform dependency toward %s", rel, target)
			}
			if strings.HasPrefix(dir+"/", "transport/line/") && strings.HasPrefix(target, "business/") {
				t.Errorf("%s makes LINE transport depend on business code %s", rel, target)
			}
			if len(parts) >= 4 && parts[0] == "business" && parts[2] == "adapter" && parts[3] == "line" && strings.HasPrefix(target, "business/") {
				targetParts := strings.Split(target, "/")
				if len(targetParts) > 1 && targetParts[1] != parts[1] {
					t.Errorf("%s couples the %s LINE adapter to the %s context", rel, parts[1], targetParts[1])
				}
			}
		}
		parsed := map[ast.Expr]bool{}
		ast.Inspect(file, func(node ast.Node) bool {
			if field, ok := node.(*ast.SelectorExpr); ok && field.Sel.Name == "Data" {
				if owner, ok := field.X.(*ast.SelectorExpr); ok && owner.Sel.Name == "Postback" && !parsed[field] {
					t.Errorf("%s consumes raw postback data without the shared parser", rel)
				}
			}
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			selector, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if outbound[selector.Sel.Name] && !strings.HasPrefix(dir+"/", "platform/line/") {
				t.Errorf("%s performs LINE outbound operation %s outside platform/line", rel, selector.Sel.Name)
			}
			if ident, ok := selector.X.(*ast.Ident); ok && parserNames[ident.Name] && selector.Sel.Name == "ParsePostback" && len(call.Args) == 1 {
				parsed[call.Args[0]] = true
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
