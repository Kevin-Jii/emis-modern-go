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
		filepath.Join("..", "..", "migrations", "forms", "001_baseline.sql"),
	} {
		if _, err := os.Stat(rel); err != nil {
			t.Errorf("missing independent migration baseline %s: %v", rel, err)
		}
	}
}

// emergencyPackagePrefixes 是急诊域包的目录名前缀（微服务拆分 2e）。
// 用前缀匹配使新增的同域包（如 equipmentfoo）自动纳入边界约束。
var emergencyPackagePrefixes = []string{
	"equipment", "triage", "registration", "workstation", "document",
	"patient", "personnel", "nursing", "room", "coordination",
	"timeline", "quality", "thirdpartyapi", "basedata", "notification",
	"application",
}

func hasAnyPrefix(name string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

func isEmergencyPackage(name string) bool {
	return hasAnyPrefix(name, emergencyPackagePrefixes)
}

// businessDomain 返回业务服务包所属域（firstaid/aesthetic/forms），
// 非业务服务包返回空字符串。
func businessDomain(name string) string {
	for _, domain := range []string{"firstaid", "aesthetic", "forms"} {
		if strings.HasPrefix(name, domain) {
			return domain
		}
	}
	return ""
}

// forbiddenImport 返回 source 包 import imported 时违反的边界规则说明，
// 合规时返回空字符串。规则（微服务拆分 2e）：
//   - 急救/医美/动态表单包不得 import 平台装配与巨型存储（httpapi/store）、
//     平台签名私钥代码（platformauth）、任何急诊域包及对方业务包；
//   - 急诊域包不得 import httpapi/store/platformauth 与急救/医美/动态表单包；
//   - identity/config 作为共享契约不得反向依赖 httpapi/store
//     （config 目前仍 import platformauth 做签名私钥校验，本批不断此条）。
func forbiddenImport(source, imported string) string {
	switch {
	case businessDomain(source) != "":
		switch {
		case imported == "httpapi" || imported == "store" || imported == "platformauth":
			return "业务服务包不得 import 平台装配/存储/签名私钥包"
		case isEmergencyPackage(imported):
			return "业务服务包不得 import 急诊域包"
		case businessDomain(imported) != "" && businessDomain(imported) != businessDomain(source):
			return "业务服务包不得 import 其他业务服务包"
		}
	case isEmergencyPackage(source):
		switch {
		case imported == "httpapi" || imported == "store" || imported == "platformauth":
			return "急诊域包不得 import 平台装配/存储/签名私钥包"
		case businessDomain(imported) != "":
			return "急诊域包不得 import 急救/医美/动态表单包"
		}
	case source == "identity" || source == "config":
		if imported == "httpapi" || imported == "store" {
			return "共享契约包不得反向依赖平台装配/存储"
		}
	}
	return ""
}

// TestServicePackageBoundaries 解析 internal 下各包非测试 Go 文件的 import，
// 断言跨服务边界不被突破；违规时指出文件与违规 import。
func TestServicePackageBoundaries(t *testing.T) {
	const modulePrefix = "emis-unified-go/internal/"
	seenSources := map[string]bool{}
	seenEmergencyPrefixes := map[string]bool{}

	err := filepath.WalkDir("..", func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel("..", path)
		if err != nil {
			return err
		}
		source := strings.Split(rel, string(filepath.Separator))[0]
		seenSources[source] = true
		for _, prefix := range emergencyPackagePrefixes {
			if strings.HasPrefix(source, prefix) {
				seenEmergencyPrefixes[prefix] = true
			}
		}

		fileSet := token.NewFileSet()
		file, err := parser.ParseFile(fileSet, path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, spec := range file.Imports {
			importPath := strings.Trim(spec.Path.Value, `"`)
			if !strings.HasPrefix(importPath, modulePrefix) {
				continue
			}
			imported := strings.Split(strings.TrimPrefix(importPath, modulePrefix), "/")[0]
			if reason := forbiddenImport(source, imported); reason != "" {
				t.Errorf("%s: forbidden import %q (%s -> %s): %s",
					path, importPath, source, imported, reason)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// 防止包改名/搬迁后规则静默失效：关键源包与每个急诊前缀都必须被扫到。
	for _, source := range []string{
		"firstaid", "firstaidapi", "firstaidstore",
		"aesthetic", "aestheticapi", "aestheticstore",
		"forms", "formsapi", "formsstore",
		"identity", "config",
	} {
		if !seenSources[source] {
			t.Errorf("boundary scan did not cover package internal/%s", source)
		}
	}
	for _, prefix := range emergencyPackagePrefixes {
		if !seenEmergencyPrefixes[prefix] {
			t.Errorf("boundary scan found no emergency package with prefix %q", prefix)
		}
	}
}
