package firstaid

import (
	"errors"
	"strings"
	"time"
)

const FirstAidPatientModule = "FIRST_AID_PATIENT"

const (
	FirstAidCenterChestPain = "chest-pain"
	FirstAidCenterStroke    = "stroke"
	FirstAidCenterTrauma    = "trauma"
)

const (
	FirstAidEncounterRegistered  = "REGISTERED"
	FirstAidEncounterInTreatment = "IN_TREATMENT"
	FirstAidEncounterCompleted   = "COMPLETED"
	FirstAidEncounterArchived    = "ARCHIVED"
)

type FirstAidPatient struct {
	ID              int64  `json:"patientId"`
	ProjectID       int64  `json:"projectId"`
	MPIPatientID    string `json:"mpiPatientId"`
	MedicalRecordNo string `json:"medicalRecordNo"`
	Name            string `json:"patientName"`
	Gender          string `json:"gender"`
	BirthDate       string `json:"birthDate"`
	IdentityNumber  string `json:"identityNumber"`
	Phone           string `json:"phone"`
	Address         string `json:"address"`
	Version         int64  `json:"version"`
	CreatedAt       string `json:"createdAt"`
	UpdatedAt       string `json:"updatedAt"`
}

type FirstAidEncounter struct {
	ID           int64  `json:"encounterId"`
	ProjectID    int64  `json:"projectId"`
	PatientID    int64  `json:"patientId"`
	CenterType   string `json:"centerType"`
	LegacyEmgSeq string `json:"legacyEmgSeq"`
	VisitNo      string `json:"visitNo"`
	ArrivedAt    string `json:"arrivedAt"`
	Diagnosis    string `json:"diagnosis"`
	Status       string `json:"status"`
	Remark       string `json:"remark"`
	DepartmentID int64  `json:"departmentId"`
	OwnerUserID  int64  `json:"ownerUserId"`
	Version      int64  `json:"version"`
	CreatedAt    string `json:"createdAt"`
	UpdatedAt    string `json:"updatedAt"`
}

type FirstAidEncounterEvent struct {
	ID          int64  `json:"eventId"`
	EncounterID int64  `json:"encounterId"`
	EventType   string `json:"eventType"`
	FromStatus  string `json:"fromStatus"`
	ToStatus    string `json:"toStatus"`
	Note        string `json:"note"`
	ActorID     int64  `json:"actorId"`
	ActorName   string `json:"actorName"`
	OccurredAt  string `json:"occurredAt"`
	CreatedAt   string `json:"createdAt"`
}

type FirstAidPatientRecord struct {
	Patient   FirstAidPatient   `json:"patient"`
	Encounter FirstAidEncounter `json:"encounter"`
}

type FirstAidPatientDetail struct {
	Patient    FirstAidPatient          `json:"patient"`
	Encounters []FirstAidEncounter      `json:"encounters"`
	Events     []FirstAidEncounterEvent `json:"events"`
}

type FirstAidPatientQuery struct {
	CenterType string
	Keyword    string
	Status     string
	StartTime  string
	EndTime    string
	PageNum    int
	PageSize   int
}

type FirstAidPatientPage struct {
	Rows     []FirstAidPatientRecord `json:"rows"`
	Total    int64                   `json:"total"`
	PageNum  int                     `json:"pageNum"`
	PageSize int                     `json:"pageSize"`
}

type FirstAidPatientCreateInput struct {
	MPIPatientID    string `json:"mpiPatientId"`
	MedicalRecordNo string `json:"medicalRecordNo"`
	PatientName     string `json:"patientName"`
	Gender          string `json:"gender"`
	BirthDate       string `json:"birthDate"`
	IdentityNumber  string `json:"identityNumber"`
	Phone           string `json:"phone"`
	Address         string `json:"address"`
	CenterType      string `json:"centerType"`
	LegacyEmgSeq    string `json:"legacyEmgSeq"`
	VisitNo         string `json:"visitNo"`
	ArrivedAt       string `json:"arrivedAt"`
	Diagnosis       string `json:"diagnosis"`
	Remark          string `json:"remark"`
}

type FirstAidPatientUpdateInput struct {
	PatientVersion   int64  `json:"patientVersion"`
	EncounterID      int64  `json:"encounterId"`
	EncounterVersion int64  `json:"encounterVersion"`
	MPIPatientID     string `json:"mpiPatientId"`
	MedicalRecordNo  string `json:"medicalRecordNo"`
	PatientName      string `json:"patientName"`
	Gender           string `json:"gender"`
	BirthDate        string `json:"birthDate"`
	IdentityNumber   string `json:"identityNumber"`
	Phone            string `json:"phone"`
	Address          string `json:"address"`
	VisitNo          string `json:"visitNo"`
	ArrivedAt        string `json:"arrivedAt"`
	Diagnosis        string `json:"diagnosis"`
	Remark           string `json:"remark"`
}

type FirstAidEncounterCreateInput struct {
	CenterType   string `json:"centerType"`
	LegacyEmgSeq string `json:"legacyEmgSeq"`
	VisitNo      string `json:"visitNo"`
	ArrivedAt    string `json:"arrivedAt"`
	Diagnosis    string `json:"diagnosis"`
	Remark       string `json:"remark"`
}

type FirstAidEncounterTransitionInput struct {
	TargetStatus string `json:"targetStatus"`
	Note         string `json:"note"`
	Version      int64  `json:"version"`
}

func NormalizeFirstAidCenterType(value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	switch value {
	case FirstAidCenterChestPain, FirstAidCenterStroke, FirstAidCenterTrauma:
		return value, nil
	default:
		return "", errors.New("centerType 仅支持 chest-pain、stroke 或 trauma")
	}
}

func NormalizeFirstAidEncounterStatus(value string) (string, error) {
	value = strings.ToUpper(strings.TrimSpace(value))
	switch value {
	case FirstAidEncounterRegistered, FirstAidEncounterInTreatment, FirstAidEncounterCompleted, FirstAidEncounterArchived:
		return value, nil
	default:
		return "", errors.New("就诊状态无效")
	}
}

func ValidateFirstAidPatientCreate(input *FirstAidPatientCreateInput) error {
	if input == nil {
		return errors.New("请求数据不能为空")
	}
	centerType, err := NormalizeFirstAidCenterType(input.CenterType)
	if err != nil {
		return err
	}
	input.CenterType = centerType
	input.PatientName = strings.TrimSpace(input.PatientName)
	if input.PatientName == "" || len([]rune(input.PatientName)) > 100 {
		return errors.New("patientName 不能为空且不能超过 100 个字符")
	}
	arrivedAt, err := NormalizeFirstAidTimestamp(input.ArrivedAt, false)
	if err != nil {
		return errors.New("arrivedAt 时间格式无效")
	}
	input.ArrivedAt = arrivedAt
	if err := normalizeFirstAidPatientFields(
		&input.MPIPatientID, &input.MedicalRecordNo, &input.Gender, &input.BirthDate,
		&input.IdentityNumber, &input.Phone, &input.Address,
	); err != nil {
		return err
	}
	return normalizeFirstAidEncounterFields(&input.LegacyEmgSeq, &input.VisitNo, &input.Diagnosis, &input.Remark)
}

func ValidateFirstAidPatientUpdate(input *FirstAidPatientUpdateInput) error {
	if input == nil || input.PatientVersion <= 0 || input.EncounterID <= 0 || input.EncounterVersion <= 0 {
		return errors.New("patientVersion、encounterId 和 encounterVersion 必须为正整数")
	}
	input.PatientName = strings.TrimSpace(input.PatientName)
	if input.PatientName == "" || len([]rune(input.PatientName)) > 100 {
		return errors.New("patientName 不能为空且不能超过 100 个字符")
	}
	arrivedAt, err := NormalizeFirstAidTimestamp(input.ArrivedAt, false)
	if err != nil {
		return errors.New("arrivedAt 时间格式无效")
	}
	input.ArrivedAt = arrivedAt
	if err := normalizeFirstAidPatientFields(
		&input.MPIPatientID, &input.MedicalRecordNo, &input.Gender, &input.BirthDate,
		&input.IdentityNumber, &input.Phone, &input.Address,
	); err != nil {
		return err
	}
	return normalizeFirstAidEncounterFields(nil, &input.VisitNo, &input.Diagnosis, &input.Remark)
}

func ValidateFirstAidEncounterCreate(input *FirstAidEncounterCreateInput) error {
	if input == nil {
		return errors.New("请求数据不能为空")
	}
	centerType, err := NormalizeFirstAidCenterType(input.CenterType)
	if err != nil {
		return err
	}
	input.CenterType = centerType
	arrivedAt, err := NormalizeFirstAidTimestamp(input.ArrivedAt, false)
	if err != nil {
		return errors.New("arrivedAt 时间格式无效")
	}
	input.ArrivedAt = arrivedAt
	return normalizeFirstAidEncounterFields(&input.LegacyEmgSeq, &input.VisitNo, &input.Diagnosis, &input.Remark)
}

func ValidateFirstAidEncounterTransition(current string, input *FirstAidEncounterTransitionInput) error {
	if input == nil || input.Version <= 0 {
		return errors.New("version 必须为正整数")
	}
	target, err := NormalizeFirstAidEncounterStatus(input.TargetStatus)
	if err != nil {
		return err
	}
	current, err = NormalizeFirstAidEncounterStatus(current)
	if err != nil {
		return err
	}
	allowed := map[string]map[string]bool{
		FirstAidEncounterRegistered: {
			FirstAidEncounterInTreatment: true,
			FirstAidEncounterCompleted:   true,
		},
		FirstAidEncounterInTreatment: {
			FirstAidEncounterCompleted: true,
		},
		FirstAidEncounterCompleted: {
			FirstAidEncounterInTreatment: true,
			FirstAidEncounterArchived:    true,
		},
	}
	if !allowed[current][target] {
		return errors.New("当前状态不允许该流转")
	}
	input.TargetStatus = target
	input.Note = strings.TrimSpace(input.Note)
	if len([]rune(input.Note)) > 1000 {
		return errors.New("note 不能超过 1000 个字符")
	}
	return nil
}

func NormalizeFirstAidTimestamp(value string, optional bool) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" && optional {
		return "", nil
	}
	for _, layout := range []string{
		time.RFC3339,
		"2006-01-02T15:04:05",
		"2006-01-02T15:04",
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
	} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed.Format("2006-01-02 15:04:05"), nil
		}
	}
	return "", errors.New("invalid timestamp")
}

func normalizeFirstAidPatientFields(mpiID, medicalRecordNo, gender, birthDate, identityNumber, phone, address *string) error {
	fields := []struct {
		value *string
		max   int
		name  string
	}{
		{mpiID, 100, "mpiPatientId"},
		{medicalRecordNo, 100, "medicalRecordNo"},
		{gender, 20, "gender"},
		{identityNumber, 100, "identityNumber"},
		{phone, 50, "phone"},
		{address, 500, "address"},
	}
	for _, field := range fields {
		*field.value = strings.TrimSpace(*field.value)
		if len([]rune(*field.value)) > field.max {
			return errors.New(field.name + " 长度超过限制")
		}
	}
	*birthDate = strings.TrimSpace(*birthDate)
	if *birthDate != "" {
		if _, err := time.Parse("2006-01-02", *birthDate); err != nil {
			return errors.New("birthDate 必须为 YYYY-MM-DD")
		}
	}
	return nil
}

func normalizeFirstAidEncounterFields(legacyEmgSeq, visitNo, diagnosis, remark *string) error {
	fields := []struct {
		value *string
		max   int
		name  string
	}{
		{legacyEmgSeq, 64, "legacyEmgSeq"},
		{visitNo, 100, "visitNo"},
		{diagnosis, 1000, "diagnosis"},
		{remark, 1000, "remark"},
	}
	for _, field := range fields {
		if field.value == nil {
			continue
		}
		*field.value = strings.TrimSpace(*field.value)
		if len([]rune(*field.value)) > field.max {
			return errors.New(field.name + " 长度超过限制")
		}
	}
	return nil
}
