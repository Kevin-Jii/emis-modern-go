// Package triage（分诊）提供分诊规则、群伤事件、协同成员和提醒业务编排能力。
//
// 文件名称：member.go
// 功能说明：实现成员相关的核心逻辑与边界处理。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package triage

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"emis-unified-go/internal/integration"
	"emis-unified-go/internal/model"
)

const maxMassCasualtyMemberPageSize = 500

var (
	// ErrInvalidMassCasualtyMember 定义相关群伤伤员成员使用的固定值或共享状态。
	ErrInvalidMassCasualtyMember = errors.New("群伤人员字段无效")
	// ErrInvalidMassCasualtyMemberVersion 定义相关群伤伤员成员版本使用的固定值或共享状态。
	ErrInvalidMassCasualtyMemberVersion = errors.New("群伤人员版本无效")
	// ErrMassCasualtyPatientMismatch 定义相关群伤伤员患者使用的固定值或共享状态。
	ErrMassCasualtyPatientMismatch = errors.New("群伤患者身份不一致")
	massCasualtyDecimal            = regexp.MustCompile(`^\d+(?:\.\d{1,2})?$`)
)

// MassCasualtyMember 定义群伤伤员成员使用的数据结构。
type MassCasualtyMember struct {
	ID                    int64  `json:"id"`
	ProjectID             int64  `json:"projectId"`
	EventID               int64  `json:"eventId"`
	EventName             string `json:"eventName"`
	ExternalPatientID     string `json:"externalPatientId"`
	ExternalEncounterID   string `json:"externalEncounterId"`
	VisitCard             string `json:"visitCard"`
	PatientName           string `json:"patientName"`
	SexCode               string `json:"sexCode"`
	AgeValue              string `json:"ageValue"`
	AgeUnitCode           string `json:"ageUnitCode"`
	Phone                 string `json:"phone"`
	FamilyAddress         string `json:"familyAddress"`
	PreliminaryDiagnosis  string `json:"preliminaryDiagnosis"`
	PrincipalName         string `json:"principalName"`
	DestinationCode       string `json:"destinationCode"`
	DestinationName       string `json:"destinationName"`
	TriageLevelCode       string `json:"triageLevelCode"`
	TriageLevelName       string `json:"triageLevelName"`
	DepartmentCode        string `json:"departmentCode"`
	DepartmentName        string `json:"departmentName"`
	BedNumber             string `json:"bedNumber"`
	TriageNurseName       string `json:"triageNurseName"`
	ResponsibleDoctorName string `json:"responsibleDoctorName"`
	Remark                string `json:"remark"`
	TriagedAt             string `json:"triagedAt"`
	DepartmentID          int64  `json:"departmentId"`
	OwnerUserID           int64  `json:"ownerUserId"`
	Status                string `json:"status"`
	Version               int64  `json:"version"`
	CreatedAt             string `json:"createdAt"`
	UpdatedAt             string `json:"updatedAt"`
}

// MassCasualtyMemberPage 定义群伤伤员成员页面使用的数据结构。
type MassCasualtyMemberPage struct {
	Rows     []MassCasualtyMember `json:"rows"`
	Total    int                  `json:"total"`
	PageNum  int                  `json:"pageNum"`
	PageSize int                  `json:"pageSize"`
}

// MassCasualtyMemberQuery 定义群伤伤员成员查询使用的数据结构。
type MassCasualtyMemberQuery struct {
	PageNum  int
	PageSize int
}

// MassCasualtyStatisticsQuery 定义群伤伤员统计查询使用的数据结构。
type MassCasualtyStatisticsQuery struct {
	EventID   int64
	StartDate string
	EndDate   string
	PageNum   int
	PageSize  int
}

// MassCasualtyMemberPrincipalInput 定义群伤伤员成员输入使用的数据结构。
type MassCasualtyMemberPrincipalInput struct {
	PrincipalName string `json:"principalName"`
	Version       int64  `json:"version"`
}

// MassCasualtyEmergencyInput 定义群伤伤员急诊输入使用的数据结构。
type MassCasualtyEmergencyInput struct {
	VisitCard            string `json:"visitCard"`
	PatientName          string `json:"patientName"`
	SexCode              string `json:"sexCode"`
	AgeValue             string `json:"ageValue"`
	AgeUnitCode          string `json:"ageUnitCode"`
	DepartmentCode       string `json:"departmentCode"`
	Temperature          string `json:"temperature"`
	HeartRate            string `json:"heartRate"`
	RespiratoryRate      string `json:"respiratoryRate"`
	OxygenUnmeasurable   bool   `json:"oxygenUnmeasurable"`
	OxygenSaturation     string `json:"oxygenSaturation"`
	PressureUnmeasurable bool   `json:"pressureUnmeasurable"`
	SystolicPressure     string `json:"systolicPressure"`
	DiastolicPressure    string `json:"diastolicPressure"`
	BloodGlucose         string `json:"bloodGlucose"`
}

// MassCasualtyMemberDraft 定义群伤伤员成员使用的数据结构。
type MassCasualtyMemberDraft struct {
	ExternalPatientID   string
	ExternalEncounterID string
	VisitCard           string
	PatientName         string
	SexCode             string
	AgeValue            string
	AgeUnitCode         string
	Phone               string
	DepartmentCode      string
	DepartmentName      string
	PrincipalName       string
	TriageNurseName     string
	TriagedAt           string
}

// MassCasualtyMemberRepository 定义群伤伤员成员使用的接口契约。
type MassCasualtyMemberRepository interface {
	VisibleMassCasualtyEvent(context.Context, int64, int64, model.User) (MassCasualtyEvent, error)
	ListMassCasualtyMembers(context.Context, int64, int64, model.User, MassCasualtyMemberQuery) (MassCasualtyMemberPage, error)
	ListMassCasualtyStatistics(context.Context, int64, model.User, MassCasualtyStatisticsQuery) (MassCasualtyMemberPage, error)
	CreateMassCasualtyMemberAudited(context.Context, int64, int64, model.User, MassCasualtyMemberDraft, AuditEvent) (MassCasualtyMember, error)
	UpdateMassCasualtyMemberPrincipalAudited(context.Context, int64, int64, int64, model.User, MassCasualtyMemberPrincipalInput, AuditEvent) (MassCasualtyMember, error)
	DeleteMassCasualtyMemberAudited(context.Context, int64, int64, int64, int64, model.User, AuditEvent) error
	RecordMassCasualtyMemberAudit(context.Context, model.User, AuditEvent, map[string]any) error
}

// MassCasualtyExternalPolicy 定义群伤伤员外部系统使用的数据结构。
type MassCasualtyExternalPolicy struct {
	MPITimeout    time.Duration
	HISTimeout    time.Duration
	MPIMaxRetries int
	MPIRetryDelay time.Duration
}

// MassCasualtyMemberService 定义群伤伤员成员服务使用的数据结构。
type MassCasualtyMemberService struct {
	repository MassCasualtyMemberRepository
	mpi        integration.MPIClient
	his        integration.HISClient
	policy     MassCasualtyExternalPolicy
}

// NewMassCasualtyMemberService 创建群伤成员服务，并保持调用方约定的输入、输出和错误边界。
func NewMassCasualtyMemberService(repository MassCasualtyMemberRepository, mpi integration.MPIClient, his integration.HISClient, policy MassCasualtyExternalPolicy) *MassCasualtyMemberService {
	if policy.MPITimeout <= 0 {
		policy.MPITimeout = 5 * time.Second
	}
	if policy.HISTimeout <= 0 {
		policy.HISTimeout = 5 * time.Second
	}
	if policy.MPIRetryDelay <= 0 {
		policy.MPIRetryDelay = 100 * time.Millisecond
	}
	return &MassCasualtyMemberService{repository: repository, mpi: mpi, his: his, policy: policy}
}

// List 规范化成员查询条件，并在项目和事件范围内返回用户可访问的群伤成员分页。
func (s *MassCasualtyMemberService) List(ctx context.Context, projectID, eventID int64, user model.User, query MassCasualtyMemberQuery) (MassCasualtyMemberPage, error) {
	if projectID <= 0 || eventID <= 0 || s == nil || s.repository == nil || !normalizeMemberPage(&query.PageNum, &query.PageSize) {
		return MassCasualtyMemberPage{}, ErrInvalidMassCasualtyMember
	}
	return s.repository.ListMassCasualtyMembers(ctx, projectID, eventID, user, query)
}

// Statistics 执行统计，并保持调用方约定的输入、输出和错误边界。
func (s *MassCasualtyMemberService) Statistics(ctx context.Context, projectID int64, user model.User, query MassCasualtyStatisticsQuery) (MassCasualtyMemberPage, error) {
	query.StartDate = strings.TrimSpace(query.StartDate)
	query.EndDate = strings.TrimSpace(query.EndDate)
	if projectID <= 0 || query.EventID < 0 || s == nil || s.repository == nil || !normalizeMemberPage(&query.PageNum, &query.PageSize) || !validMemberDateRange(query.StartDate, query.EndDate) {
		return MassCasualtyMemberPage{}, ErrInvalidMassCasualtyMember
	}
	return s.repository.ListMassCasualtyStatistics(ctx, projectID, user, query)
}

// UpdatePrincipal 更新主要信息，并保持调用方约定的输入、输出和错误边界。
func (s *MassCasualtyMemberService) UpdatePrincipal(ctx context.Context, projectID, eventID, memberID int64, user model.User, input MassCasualtyMemberPrincipalInput, event AuditEvent) (MassCasualtyMember, error) {
	input.PrincipalName = strings.TrimSpace(input.PrincipalName)
	if projectID <= 0 || eventID <= 0 || memberID <= 0 || s == nil || s.repository == nil || input.Version <= 0 {
		return MassCasualtyMember{}, ErrInvalidMassCasualtyMemberVersion
	}
	if input.PrincipalName == "" || len(input.PrincipalName) > 200 {
		return MassCasualtyMember{}, ErrInvalidMassCasualtyMember
	}
	return s.repository.UpdateMassCasualtyMemberPrincipalAudited(ctx, projectID, eventID, memberID, user, input, event)
}

// Delete 校验项目、事件、成员和版本后删除群伤成员，并同步记录审计信息。
func (s *MassCasualtyMemberService) Delete(ctx context.Context, projectID, eventID, memberID, version int64, user model.User, event AuditEvent) error {
	if projectID <= 0 || eventID <= 0 || memberID <= 0 || version <= 0 || s == nil || s.repository == nil {
		return ErrInvalidMassCasualtyMemberVersion
	}
	return s.repository.DeleteMassCasualtyMemberAudited(ctx, projectID, eventID, memberID, version, user, event)
}

// RegisterEmergencyMember 执行急诊成员，并保持调用方约定的输入、输出和错误边界。
func (s *MassCasualtyMemberService) RegisterEmergencyMember(ctx context.Context, projectID, eventID int64, user model.User, input MassCasualtyEmergencyInput, event AuditEvent) (MassCasualtyMember, error) {
	if projectID <= 0 || eventID <= 0 || s == nil || s.repository == nil || s.mpi == nil || s.his == nil || !normalizeEmergencyInput(&input) {
		return MassCasualtyMember{}, ErrInvalidMassCasualtyMember
	}
	if _, err := s.repository.VisibleMassCasualtyEvent(ctx, projectID, eventID, user); err != nil {
		return MassCasualtyMember{}, err
	}

	lookupCtx, cancelLookup := context.WithTimeout(ctx, s.policy.MPITimeout)
	var patient integration.PatientSummary
	lookupErr := integration.Do(lookupCtx, integration.RetryPolicy{MaxRetries: s.policy.MPIMaxRetries, Delay: s.policy.MPIRetryDelay}, true, func(callCtx context.Context) error {
		var err error
		patient, err = s.mpi.GetPatientByCard(callCtx, input.VisitCard)
		return err
	})
	cancelLookup()
	if lookupErr != nil {
		externalErr := normalizeMemberExternalError("MPI", "GetPatientByCard", lookupCtx, lookupErr)
		s.recordExternalFailure(ctx, user, event, "MPI", "GetPatientByCard")
		return MassCasualtyMember{}, externalErr
	}
	patient.Name = strings.TrimSpace(patient.Name)
	patient.PatientID = strings.TrimSpace(patient.PatientID)
	if patient.Name == "" || patient.PatientID == "" {
		s.recordExternalFailure(ctx, user, event, "MPI", "GetPatientByCard")
		return MassCasualtyMember{}, &integration.Error{Kind: integration.ErrorUpstream, System: "MPI", Operation: "GetPatientByCard", Err: errors.New("MPI returned an incomplete patient identity")}
	}
	if patient.Name != input.PatientName || (strings.TrimSpace(patient.SexCode) != "" && strings.TrimSpace(patient.SexCode) != input.SexCode) {
		_ = s.repository.RecordMassCasualtyMemberAudit(ctx, user, event, map[string]any{
			"outcome": "IDENTITY_MISMATCH", "externalSystem": "MPI", "externalOperation": "GetPatientByCard",
		})
		return MassCasualtyMember{}, ErrMassCasualtyPatientMismatch
	}

	request := integration.EmergencyRegistrationRequest{
		ProjectID: projectID, EventID: eventID, PatientID: patient.PatientID,
		VisitCard: input.VisitCard, PatientName: patient.Name, SexCode: firstNonEmpty(patient.SexCode, input.SexCode),
		AgeValue: input.AgeValue, AgeUnitCode: input.AgeUnitCode, DepartmentCode: input.DepartmentCode,
		OperatorEmployeeNo: user.EmployeeNo,
		VitalSigns: integration.EmergencyVitalSigns{
			Temperature: input.Temperature, HeartRate: input.HeartRate, RespiratoryRate: input.RespiratoryRate,
			OxygenUnmeasurable: input.OxygenUnmeasurable, OxygenSaturation: input.OxygenSaturation,
			PressureUnmeasurable: input.PressureUnmeasurable, SystolicPressure: input.SystolicPressure,
			DiastolicPressure: input.DiastolicPressure, BloodGlucose: input.BloodGlucose,
		},
	}
	registerCtx, cancelRegister := context.WithTimeout(ctx, s.policy.HISTimeout)
	encounter, registerErr := s.his.CreateEmergencyRegistration(registerCtx, request)
	cancelRegister()
	if registerErr != nil {
		externalErr := normalizeMemberExternalError("HIS", "CreateEmergencyRegistration", registerCtx, registerErr)
		s.recordExternalFailure(ctx, user, event, "HIS", "CreateEmergencyRegistration")
		return MassCasualtyMember{}, externalErr
	}
	encounter.EncounterID = strings.TrimSpace(encounter.EncounterID)
	if encounter.EncounterID == "" || encounter.AdmittedAt.IsZero() || (strings.TrimSpace(encounter.PatientID) != "" && strings.TrimSpace(encounter.PatientID) != patient.PatientID) {
		s.recordExternalFailure(ctx, user, event, "HIS", "CreateEmergencyRegistration")
		return MassCasualtyMember{}, &integration.Error{Kind: integration.ErrorUpstream, System: "HIS", Operation: "CreateEmergencyRegistration", Err: errors.New("HIS returned an incomplete encounter")}
	}

	draft := MassCasualtyMemberDraft{
		ExternalPatientID: patient.PatientID, ExternalEncounterID: encounter.EncounterID,
		VisitCard: input.VisitCard, PatientName: patient.Name, SexCode: firstNonEmpty(patient.SexCode, input.SexCode),
		AgeValue: input.AgeValue, AgeUnitCode: input.AgeUnitCode, Phone: patient.PhoneNumber,
		DepartmentCode: input.DepartmentCode, DepartmentName: strings.TrimSpace(encounter.Department),
		PrincipalName: user.RealName, TriageNurseName: user.RealName,
		TriagedAt: encounter.AdmittedAt.In(time.Local).Format("2006-01-02 15:04:05"),
	}
	return s.repository.CreateMassCasualtyMemberAudited(ctx, projectID, eventID, user, draft, event)
}

// recordExternalFailure 记录外部系统，并保持调用方约定的输入、输出和错误边界。
func (s *MassCasualtyMemberService) recordExternalFailure(ctx context.Context, user model.User, event AuditEvent, system, operation string) {
	_ = s.repository.RecordMassCasualtyMemberAudit(ctx, user, event, map[string]any{
		"outcome": "FAILED", "externalSystem": system, "externalOperation": operation,
	})
}

// normalizeMemberPage 归一化成员页面，并保持调用方约定的输入、输出和错误边界。
func normalizeMemberPage(pageNum, pageSize *int) bool {
	if *pageNum <= 0 {
		*pageNum = 1
	}
	if *pageSize <= 0 {
		*pageSize = 100
	}
	return *pageSize <= maxMassCasualtyMemberPageSize
}

// validMemberDateRange 执行成员日期，并保持调用方约定的输入、输出和错误边界。
func validMemberDateRange(start, end string) bool {
	if start == "" && end == "" {
		return true
	}
	if start == "" || end == "" {
		return false
	}
	startDate, startErr := time.ParseInLocation("2006-01-02", start, time.Local)
	endDate, endErr := time.ParseInLocation("2006-01-02", end, time.Local)
	return startErr == nil && endErr == nil && !endDate.Before(startDate)
}

// normalizeEmergencyInput 归一化急诊输入，并保持调用方约定的输入、输出和错误边界。
func normalizeEmergencyInput(input *MassCasualtyEmergencyInput) bool {
	input.VisitCard = strings.TrimSpace(input.VisitCard)
	input.PatientName = strings.TrimSpace(input.PatientName)
	input.SexCode = strings.TrimSpace(input.SexCode)
	input.AgeValue = strings.TrimSpace(input.AgeValue)
	input.AgeUnitCode = strings.TrimSpace(input.AgeUnitCode)
	input.DepartmentCode = strings.TrimSpace(input.DepartmentCode)
	input.Temperature = strings.TrimSpace(input.Temperature)
	input.HeartRate = strings.TrimSpace(input.HeartRate)
	input.RespiratoryRate = strings.TrimSpace(input.RespiratoryRate)
	input.OxygenSaturation = strings.TrimSpace(input.OxygenSaturation)
	input.SystolicPressure = strings.TrimSpace(input.SystolicPressure)
	input.DiastolicPressure = strings.TrimSpace(input.DiastolicPressure)
	input.BloodGlucose = strings.TrimSpace(input.BloodGlucose)
	if input.VisitCard == "" || len(input.VisitCard) > 100 || input.PatientName == "" || len(input.PatientName) > 150 || input.SexCode == "" || len(input.SexCode) > 32 || input.DepartmentCode == "" || len(input.DepartmentCode) > 100 {
		return false
	}
	if input.AgeValue == "" || len(input.AgeValue) > 32 || !massCasualtyDecimal.MatchString(input.AgeValue) || len(input.AgeUnitCode) > 32 {
		return false
	}
	for _, value := range []string{input.Temperature, input.HeartRate, input.RespiratoryRate, input.OxygenSaturation, input.SystolicPressure, input.DiastolicPressure, input.BloodGlucose} {
		if value != "" && !massCasualtyDecimal.MatchString(value) {
			return false
		}
	}
	return input.Temperature != ""
}

// normalizeMemberExternalError 归一化成员外部系统错误，并保持调用方约定的输入、输出和错误边界。
func normalizeMemberExternalError(system, operation string, callCtx context.Context, err error) error {
	var externalErr *integration.Error
	if errors.As(err, &externalErr) {
		return err
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(callCtx.Err(), context.DeadlineExceeded) {
		return &integration.Error{Kind: integration.ErrorTimeout, System: system, Operation: operation, Err: err}
	}
	return &integration.Error{Kind: integration.ErrorUpstream, System: system, Operation: operation, Err: err}
}

// firstNonEmpty 按参数顺序返回首个去除空白后仍非空的字符串。
func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}
