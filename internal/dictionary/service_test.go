// Package dictionary（字典）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：service_test.go
// 功能说明：验证服务的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package dictionary

import (
	"context"
	"reflect"
	"testing"
)

type repositoryStub struct {
	projectID int64
	typeCodes []string
	items     []Item
}

// ListDictionaryItems 查询字典，并保持调用方约定的输入、输出和错误边界。
func (r *repositoryStub) ListDictionaryItems(_ context.Context, projectID int64, typeCodes []string) ([]Item, error) {
	r.projectID = projectID
	r.typeCodes = append([]string(nil), typeCodes...)
	return r.items, nil
}

// TestNormalizeTypeCodesDeduplicatesAndSorts 验证编码排序的预期行为、异常边界和回归约束。
func TestNormalizeTypeCodesDeduplicatesAndSorts(t *testing.T) {
	typeCodes, err := NormalizeTypeCodes("CST_SEX_COD, CST_AGE_COD,CST_SEX_COD")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"CST_AGE_COD", "CST_SEX_COD"}
	if !reflect.DeepEqual(typeCodes, want) {
		t.Fatalf("unexpected type codes: %#v", typeCodes)
	}
}

// TestServiceListKeepsEmptyRequestedGroups 验证服务列表的预期行为、异常边界和回归约束。
func TestServiceListKeepsEmptyRequestedGroups(t *testing.T) {
	repository := &repositoryStub{items: []Item{{ProjectID: 12, TypeCode: "CST_SEX_COD", InfoCode: "1", Info: "女"}}}
	result, err := NewService(repository).List(context.Background(), 12, "CST_SEX_COD,CST_AGE_COD")
	if err != nil {
		t.Fatal(err)
	}
	if repository.projectID != 12 || len(result.ItemsByType["CST_SEX_COD"]) != 1 {
		t.Fatalf("repository scope or grouped items are wrong: %#v", result)
	}
	if items, exists := result.ItemsByType["CST_AGE_COD"]; !exists || items == nil || len(items) != 0 {
		t.Fatalf("empty requested group must be explicit: %#v", result.ItemsByType)
	}
}

// TestNormalizeTypeCodesRejectsDynamicSQLCharacters 验证编码动态SQL的预期行为、异常边界和回归约束。
func TestNormalizeTypeCodesRejectsDynamicSQLCharacters(t *testing.T) {
	if _, err := NormalizeTypeCodes("CST_SEX_COD') OR 1=1"); err == nil {
		t.Fatal("malformed dictionary type code must be rejected")
	}
}
