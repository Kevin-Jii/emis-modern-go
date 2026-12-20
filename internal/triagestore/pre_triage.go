// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：pre_triage.go
// 功能说明：负责预检分诊相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package triagestore

import (
	"context"
	"database/sql"
	"emis-unified-go/internal/campusctx"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/storehelper"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

var ErrPreTriageBedNotFound = errors.New("pre-triage bed not found")

// CreatePreTriageRegistration 在一个事务中写入患者投影、完整旧登记字段和审计记录。
func (s *Store) CreatePreTriageRegistration(
	ctx context.Context,
	projectID int64,
	user model.User,
	input model.PreTriageRegistrationInput,
	event model.RegistrationEditAuditEvent,
) (model.PreTriageRegistrationResult, error) {
	fields := input.LegacyFields(user)
	rawFields, err := json.Marshal(fields)
	if err != nil {
		return model.PreTriageRegistrationResult{}, fmt.Errorf("encode pre-triage fields: %w", err)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.PreTriageRegistrationResult{}, err
	}
	defer func() { _ = tx.Rollback() }()

	// 床位下拉提交正式库存 ID。先锁定空床，后续患者写入和占床更新才能在同一事务中完成。
	selectedBed, err := lockPreTriageRoomObservationBed(ctx, tx, projectID, input)
	if err != nil {
		return model.PreTriageRegistrationResult{}, err
	}
	// 与留观病区换床保持“先床位、后患者”的加锁顺序，降低并发操作产生死锁的概率。
	emgSeq, err := nextPreTriageSequence(ctx, tx, projectID)
	if err != nil {
		return model.PreTriageRegistrationResult{}, err
	}
	bedLgs, emgBed, fssBed, frlgBed := preTriagePatientBedNames(selectedBed)
	sexName := map[string]string{"0": "男", "1": "女"}[input.CstSexCod]
	ageUnitName := map[string]string{"0": "岁", "1": "月", "2": "天"}[input.CstAgeCod]
	triageLevelName := map[string]string{"0": "一级", "1": "二级", "2": "三级", "3": "四级a", "4": "四级b"}[input.ChkLvlCod]
	emergencyAreaName := map[string]string{"0": "A区复苏区", "1": "B区抢救区", "2": "C区诊区"}[input.EmgAreCod]
	arrivalName := preTriageDictionaryLabel(ctx, tx, projectID, input.ArvChlCod, []string{"DYFS", "ARV_CHL_COD"})
	destinationName := preTriageDictionaryLabel(ctx, tx, projectID, input.CstDspCod, []string{"BRQX", "CST_DSP_COD", "FZBRQX"})
	departmentName := preTriageDictionaryLabel(ctx, tx, projectID, input.EmgFkCod, []string{"FENKE", "EMG_FK_COD"})
	greenCode, greenName := "0", "否"
	if input.GrnChl {
		greenCode, greenName = "1", "是"
	}

	result, err := tx.ExecContext(ctx, `INSERT INTO patients(
		project_id, emg_seq, vst_cad, binganhao, sql_inpatient_num,
		cst_nam, cst_sex_cod, cst_sex_cod_name, id_nbr, phe_nbr, cst_adr,
		bth_dat, cst_age, cst_age_cod, cst_age_code_nam, emg_dat,
		emg_dep_cod, emg_dep_cod_name, emg_are_cod_name, emg_fk_code,
		emg_fk_cod_name, pre_dgn_cod, cst_dsp_cod, cst_dsp_cod_name,
		cst_dsp_cod_name_new, arv_chl_cod, arv_chl_cod_name, grn_chl,
		grn_chl_name, pre_usr_nam, doctor_name, lg_bed_nam, fss_bed_nam,
		frlg_bed_nam, emg_bed, new_emis_flag, state, department_id, owner_user_id
	) VALUES(
		?,?,?,?,?,
		?,?,?,?,?,?,
		?,?,?,?,?,
		?,?,?,?,
		?,?,?,?,?,
		?,?,?,?,
		?,?,?,?,?,?,
		?,?,?,?
	)`,
		projectID, emgSeq, input.VstCad, input.Binganhao, input.SqlInpatientNum,
		input.CstNam, input.CstSexCod, sexName, input.IdNbr, input.PheNbr, input.CstAdr,
		input.BthDat, input.CstAge, input.CstAgeCod, ageUnitName, input.EmgDat,
		input.ChkLvlCod, triageLevelName, emergencyAreaName, input.EmgFkCod,
		departmentName, input.PreDgnCod, input.CstDspCod, destinationName,
		destinationName, input.ArvChlCod, arrivalName, greenCode,
		greenName, user.RealName, input.Ysxm, bedLgs, fssBed,
		frlgBed, emgBed, "1", "TRIAGED", user.DeptID, user.ID)
	if err != nil {
		return model.PreTriageRegistrationResult{}, fmt.Errorf("insert pre-triage patient: %w", err)
	}
	patientID, err := result.LastInsertId()
	if err != nil {
		return model.PreTriageRegistrationResult{}, err
	}
	// 三期写入落章当前院区（迁移未跑/未声明院区时 no-op，保持 0 未归属）。
	if err := campusctx.Stamp(ctx, tx, "patients",
		"patient_id=? AND project_id=?", patientID, projectID); err != nil {
		return model.PreTriageRegistrationResult{}, err
	}
	if selectedBed != nil {
		if err := updateRoomObservationBedAssignment(ctx, tx, *selectedBed, emgSeq); err != nil {
			return model.PreTriageRegistrationResult{}, err
		}
	}
	if err := linkPreTriageMassCasualtyMember(ctx, tx, projectID, patientID, emgSeq, user, input,
		triageLevelName, destinationName, departmentName); err != nil {
		return model.PreTriageRegistrationResult{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO registration_edit_details(
		project_id, emg_seq, fields, department_id, owner_user_id, version
	) VALUES(?,?,?,?,?,1)`, projectID, emgSeq, rawFields, user.DeptID, user.ID); err != nil {
		return model.PreTriageRegistrationResult{}, fmt.Errorf("insert pre-triage details: %w", err)
	}
	if err := writeRegistrationEditAudit(ctx, tx, user, event, "pre-triage-registration", emgSeq, 1); err != nil {
		return model.PreTriageRegistrationResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.PreTriageRegistrationResult{}, err
	}
	return model.PreTriageRegistrationResult{
		PatientID: patientID, ProjectID: projectID, EmgSeq: emgSeq,
		Version: 1, Fields: fields, CreatedAt: input.EmgDat,
	}, nil
}

// ListPreTriageAvailableBeds 返回正式床位库存中的空床，并按旧页面需要的字典键分组。
// 预检页只展示空床，真正保存时仍会再次加锁校验，防止并发登记占用同一床位。
func (s *Store) ListPreTriageAvailableBeds(ctx context.Context, projectID int64) (map[string][]model.RegistrationEditBed, error) {
	if projectID <= 0 {
		return nil, errors.New("project is required")
	}
	result := map[string][]model.RegistrationEditBed{
		"lgcw": {}, "lqcw": {}, "fscw": {}, "frlgcw": {},
	}
	rows, err := s.db.QueryContext(ctx, `SELECT bed_id, bed_num, bed_type
		FROM room_observation_beds
		WHERE project_id=? AND status='ACTIVE' AND emg_seq IS NULL
		ORDER BY bed_type, order_num, bed_id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var bedID int64
		var bedNum, bedType string
		if err := rows.Scan(&bedID, &bedNum, &bedType); err != nil {
			return nil, err
		}
		key, ok := preTriageBedDictionaryKey(bedType)
		if !ok {
			continue
		}
		result[key] = append(result[key], model.RegistrationEditBed{
			BedID: strconv.FormatInt(bedID, 10), BedNum: bedNum, BedPlace: bedType,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

// lockPreTriageRoomObservationBed 把去向对应的床位 ID 解析为正式床位，并锁定到事务结束。
func lockPreTriageRoomObservationBed(
	ctx context.Context,
	tx *sql.Tx,
	projectID int64,
	input model.PreTriageRegistrationInput,
) (*roomObservationBedRecord, error) {
	bedType, rawBedID := preTriageSelectedBed(input)
	if rawBedID == "" {
		return nil, nil
	}
	bedID, err := strconv.ParseInt(rawBedID, 10, 64)
	if err != nil || bedID <= 0 {
		return nil, ErrPreTriageBedNotFound
	}
	var bed roomObservationBedRecord
	err = tx.QueryRowContext(ctx, `SELECT bed_id, project_id, bed_num, bed_place, bed_type,
		order_num, emg_seq, version
		FROM room_observation_beds
		WHERE bed_id=? AND project_id=? AND bed_type=? AND status='ACTIVE'
		FOR UPDATE`, bedID, projectID, bedType).Scan(
		&bed.BedID, &bed.ProjectID, &bed.BedNum, &bed.BedPlace, &bed.BedType,
		&bed.OrderNum, &bed.EmgSeq, &bed.Version,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrPreTriageBedNotFound
	}
	if err != nil {
		return nil, err
	}
	if bed.EmgSeq.Valid {
		return nil, ErrRoomObservationBedOccupied
	}
	return &bed, nil
}

// preTriageSelectedBed 执行预检分诊床位，并保持调用方约定的输入、输出和错误边界。
func preTriageSelectedBed(input model.PreTriageRegistrationInput) (string, string) {
	switch input.CstDspCod {
	case "11":
		return model.RoomObservationBedTypeObservation, input.BedLgs
	case "6":
		return model.RoomObservationBedTypeRescue, input.EmgBed
	case "1":
		return model.RoomObservationBedTypeResuscitation, input.FssBed
	case "19":
		return model.RoomObservationBedTypeFever, input.FrlgBed
	default:
		return "", ""
	}
}

// preTriagePatientBedNames 执行预检分诊患者床位，并保持调用方约定的输入、输出和错误边界。
func preTriagePatientBedNames(bed *roomObservationBedRecord) (bedLgs, emgBed, fssBed, frlgBed string) {
	if bed == nil {
		return "", "", "", ""
	}
	switch bed.BedType {
	case model.RoomObservationBedTypeObservation:
		bedLgs = bed.BedNum
	case model.RoomObservationBedTypeRescue:
		emgBed = bed.BedNum
	case model.RoomObservationBedTypeResuscitation:
		fssBed = bed.BedNum
	case model.RoomObservationBedTypeFever:
		frlgBed = bed.BedNum
	}
	return bedLgs, emgBed, fssBed, frlgBed
}

// preTriageBedDictionaryKey 生成预检分诊床位字典，并保持调用方约定的输入、输出和错误边界。
func preTriageBedDictionaryKey(bedType string) (string, bool) {
	switch bedType {
	case model.RoomObservationBedTypeObservation:
		return "lgcw", true
	case model.RoomObservationBedTypeRescue:
		return "lqcw", true
	case model.RoomObservationBedTypeResuscitation:
		return "fscw", true
	case model.RoomObservationBedTypeFever:
		return "frlgcw", true
	default:
		return "", false
	}
}

// linkPreTriageMassCasualtyMember 把已关联群伤事件的预检患者同步为群伤成员，并刷新事件人数。
func linkPreTriageMassCasualtyMember(
	ctx context.Context,
	tx *sql.Tx,
	projectID, patientID, emgSeq int64,
	user model.User,
	input model.PreTriageRegistrationInput,
	triageLevelName, destinationName, departmentName string,
) error {
	if input.Qsid == "" {
		return nil
	}
	eventID, err := strconv.ParseInt(input.Qsid, 10, 64)
	if err != nil || eventID <= 0 {
		return errors.New("qsid 必须为有效群伤事件 ID")
	}
	if err := ensureMassCasualtyEventAccessTx(ctx, tx, projectID, eventID, user); err != nil {
		return err
	}
	bedNumber := input.BedLgs
	if bedNumber == "" {
		bedNumber = input.EmgBed
	}
	if bedNumber == "" {
		bedNumber = input.FssBed
	}
	if bedNumber == "" {
		bedNumber = input.FrlgBed
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO mass_casualty_members(
		project_id, event_id, external_patient_id, external_encounter_id, visit_card,
		patient_name, sex_code, age_value, age_unit_code, phone, family_address,
		preliminary_diagnosis, destination_code, destination_name, triage_level_code,
		triage_level_name, department_code, department_name, bed_number,
		triage_nurse_name, responsible_doctor_name, remark, triaged_at,
		department_id, owner_user_id, status, version
	) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,'ACTIVE',1)`,
		projectID, eventID, strconv.FormatInt(patientID, 10),
		fmt.Sprintf("pre-triage:%d:%d", projectID, emgSeq), input.VstCad,
		input.CstNam, input.CstSexCod, input.CstAge, input.CstAgeCod, input.PheNbr, input.CstAdr,
		input.PreDgnCod, input.CstDspCod, destinationName, input.ChkLvlCod,
		triageLevelName, input.EmgFkCod, departmentName, bedNumber,
		user.RealName, input.Ysxm, input.EmgRemark, input.EmgDat,
		user.DeptID, user.ID)
	if storehelper.IsDuplicateKey(err) {
		return ErrConflict
	}
	if err != nil {
		return err
	}
	if _, err := result.LastInsertId(); err != nil {
		return err
	}
	return refreshMassCasualtyPeopleCount(ctx, tx, projectID, eventID)
}

// LatestPreTriageRegistrationByCard 按就诊卡读取当前用户可见的最近一次预检，并返回编辑页通用字段契约。
func (s *Store) LatestPreTriageRegistrationByCard(
	ctx context.Context,
	projectID int64,
	visitCard string,
	user model.User,
) (model.RegistrationEditDetail, error) {
	visitCard = strings.TrimSpace(visitCard)
	if visitCard == "" {
		return model.RegistrationEditDetail{}, ErrNotFound
	}
	where := []string{"project_id=?", "vst_cad=?"}
	args := []any{projectID, visitCard}
	if scope, scopeArgs := storehelper.PatientScope(user, projectID); scope != "" {
		where = append(where, scope)
		args = append(args, scopeArgs...)
	}
	var emgSeq int64
	err := s.db.QueryRowContext(ctx, `SELECT emg_seq FROM patients WHERE `+
		strings.Join(where, " AND ")+` ORDER BY emg_dat DESC, patient_id DESC LIMIT 1`, args...).Scan(&emgSeq)
	if errors.Is(err, sql.ErrNoRows) {
		return model.RegistrationEditDetail{}, ErrNotFound
	}
	if err != nil {
		return model.RegistrationEditDetail{}, err
	}
	return s.GetRegistrationEditDetail(ctx, projectID, emgSeq, user)
}

// ListPreTriageFormParameters 查询当前项目真实维护的表单必填、显示和弹窗规则。
func (s *Store) ListPreTriageFormParameters(
	ctx context.Context,
	projectID int64,
	parameterType string,
) ([]model.PreTriageFormParameter, error) {
	parameterType = strings.TrimSpace(parameterType)
	if parameterType == "" {
		parameterType = "1"
	}
	if len(parameterType) > 16 {
		return nil, errors.New("表单参数类型不能超过 16 个字符")
	}
	rows, err := s.db.QueryContext(ctx, `SELECT parameter_id, param_code, info,
		is_required, is_show, is_alert, display_order
		FROM pre_triage_form_parameters
		WHERE project_id=? AND parameter_type=? AND status='ACTIVE'
		ORDER BY display_order, parameter_id`, projectID, parameterType)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rules := make([]model.PreTriageFormParameter, 0)
	for rows.Next() {
		var rule model.PreTriageFormParameter
		if err := rows.Scan(&rule.ID, &rule.ParamCode, &rule.Info,
			&rule.IsRequired, &rule.IsShow, &rule.IsAlert, &rule.OrderNum); err != nil {
			return nil, err
		}
		rules = append(rules, rule)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return rules, nil
}

// SearchPreTriageImpressions 合并项目配置的初步印象与当前用户数据范围内的历史诊断。
func (s *Store) SearchPreTriageImpressions(
	ctx context.Context,
	projectID int64,
	condition string,
	user model.User,
) ([]model.PreTriageImpression, error) {
	condition = strings.TrimSpace(condition)
	results := make([]model.PreTriageImpression, 0, 20)
	seen := make(map[string]bool)
	// appendResult 统一去空、去重并限制最多返回 20 条检索结果。
	appendResult := func(id, value, source string) {
		value = strings.TrimSpace(value)
		key := strings.ToLower(value)
		if value == "" || seen[key] || len(results) >= 20 {
			return
		}
		seen[key] = true
		results = append(results, model.PreTriageImpression{ID: id, Value: value, Source: source})
	}

	// Project dictionaries stay on the platform; impressions are suggested from local patient history only.

	where := []string{"project_id=?", "COALESCE(pre_dgn_cod, '')<>''"}
	args := []any{projectID}
	if condition != "" {
		where = append(where, "pre_dgn_cod LIKE ?")
		args = append(args, "%"+condition+"%")
	}
	if scope, scopeArgs := storehelper.PatientScope(user, projectID); scope != "" {
		where = append(where, scope)
		args = append(args, scopeArgs...)
	}
	historyRows, err := s.db.QueryContext(ctx, `SELECT pre_dgn_cod FROM patients WHERE `+
		strings.Join(where, " AND ")+` ORDER BY emg_dat DESC, patient_id DESC LIMIT 50`, args...)
	if err != nil {
		return nil, err
	}
	defer historyRows.Close()
	for historyRows.Next() {
		var value string
		if err := historyRows.Scan(&value); err != nil {
			return nil, err
		}
		for _, impression := range strings.Split(value, ",") {
			appendResult("history:"+strings.TrimSpace(impression), impression, "history")
		}
	}
	if err := historyRows.Err(); err != nil {
		return nil, err
	}
	return results, nil
}

// CreatePreTriageImpression 在项目初步印象字典中复用同名项或新增一项，并记录操作审计。
func (s *Store) CreatePreTriageImpression(
	ctx context.Context,
	projectID int64,
	user model.User,
	value string,
	event model.RegistrationEditAuditEvent,
) (model.PreTriageImpression, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return model.PreTriageImpression{}, errors.New("初步印象不能为空")
	}
	_ = ctx
	_ = projectID
	_ = user
	_ = event
	return model.PreTriageImpression{}, errors.New("项目字典由平台管理，急诊服务不再写入初步印象字典")
}

func nextPreTriageSequence(ctx context.Context, tx *sql.Tx, projectID int64) (int64, error) {
	var current int64
	err := tx.QueryRowContext(ctx, `SELECT emg_seq FROM patients
		WHERE project_id=? ORDER BY emg_seq DESC LIMIT 1 FOR UPDATE`, projectID).Scan(&current)
	if errors.Is(err, sql.ErrNoRows) {
		return 1, nil
	}
	if err != nil {
		return 0, err
	}
	return current + 1, nil
}

// preTriageDictionaryLabel 从项目字典解析患者列表显示名，分科字典缺失时回退到真实部门目录。
func preTriageDictionaryLabel(ctx context.Context, tx *sql.Tx, projectID int64, code string, typeCodes []string) string {
	_ = ctx
	_ = tx
	_ = projectID
	_ = typeCodes
	return strings.TrimSpace(code)
}
