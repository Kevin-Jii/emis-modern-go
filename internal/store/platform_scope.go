package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"emis-unified-go/internal/campusctx"
)

// 三期平台数据隔离（迁移 090）：知识库/手术·疾病字典、药品、文件、
// 配置、数据字典按当前项目+当前院区单独数据。口径：
//   - project_id/campus_id 为 0 = 全项目/全院通用，存量零回填、对各
//     项目各院区可见（通用回退）；非 0 只对该项目/院区可见。
//   - 无院区上下文（旧入口/未声明且无归属）不收窄，保持旧行为；
//     汇总声明经 campus:summary:read 校验注入 SummaryAuthorized 后
//     不收窄（campusctx.FilterWithoutUser）。
//   - 迁移 090 未跑（无 campus_id 列）整体降级不收窄/不落章，旧库不报错。

// platformScopedTables 是带 project_id+campus_id 维度的平台表及其主键列。
var platformScopedTables = map[string]string{
	"dict_types":                  "dict_id",
	"dict_data":                   "dict_code",
	"configs":                     "config_id",
	"files":                       "file_id",
	"medications":                 "medication_id",
	"knowledge_bases":             "knowledge_base_id",
	"knowledge_base_nodes":        "node_id",
	"knowledge_base_node_options": "option_id",
	"project_dictionary_types":    "dictionary_type_id",
	"project_dictionary_items":    "dictionary_item_id",
	"department_knowledge_bases":  "knowledge_base_id",
}

// platformResourceTable 管理资源 -> 平台表（隔离范围内的资源）。
var platformResourceTable = map[string]string{
	"dictionaries":     "dict_types",
	"dictionary-items": "dict_data",
	"configs":          "configs",
	"files":            "files",
	"medications":      "medications",
}

// platformScopeProjectID 从管理端 values 取当前项目（projectId/project_id）。
func platformScopeProjectID(values map[string]string) int64 {
	if id := intValue(values["projectId"]); id > 0 {
		return id
	}
	return intValue(values["project_id"])
}

// platformRowVisible 判断一行（project_id/campus_id 原始值，缺失按 0）
// 在当前项目+当前院区下是否可见。projectID<=0 不按项目收窄；
// strictProject=true 时行项目必须等于当前项目（药品：项目专属无通用行），
// 否则行项目为 0（通用）或等于当前项目均可见。
func platformRowVisible(rowProjectID, rowCampusID, projectID, campusID int64, narrowing, strictProject bool) bool {
	if projectID > 0 {
		if strictProject {
			if rowProjectID != projectID {
				return false
			}
		} else if rowProjectID != 0 && rowProjectID != projectID {
			return false
		}
	}
	if narrowing && rowCampusID != 0 && rowCampusID != campusID {
		return false
	}
	return true
}

// stampPlatformRow 给刚写入的行落章当前项目/院区：只填 0、永不覆盖
// 已有归属。projectID<=0 时只落院区；当前院区为 0 只落项目；
// 迁移 090 未跑为 no-op。应在与 INSERT 同一事务内调用。
func stampPlatformRow(ctx context.Context, executor sqlExecutor, table string, id int64, projectID int64) error {
	idColumn, ok := platformScopedTables[table]
	if !ok || id <= 0 || executor == nil {
		return nil
	}
	if !campusctx.ColumnExists(ctx, executor, table) {
		return nil
	}
	campusID := campusctx.CampusID(ctx)
	if campusID > 0 {
		if _, err := executor.ExecContext(ctx,
			"UPDATE "+table+" SET campus_id=? WHERE "+idColumn+"=? AND campus_id=0", campusID, id); err != nil {
			return err
		}
	}
	if projectID > 0 && campusctx.ColumnExistsNamed(ctx, executor, table, "project_id") {
		// files.project_id 可空：NULL 与 0 同为未归属，一并落章。
		if _, err := executor.ExecContext(ctx,
			"UPDATE "+table+" SET project_id=? WHERE "+idColumn+"=? AND COALESCE(project_id,0)=0", projectID, id); err != nil {
			return err
		}
	}
	return nil
}

// ensurePlatformRowVisible 校验目标行在当前项目+当前院区下可见，
// 用于详情/更新/删除防串项目串院区：不可见返回 ErrNotFound
// （与不存在同形）。行不存在、无上下文收窄、迁移未跑时返回 nil，
// 交由原查询报不存在。
func ensurePlatformRowVisible(ctx context.Context, queryer sqlExecutor, table string, id, projectID int64, strictProject bool) error {
	idColumn, ok := platformScopedTables[table]
	if !ok || id <= 0 || queryer == nil {
		return nil
	}
	campusID, narrowing := campusctx.FilterWithoutUser(ctx)
	if projectID <= 0 && !narrowing {
		return nil
	}
	if !campusctx.ColumnExists(ctx, queryer, table) {
		return nil
	}
	var rowProjectID, rowCampusID sql.NullInt64
	err := queryer.QueryRowContext(ctx,
		"SELECT project_id, campus_id FROM "+table+" WHERE "+idColumn+"=? LIMIT 1", id).
		Scan(&rowProjectID, &rowCampusID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if !platformRowVisible(rowProjectID.Int64, rowCampusID.Int64, projectID, campusID, narrowing, strictProject) {
		return ErrNotFound
	}
	return nil
}

// ensurePlatformResourceVisible 是管理资源形态的可见性校验。
func ensurePlatformResourceVisible(ctx context.Context, queryer sqlExecutor, resource string, id int64, values map[string]string) error {
	table, ok := platformResourceTable[resource]
	if !ok {
		return nil
	}
	projectID := platformScopeProjectID(values)
	if projectID <= 0 {
		if scope, ok := campusctx.FromContext(ctx); ok {
			projectID = scope.ProjectID
		}
	}
	return ensurePlatformRowVisible(ctx, queryer, table, id, projectID, resource == "medications")
}

// filterPlatformRows 按当前项目+当前院区过滤管理端列表行（行须含
// project_id/campus_id 列，缺失按 0=通用处理，迁移未跑时不误杀）。
func filterPlatformRows(ctx context.Context, table string, rows []map[string]any, projectID int64) []map[string]any {
	campusID, narrowing := campusctx.FilterWithoutUser(ctx)
	if projectID <= 0 && !narrowing {
		return rows
	}
	strictProject := table == "medications"
	filtered := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		if platformRowVisible(intValue(fmt.Sprint(row["project_id"])), intValue(fmt.Sprint(row["campus_id"])),
			projectID, campusID, narrowing, strictProject) {
			filtered = append(filtered, row)
		}
	}
	return filtered
}

// platformScopeClause 生成列表查询的项目+院区收窄条件（SQL 形态，
// 供知识库/文件/项目字典等已有 project_id 过滤的查询追加院区条件）。
// 返回空条件表示不收窄（无上下文/汇总放行/迁移未跑）。
func platformScopeClause(ctx context.Context, queryer sqlExecutor, table, alias string) (string, []any) {
	campusID, narrowing := campusctx.FilterWithoutUser(ctx)
	if !narrowing {
		return "", nil
	}
	return campusctx.WhereClause(ctx, queryer, table, alias, campusID, true)
}

// appendPlatformScopeWhere 把院区收窄条件追加进 where/args 切片。
func appendPlatformScopeWhere(ctx context.Context, queryer sqlExecutor, table, alias string, where *[]string, args *[]any) {
	campusID, narrowing := campusctx.FilterWithoutUser(ctx)
	campusctx.AppendWhere(ctx, queryer, table, alias, campusID, narrowing, where, args)
}

// dictTypeScope 读字典类型的 project/campus 归属（迁移未跑返回 0,0,false）。
func dictTypeScope(ctx context.Context, queryer sqlExecutor, dictID int64) (projectID, campusID int64, scoped bool) {
	if !campusctx.ColumnExists(ctx, queryer, "dict_types") {
		return 0, 0, false
	}
	var p, c sql.NullInt64
	if err := queryer.QueryRowContext(ctx,
		`SELECT project_id, campus_id FROM dict_types WHERE dict_id=? LIMIT 1`, dictID).Scan(&p, &c); err != nil {
		return 0, 0, false
	}
	return p.Int64, c.Int64, true
}

// renameDictDataTypeScoped 字典类型改名时只级联同项目同院区的字典数据，
// 避免改一处串改其他项目/院区的同名类型数据；迁移未跑保持旧全量级联。
func renameDictDataTypeScoped(ctx context.Context, executor sqlExecutor, dictID int64, previousType, dictType string) error {
	projectID, campusID, scoped := dictTypeScope(ctx, executor, dictID)
	if !scoped {
		_, err := executor.ExecContext(ctx, `UPDATE dict_data SET dict_type=? WHERE dict_type=?`, dictType, previousType)
		return err
	}
	_, err := executor.ExecContext(ctx,
		`UPDATE dict_data SET dict_type=? WHERE dict_type=? AND project_id=? AND campus_id=?`,
		dictType, previousType, projectID, campusID)
	return err
}

// deleteDictDataByTypeScoped 删字典类型时只级联同项目同院区的字典数据。
func deleteDictDataByTypeScoped(ctx context.Context, executor sqlExecutor, dictID int64, dictType string) error {
	projectID, campusID, scoped := dictTypeScope(ctx, executor, dictID)
	if !scoped {
		_, err := executor.ExecContext(ctx, `DELETE FROM dict_data WHERE dict_type=?`, dictType)
		return err
	}
	_, err := executor.ExecContext(ctx,
		`DELETE FROM dict_data WHERE dict_type=? AND project_id=? AND campus_id=?`,
		dictType, projectID, campusID)
	return err
}
