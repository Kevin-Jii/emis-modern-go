// Package triagestore 是分诊/群伤域的持久化实现（第 2b 步自
// internal/store 搬出），实现 triage 域 Repository 接口。
package triagestore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/domainerr"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/roomstore"
)

var (
	ErrNotFound     = domainerr.ErrNotFound
	ErrConflict     = domainerr.ErrConflict
	ErrAccessDenied = domainerr.ErrAccessDenied
)

type Store struct {
	db *sql.DB
}

func New(db *sql.DB) *Store {
	return &Store{db: db}
}

type sqlExecutor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// 与 internal/store 同名 helper 保持一致（域拆分过渡期各包一份）。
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

func expectAffected(result sql.Result) error {
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// 床位错误唯一定义在 roomstore，此处别名引用保证 errors.Is 身份一致。
var ErrRoomObservationBedOccupied = roomstore.ErrRoomObservationBedOccupied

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

func writeRegistrationEditAudit(ctx context.Context, executor sqlExecutor, user model.User, event model.RegistrationEditAuditEvent, resource string, resourceID, version int64) error {
	if strings.TrimSpace(event.Module) == "" || strings.TrimSpace(event.Action) == "" {
		return errors.New("registration edit audit metadata is required")
	}
	detail, err := json.Marshal(map[string]any{
		"message": event.Detail, "resource": resource, "resourceId": resourceID, "version": version,
	})
	if err != nil {
		return err
	}
	_, err = executor.ExecContext(ctx, `INSERT INTO audit_logs(
		user_id, username, module, action, method, path, ip, detail
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		user.ID, user.Username, event.Module, event.Action, event.Method, event.Path, event.IP, detail)
	return err
}

func patientScope(user model.User, projectID int64) (string, []any) {
	if user.ProjectAdmins[0] || user.ProjectAdmins[projectID] {
		return "", nil
	}
	grants := user.ProjectDataScopes[projectID]
	if len(grants) == 0 {
		return "1 = 0", nil
	}
	clauses := make([]string, 0)
	args := make([]any, 0)
	for _, grant := range grants {
		switch grant.Scope {
		case "ALL":
			return "", nil
		case "SELF":
			clauses = append(clauses, "owner_user_id = ?")
			args = append(args, user.ID)
		case "DEPARTMENT", "DEPARTMENT_TREE", "CUSTOM":
			if len(grant.DepartmentIDs) == 0 {
				continue
			}
			placeholders := make([]string, len(grant.DepartmentIDs))
			for index, departmentID := range grant.DepartmentIDs {
				placeholders[index] = "?"
				args = append(args, departmentID)
			}
			clauses = append(clauses, "department_id IN ("+strings.Join(placeholders, ",")+")")
		}
	}
	if len(clauses) == 0 {
		return "1 = 0", nil
	}
	return "(" + strings.Join(clauses, " OR ") + ")", args
}

// GetRegistrationEditDetail 随预检搬入（原 store/registration_edit.go）。
const registrationEditPatientSelect = `
	p.patient_id, p.project_id, p.emg_seq, p.vst_cad, p.binganhao,
	p.sql_inpatient_num, p.cst_nam, p.cst_sex_cod, p.id_nbr, p.phe_nbr,
	p.cst_adr, p.bth_dat, p.cst_age, p.cst_age_cod, p.emg_dat,
	p.emg_dep_cod, p.emg_fk_code, COALESCE(p.pre_dgn_cod, ''), COALESCE(p.his_ys_zd, ''),
	p.cst_dsp_cod, p.arv_chl_cod, p.grn_chl, p.sql_dat,
	p.lq_bed_nam, p.fss_bed_nam, p.lg_bed_nam, p.frlg_bed_nam,
	p.emg_bed, p.doctor_name, p.classification, p.department_id, p.owner_user_id`

type registrationEditPatient struct {
	PatientID            int64
	ProjectID            int64
	EmgSeq               int64
	VisitCard            string
	MedicalRecordNumber  string
	InpatientNumber      string
	Name                 string
	SexCode              string
	IdentityNumber       string
	Phone                string
	Address              string
	BirthDate            string
	Age                  string
	AgeUnit              string
	RegisteredAt         string
	EmergencyDepartment  string
	TriageDepartment     string
	PreliminaryDiagnosis string
	HISDiagnosis         string
	DestinationCode      string
	ArrivalCode          string
	GreenChannel         string
	OutcomeAt            string
	RescueBed            string
	ResuscitationBed     string
	ObservationBed       string
	FeverObservationBed  string
	EmergencyBed         string
	DoctorName           string
	Classification       string
	DepartmentID         int64
	OwnerUserID          int64
}

func scanRegistrationEditPatient(scanner registrationEditScanner) (registrationEditPatient, error) {
	var patient registrationEditPatient
	err := scanner.Scan(
		&patient.PatientID, &patient.ProjectID, &patient.EmgSeq, &patient.VisitCard,
		&patient.MedicalRecordNumber, &patient.InpatientNumber, &patient.Name, &patient.SexCode,
		&patient.IdentityNumber, &patient.Phone, &patient.Address, &patient.BirthDate,
		&patient.Age, &patient.AgeUnit, &patient.RegisteredAt, &patient.EmergencyDepartment,
		&patient.TriageDepartment, &patient.PreliminaryDiagnosis, &patient.HISDiagnosis,
		&patient.DestinationCode, &patient.ArrivalCode, &patient.GreenChannel, &patient.OutcomeAt,
		&patient.RescueBed, &patient.ResuscitationBed, &patient.ObservationBed,
		&patient.FeverObservationBed, &patient.EmergencyBed, &patient.DoctorName,
		&patient.Classification, &patient.DepartmentID, &patient.OwnerUserID,
	)
	return patient, err
}

func mergeRegistrationEditPatientFields(fields map[string]any, patient registrationEditPatient) {
	values := map[string]string{
		"vstCad": patient.VisitCard, "binganhao": patient.MedicalRecordNumber,
		"sqlInpatientNum": patient.InpatientNumber, "cstNam": patient.Name,
		"cstSexCod": patient.SexCode, "idNbr": patient.IdentityNumber,
		"pheNbr": patient.Phone, "cstAdr": patient.Address, "bthDat": patient.BirthDate,
		"cstAge": patient.Age, "cstAgeCod": patient.AgeUnit, "emgDat": patient.RegisteredAt,
		"emgDepCod": patient.EmergencyDepartment, "emgFkCod": patient.TriageDepartment,
		"preDgnCod": patient.PreliminaryDiagnosis, "hisYsZd": patient.HISDiagnosis,
		"cstDspCod": patient.DestinationCode, "arvChlCod": patient.ArrivalCode,
		"grnChl": patient.GreenChannel, "sqlDat": patient.OutcomeAt,
		"lqBed": patient.RescueBed, "fssBed": patient.ResuscitationBed,
		"bedLgs": patient.ObservationBed, "frlgBed": patient.FeverObservationBed,
		"emgBed": patient.EmergencyBed, "doctorName": patient.DoctorName,
		"chkLvlCod": patient.Classification,
	}
	for key, value := range values {
		fields[key] = value
	}
}

func (s *Store) GetRegistrationEditDetail(ctx context.Context, projectID, emgSeq int64, user model.User) (model.RegistrationEditDetail, error) {
	patient, err := scanRegistrationEditPatient(s.db.QueryRowContext(ctx,
		"SELECT "+registrationEditPatientSelect+" FROM patients p WHERE p.project_id=? AND p.emg_seq=? AND p.deleted_at IS NULL",
		projectID, emgSeq))
	if errors.Is(err, sql.ErrNoRows) {
		return model.RegistrationEditDetail{}, ErrNotFound
	}
	if err != nil {
		return model.RegistrationEditDetail{}, err
	}
	if !authz.CanAccessRow(user, projectID, patient.DepartmentID, patient.OwnerUserID) {
		return model.RegistrationEditDetail{}, ErrAccessDenied
	}

	detail := model.RegistrationEditDetail{
		PatientID: patient.PatientID, ProjectID: patient.ProjectID, EmgSeq: patient.EmgSeq,
		Fields: map[string]any{}, DepartmentID: patient.DepartmentID, OwnerUserID: patient.OwnerUserID,
		Version: 1,
	}
	var rawFields []byte
	err = s.db.QueryRowContext(ctx, `SELECT fields, version,
		DATE_FORMAT(create_time, '%Y-%m-%d %H:%i:%s'),
		DATE_FORMAT(update_time, '%Y-%m-%d %H:%i:%s')
		FROM registration_edit_details WHERE project_id=? AND emg_seq=?`, projectID, emgSeq).
		Scan(&rawFields, &detail.Version, &detail.CreatedAt, &detail.UpdatedAt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return model.RegistrationEditDetail{}, err
	}
	if err == nil {
		if decodeErr := json.Unmarshal(rawFields, &detail.Fields); decodeErr != nil {
			return model.RegistrationEditDetail{}, fmt.Errorf("decode registration edit fields: %w", decodeErr)
		}
	}
	if detail.Fields == nil {
		detail.Fields = map[string]any{}
	}
	mergeRegistrationEditPatientFields(detail.Fields, patient)
	return detail, nil
}

type registrationEditScanner interface{ Scan(...any) error }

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
