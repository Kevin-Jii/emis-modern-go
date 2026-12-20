package nursingstore

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"emis-unified-go/internal/model"
)

// GetNursingManagementRecordForPrint 按记录标识（或入院评估的就诊号）
// 读取一条可打印护理记录，沿用列表/删除的项目隔离、资源谓词与数据
// 范围。recordID 与 emgSeq 都给时两者必须同时命中，防止拿 A 患者的
// 记录号配 B 患者的就诊号打印。未命中返回
// ErrNursingManagementRecordNotFound。
func (s *Store) GetNursingManagementRecordForPrint(
	ctx context.Context,
	projectID int64,
	user model.User,
	kind model.NursingManagementRecordKind,
	recordID, emgSeq int64,
) (model.NursingPrintRecord, error) {
	if projectID <= 0 || (recordID <= 0 && emgSeq <= 0) {
		return model.NursingPrintRecord{}, errors.New("project and record ID or emgSeq are required")
	}
	where, args, err := nursingManagementWhere(projectID, user, kind, model.NursingManagementQuery{EmgSeq: emgSeq}, recordID)
	if err != nil {
		return model.NursingPrintRecord{}, err
	}
	if recordID > 0 && emgSeq > 0 {
		// nursingManagementWhere 在 recordID 模式下不拼 emg_seq，这里补上交叉校验。
		where = append(where, "r.emg_seq=?")
		args = append(args, emgSeq)
	}
	query := "SELECT " + nursingManagementRecordSelect +
		" FROM nurse_workstation_records r WHERE " + strings.Join(where, " AND ") +
		" ORDER BY r.occurred_at DESC, r.record_id DESC LIMIT 1"
	record, err := scanNursingManagementRecord(s.db.QueryRowContext(ctx, query, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return model.NursingPrintRecord{}, ErrNursingManagementRecordNotFound
	}
	if err != nil {
		return model.NursingPrintRecord{}, err
	}
	return model.NursingPrintRecord{
		RecordID: record.RecordID, ProjectID: record.ProjectID, RecordType: record.RecordType,
		EmgSeq: record.EmgSeq, PatientID: record.PatientID, VisitCard: record.VisitCard,
		PatientName: record.PatientName, BusinessNo: record.BusinessNo,
		OccurredAt: record.OccurredAt, State: record.State, Fields: record.Fields,
		DepartmentID: record.DepartmentID, OwnerUserID: record.OwnerUserID, Version: record.Version,
	}, nil
}
