package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFirstAidHTTPUsesApplicationService(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("..", "httpapi", "first_aid*.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		if filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
			continue
		}
		fileSet := token.NewFileSet()
		file, err := parser.ParseFile(fileSet, path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			selector, ok := node.(*ast.SelectorExpr)
			if !ok || selector.Sel.Name != "store" {
				return true
			}
			receiver, ok := selector.X.(*ast.Ident)
			if ok && receiver.Name == "s" {
				t.Errorf("%s bypasses the first-aid application service at %s", filepath.Base(path), fileSet.Position(selector.Pos()))
			}
			return true
		})
	}
}

func TestIndependentMigrationDirectoriesExist(t *testing.T) {
	for _, rel := range []string{
		filepath.Join("..", "..", "migrations", "emergency", "001_baseline.sql"),
		filepath.Join("..", "..", "migrations", "firstaid", "001_baseline.sql"),
		filepath.Join("..", "..", "migrations", "aesthetic", "001_baseline.sql"),
	} {
		if _, err := os.Stat(rel); err != nil {
			t.Errorf("missing independent migration baseline %s: %v", rel, err)
		}
	}
}
