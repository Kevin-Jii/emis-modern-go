package campusctx

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
)

// 本文件是三期业务表 campus_id 的 SQL 收窄 helper，供各域 store 复用。
//
// 过滤口径：收窄时条件为 campus_id IN (0, 当前院区)。存量行
// campus_id=0（未归属、待回填）对各院区可见，避免回填完成前数据
// “消失”；其他院区的行立即不可见、不可改。回填完成后 0 只剩真正
// 全院通用数据，汇总查询显式包含并单列「未归属」（方案第 8 节）。
//
// 迁移兼容：三期迁移（业务表加 campus_id 列）未跑时，helper 先探
// information_schema，列不存在则整体降级为不收窄/不落章，旧库不
// 报错；探针不缓存，迁移跑完后无需重启即可生效。与一/二期
// “迁移未跑读降级”口径一致（internal/store/campus_scope.go）。
//
// 收窄判定由调用方给出 (campusID, narrowing)：
//   - store 持有 model.User 时用 authz.CampusFilter（汇总声明 +
//     campus:summary:read 权限才不收窄）；
//   - store 无 user（动态表单 records、医美 Actor 无权限集）时用
//     FilterWithoutUser：汇总只是请求声明、无从校验权限，不能凭
//     声明放行，故当前院区 >0 一律收窄。汇总入口若需覆盖这些域，
//     应由认证层把已授权的汇总结论注入 Scope 后再放行。

// FilterWithoutUser 是无 user 场景的收窄判定：当前院区 >0 即收窄，
// SummaryRequested 声明不放行（见文件头说明）。
func FilterWithoutUser(ctx context.Context) (campusID int64, narrowing bool) {
	scope, ok := FromContext(ctx)
	if !ok || scope.CampusID <= 0 || scope.SummaryAuthorized {
		return 0, false
	}
	return scope.CampusID, true
}

// clauseFor 生成收窄条件文本（纯函数，供 WhereClause 与测试复用）。
func clauseFor(campusID int64, narrowing bool, alias string) (string, []any) {
	if !narrowing || campusID <= 0 {
		return "", nil
	}
	prefix := ""
	if alias != "" {
		prefix = alias + "."
	}
	return prefix + "campus_id IN (0, ?)", []any{campusID}
}

var tableNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// Queryer 是探针/可见性查询需要的最小接口，*sql.DB 与 *sql.Tx 均满足。
type Queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Executor 是落章需要的最小接口，*sql.DB 与 *sql.Tx 均满足。
type Executor interface {
	Queryer
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// ColumnExists 探业务表是否已有 campus_id 列（三期迁移是否已跑）。
// 探针出错（权限/连接等）时返回 false 降级不收窄，避免旧库直接
// 报错；表名只接受内部常量形态，杜绝拼接注入。
// ColumnExistsNamed 探表是否有指定列（迁移兼容降级用，列名只接受内部常量形态）。
func ColumnExistsNamed(ctx context.Context, queryer Queryer, table, column string) bool {
	if queryer == nil || !tableNamePattern.MatchString(table) || !tableNamePattern.MatchString(column) {
		return false
	}
	var count int
	err := queryer.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM information_schema.columns
		 WHERE table_schema=DATABASE() AND table_name=? AND column_name=?`,
		table, column).Scan(&count)
	return err == nil && count > 0
}

func ColumnExists(ctx context.Context, queryer Queryer, table string) bool {
	if queryer == nil || !tableNamePattern.MatchString(table) {
		return false
	}
	var count int
	err := queryer.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM information_schema.columns
		 WHERE table_schema=DATABASE() AND table_name=? AND column_name='campus_id'`,
		table).Scan(&count)
	return err == nil && count > 0
}

// WhereClause 返回列表/统计查询的院区收窄条件与参数。不收窄、或表
// 尚无 campus_id 列（迁移未跑）时返回空条件，调用方原样拼接即可。
// alias 为空表示无表别名（如 FROM patients），否则传别名（如 "r"）。
func WhereClause(ctx context.Context, queryer Queryer, table, alias string, campusID int64, narrowing bool) (string, []any) {
	if !narrowing || campusID <= 0 || !ColumnExists(ctx, queryer, table) {
		return "", nil
	}
	return clauseFor(campusID, true, alias)
}

// AppendWhere 把院区收窄条件追加进既有 where/args 切片（列表查询常用形态）。
func AppendWhere(ctx context.Context, queryer Queryer, table, alias string, campusID int64, narrowing bool, where *[]string, args *[]any) {
	clause, clauseArgs := WhereClause(ctx, queryer, table, alias, campusID, narrowing)
	if clause == "" {
		return
	}
	*where = append(*where, clause)
	*args = append(*args, clauseArgs...)
}

// EnsureVisible 校验目标行在当前院区下可见，用于详情/更新/删除防串
// 院区：行属于其他院区时返回 notFound（与不存在同形，不泄露跨院区
// 数据存在性）。行不存在、不收窄、或表尚无 campus_id 列时返回 nil，
// 交由原查询报不存在。where 为不含 campus 条件的定位条件
// （如 "project_id=? AND patient_id=?"），只接受调用方内部常量与
// 占位符参数。campus_id 创建后不可变（无改归属入口），预检与后续
// 写入之间不存在归属被改的竞态；回填脚本改归属时应避开业务高峰。
func EnsureVisible(ctx context.Context, queryer Queryer, notFound error, table string, campusID int64, narrowing bool, where string, args ...any) error {
	if !narrowing || campusID <= 0 {
		return nil
	}
	if !ColumnExists(ctx, queryer, table) {
		return nil
	}
	var rowCampusID int64
	err := queryer.QueryRowContext(ctx,
		"SELECT campus_id FROM "+table+" WHERE "+where+" LIMIT 1", args...).Scan(&rowCampusID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if rowCampusID != 0 && rowCampusID != campusID {
		return notFound
	}
	return nil
}

// Stamp 给刚写入（或 upsert 后仍未归属）的行落章当前院区：
// UPDATE <table> SET campus_id=? WHERE (<where>) AND campus_id=0。
// 只填 0、永不覆盖已有归属，避免导入/upsert 把他院数据改归本院；
// 汇总视角写入同样落当前院区。当前院区为 0（未声明/不限）、或表
// 尚无 campus_id 列（迁移未跑）时为 no-op 不报错，行保持默认 0，
// 待迁移+回填归属。应在与 INSERT 同一事务内调用。
func Stamp(ctx context.Context, executor Executor, table, where string, args ...any) error {
	campusID := CampusID(ctx)
	if campusID <= 0 || executor == nil {
		return nil
	}
	if !ColumnExists(ctx, executor, table) {
		return nil
	}
	updateArgs := make([]any, 0, len(args)+1)
	updateArgs = append(updateArgs, campusID)
	updateArgs = append(updateArgs, args...)
	_, err := executor.ExecContext(ctx,
		"UPDATE "+table+" SET campus_id=? WHERE ("+where+") AND campus_id=0", updateArgs...)
	return err
}
