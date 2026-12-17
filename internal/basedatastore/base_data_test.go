// Package store（存储）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：base_data_test.go
// 功能说明：验证基础数据的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package basedatastore

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"emis-unified-go/internal/model"
)

// TestBaseDataMigrationDefinesMetadataWhitelistWithoutBusinessSeeds 验证基础数据库迁移元数据业务的预期行为、异常边界和回归约束。
func TestBaseDataMigrationDefinesMetadataWhitelistWithoutBusinessSeeds(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "042_base_data.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"CREATE TABLE IF NOT EXISTS base_data_models",
		"CREATE TABLE IF NOT EXISTS base_data_model_fields",
		"CREATE TABLE IF NOT EXISTS base_data_records",
		"UNIQUE KEY uk_base_data_models_code (project_id, model_code)",
		"UNIQUE KEY uk_base_data_model_fields_code (project_id, model_id, field_code)",
		"version BIGINT NOT NULL DEFAULT 1",
		"data_json JSON NOT NULL",
		"created_by BIGINT NOT NULL DEFAULT 0",
		"updated_by BIGINT NOT NULL DEFAULT 0",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("base-data migration is missing %q", required)
		}
	}
	for _, forbidden := range []string{"INSERT INTO base_data_models", "INSERT INTO base_data_records"} {
		if strings.Contains(sqlText, forbidden) {
			t.Fatalf("base-data migration must not seed synthetic business data: %q", forbidden)
		}
	}
}

// TestBaseDataListWhereUsesOnlyMetadataApprovedBoundJSONPaths 验证基础数据列表筛选条件元数据JSON的预期行为、异常边界和回归约束。
func TestBaseDataListWhereUsesOnlyMetadataApprovedBoundJSONPaths(t *testing.T) {
	metadata := model.BaseDataModel{ID: 7, Fields: []model.BaseDataField{
		{Code: "display_name", DataType: "string", ListConditionType: "1"},
		{Code: "record_date", DataType: "date", ListConditionType: "3"},
	}}
	user := model.User{ProjectAdmins: map[int64]bool{12: true}}
	where, args, err := baseDataListWhere(metadata, 12, user, map[string]string{
		"display_name": "100%_safe", "record_date": "2026-07-01,2026-07-21",
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(where, "display_name") || strings.Contains(where, "record_date") || strings.Contains(where, "100%_safe") {
		t.Fatalf("metadata fields and values must be bound, not interpolated: %s", where)
	}
	wanted := []any{int64(12), int64(7), "$.display_name", `%100\%\_safe%`, "$.record_date", "2026-07-01", "2026-07-21"}
	if !reflect.DeepEqual(args, wanted) {
		t.Fatalf("unexpected bound arguments: %#v", args)
	}
	if _, _, err := baseDataListWhere(metadata, 12, user, map[string]string{"x') OR 1=1 --": "yes"}); !errors.Is(err, ErrBaseDataInvalidConditions) {
		t.Fatalf("unknown condition must be rejected before SQL execution: %v", err)
	}
}

// TestNormalizeBaseDataPayloadEnforcesFieldAndTypeWhitelist 验证基础数据字段的预期行为、异常边界和回归约束。
func TestNormalizeBaseDataPayloadEnforcesFieldAndTypeWhitelist(t *testing.T) {
	metadata := model.BaseDataModel{Fields: []model.BaseDataField{
		{Code: "title", DataType: "string", Required: true, Writable: true},
		{Code: "quantity", DataType: "integer", Writable: true},
		{Code: "server_value", DataType: "string", Writable: false},
	}}
	valid, err := normalizeBaseDataPayload(metadata, map[string]any{"title": "真实记录", "quantity": json.Number("2")})
	if err != nil || valid["title"] != "真实记录" {
		t.Fatalf("valid metadata payload was rejected: %#v %v", valid, err)
	}
	for _, payload := range []map[string]any{
		{"quantity": json.Number("2")},
		{"title": "真实记录", "quantity": json.Number("2.5")},
		{"title": "真实记录", "unknown": "value"},
		{"title": "真实记录", "server_value": "override"},
	} {
		if _, err := normalizeBaseDataPayload(metadata, payload); !errors.Is(err, ErrBaseDataInvalidPayload) {
			t.Fatalf("invalid payload escaped the metadata whitelist: %#v %v", payload, err)
		}
	}
}

// TestBaseDataScopeDoesNotReuseAnotherProjectsGrants 验证基础数据范围项目的预期行为、异常边界和回归约束。
func TestBaseDataScopeDoesNotReuseAnotherProjectsGrants(t *testing.T) {
	user := model.User{ID: 9, ProjectDataScopes: map[int64][]model.DataScopeGrant{
		12: {{Scope: "SELF"}, {Scope: "CUSTOM", DepartmentIDs: []int64{3, 5}}},
	}}
	clause, args := baseDataScopeClause(user, 12, "r")
	if !strings.Contains(clause, "r.owner_user_id=?") || !strings.Contains(clause, "r.department_id IN (?,?)") {
		t.Fatalf("expected self and department scope: %s", clause)
	}
	if !reflect.DeepEqual(args, []any{int64(9), int64(3), int64(5)}) {
		t.Fatalf("unexpected scope args: %#v", args)
	}
	denied, deniedArgs := baseDataScopeClause(user, 13, "r")
	if denied != "1=0" || len(deniedArgs) != 0 {
		t.Fatalf("another project must not inherit data scope: %s %#v", denied, deniedArgs)
	}
}

// TestBaseDataMetadataRejectsReservedAndUnsafeCodes 验证基础数据元数据编码的预期行为、异常边界和回归约束。
func TestBaseDataMetadataRejectsReservedAndUnsafeCodes(t *testing.T) {
	for _, field := range []model.BaseDataField{
		{Code: "ID", Name: "编号", DataType: "integer"},
		{Code: "modelCode", Name: "模型", DataType: "string"},
		{Code: "name;DROP_TABLE", Name: "非法", DataType: "string"},
	} {
		if validBaseDataField(field) {
			t.Fatalf("unsafe metadata field was accepted: %#v", field)
		}
	}
}
