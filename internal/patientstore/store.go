// Package patientstore 是患者域的持久化实现（第 2b 步自
// internal/store 搬出），实现 patientapi.Store 接口。
package patientstore

import (
	"context"
	"database/sql"
	"sort"
	"strings"

	"emis-unified-go/internal/domainerr"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/roomstore"
)

var (
	ErrNotFound     = domainerr.ErrNotFound
	ErrConflict     = domainerr.ErrConflict
	ErrAccessDenied = domainerr.ErrAccessDenied
)

// 床位错误唯一定义在 roomstore，此处别名引用保证 errors.Is 身份一致
// （患者转归分配床位时返回，patientapi 按此身份映射状态码）。
var (
	ErrRoomObservationBedOccupied     = roomstore.ErrRoomObservationBedOccupied
	ErrRoomObservationBedTypeMismatch = roomstore.ErrRoomObservationBedTypeMismatch
)

// DictionaryStore 是健康宣教目录依赖的登记字典查询面，由 registrationstore 实现。
type DictionaryStore interface {
	ListRegistrationEditDictionaries(ctx context.Context, projectID int64, typeCode string) (map[string][]model.RegistrationEditDictionaryItem, error)
}

// NurseRecordStore 是打印任务依赖的护士记录查询面，由 workstationstore 实现。
type NurseRecordStore interface {
	ListNurseRecords(ctx context.Context, projectID int64, user model.User, query model.NurseRecordQuery) (model.NurseRecordPage, error)
}

type Store struct {
	db           *sql.DB
	dictionaries DictionaryStore
	nurseRecords NurseRecordStore
}

func New(db *sql.DB, dictionaries DictionaryStore, nurseRecords NurseRecordStore) *Store {
	return &Store{db: db, dictionaries: dictionaries, nurseRecords: nurseRecords}
}

type sqlExecutor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// 与 internal/store 同名 helper 保持一致（域拆分过渡期各包一份）。
// 与 registrationstore 同名 helper 保持一致（域拆分过渡期各包一份）。
func registrationScope(user model.User, projectID int64, alias string) (string, []any) {
	if user.ProjectAdmins[0] || user.ProjectAdmins[projectID] {
		return "", nil
	}
	grants := user.ProjectDataScopes[projectID]
	if len(grants) == 0 {
		return "1=0", nil
	}
	prefix := ""
	if alias != "" {
		prefix = alias + "."
	}
	clauses := make([]string, 0)
	args := make([]any, 0)
	for _, grant := range grants {
		switch grant.Scope {
		case "ALL":
			return "", nil
		case "SELF":
			clauses, args = append(clauses, prefix+"owner_user_id=?"), append(args, user.ID)
		case "DEPARTMENT", "DEPARTMENT_TREE", "CUSTOM":
			if len(grant.DepartmentIDs) == 0 {
				continue
			}
			placeholders := make([]string, len(grant.DepartmentIDs))
			for index, departmentID := range grant.DepartmentIDs {
				placeholders[index] = "?"
				args = append(args, departmentID)
			}
			clauses = append(clauses, prefix+"department_id IN ("+strings.Join(placeholders, ",")+")")
		}
	}
	if len(clauses) == 0 {
		return "1=0", nil
	}
	return "(" + strings.Join(clauses, " OR ") + ")", args
}

type roomObservationBedRecord struct {
	BedID      int64
	ProjectID  int64
	BedNum     string
	BedPlace   string
	BedType    string
	OrderNum   int
	EmgSeq     sql.NullInt64
	AssignedAt sql.NullString
	Version    int64
}

// lockedRoomObservationBeds 执行抢救留观床位，并保持调用方约定的输入、输出和错误边界。
func lockedRoomObservationBeds(ctx context.Context, tx *sql.Tx, projectID int64, bedIDs ...int64) (map[int64]roomObservationBedRecord, error) {
	bedIDs = uniquePositiveRoomObservationSequences(bedIDs)
	if len(bedIDs) == 0 {
		return nil, ErrNotFound
	}
	placeholders := make([]string, len(bedIDs))
	args := make([]any, 0, len(bedIDs)+1)
	args = append(args, projectID)
	for index, bedID := range bedIDs {
		placeholders[index] = "?"
		args = append(args, bedID)
	}
	rows, err := tx.QueryContext(ctx, `SELECT bed_id, project_id, bed_num, bed_place, bed_type, order_num,
		emg_seq, COALESCE(DATE_FORMAT(assigned_at, '%Y-%m-%d %H:%i:%s'), ''), version
		FROM room_observation_beds
		WHERE project_id=? AND status='ACTIVE' AND bed_id IN (`+strings.Join(placeholders, ",")+`)
		ORDER BY bed_id FOR UPDATE`, args...)
	if err != nil {
		return nil, err
	}
	result := make(map[int64]roomObservationBedRecord, len(bedIDs))
	for rows.Next() {
		var bed roomObservationBedRecord
		if err := rows.Scan(&bed.BedID, &bed.ProjectID, &bed.BedNum, &bed.BedPlace, &bed.BedType,
			&bed.OrderNum, &bed.EmgSeq, &bed.AssignedAt, &bed.Version); err != nil {
			_ = rows.Close()
			return nil, err
		}
		result[bed.BedID] = bed
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if len(result) != len(bedIDs) {
		return nil, ErrNotFound
	}
	return result, nil
}

// updateRoomObservationBedAssignment 更新抢救留观床位，并保持调用方约定的输入、输出和错误边界。
func updateRoomObservationBedAssignment(ctx context.Context, tx *sql.Tx, bed roomObservationBedRecord, emgSeq int64) error {
	var result sql.Result
	var err error
	if emgSeq > 0 {
		result, err = tx.ExecContext(ctx, `UPDATE room_observation_beds
			SET emg_seq=?, assigned_at=CURRENT_TIMESTAMP, version=version+1
			WHERE bed_id=? AND project_id=? AND status='ACTIVE' AND version=?`,
			emgSeq, bed.BedID, bed.ProjectID, bed.Version)
	} else {
		result, err = tx.ExecContext(ctx, `UPDATE room_observation_beds
			SET emg_seq=NULL, assigned_at=NULL, version=version+1
			WHERE bed_id=? AND project_id=? AND status='ACTIVE' AND version=?`,
			bed.BedID, bed.ProjectID, bed.Version)
	}
	if err != nil {
		return err
	}
	return requireRoomObservationRow(result)
}

// updateRoomObservationPatientBed 更新抢救留观患者床位，并保持调用方约定的输入、输出和错误边界。
func updateRoomObservationPatientBed(ctx context.Context, tx *sql.Tx, projectID, emgSeq int64, bed roomObservationBedRecord) error {
	column, ok := model.RoomObservationPatientBedColumn(bed.BedType)
	if !ok {
		return ErrRoomObservationBedTypeMismatch
	}
	var lqBedName, fssBedName, lgBedName, frlgBedName string
	switch column {
	case "lq_bed_nam":
		lqBedName = bed.BedNum
	case "fss_bed_nam":
		fssBedName = bed.BedNum
	case "lg_bed_nam":
		lgBedName = bed.BedNum
	case "frlg_bed_nam":
		frlgBedName = bed.BedNum
	}
	result, err := tx.ExecContext(ctx, `UPDATE patients
		SET lq_bed_nam=?, fss_bed_nam=?, lg_bed_nam=?, frlg_bed_nam=?, cy_bed='', bed_num=?, emg_bed=?
		WHERE project_id=? AND emg_seq=?`,
		lqBedName, fssBedName, lgBedName, frlgBedName, bed.BedNum, bed.BedNum, projectID, emgSeq)
	if err != nil {
		return err
	}
	return requireRoomObservationRow(result)
}

// requireRoomObservationRow 校验并取得抢救留观，并保持调用方约定的输入、输出和错误边界。
func requireRoomObservationRow(result sql.Result) error {
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return ErrConflict
	}
	return nil
}

// uniquePositiveRoomObservationSequences 执行抢救留观，并保持调用方约定的输入、输出和错误边界。
func uniquePositiveRoomObservationSequences(values []int64) []int64 {
	seen := make(map[int64]bool, len(values))
	result := make([]int64, 0, len(values))
	for _, value := range values {
		if value > 0 && !seen[value] {
			seen[value] = true
			result = append(result, value)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i] < result[j] })
	return result
}

func displayUserName(user model.User) string {
	if strings.TrimSpace(user.RealName) != "" {
		return strings.TrimSpace(user.RealName)
	}
	return strings.TrimSpace(user.Username)
}

func preTriageDictionaryLabel(ctx context.Context, tx *sql.Tx, projectID int64, code string, typeCodes []string) string {
	_ = ctx
	_ = tx
	_ = projectID
	_ = typeCodes
	return strings.TrimSpace(code)
}
