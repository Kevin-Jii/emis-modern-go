// Package equipment（设备）提供设备档案、借用、维修和外部患者信息协同能力。
//
// 文件名称：service.go
// 功能说明：实现服务相关的核心逻辑与边界处理。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package equipment

import (
	"context"
	"errors"
	"strings"
	"time"

	"emis-unified-go/internal/integration"
	"emis-unified-go/internal/model"
)

const (
	// DeviceStateAvailable 定义设备状态可用使用的固定值或共享状态。
	DeviceStateAvailable = "AVAILABLE"
	// DeviceStateLoaned 定义设备状态使用的固定值或共享状态。
	DeviceStateLoaned = "LOANED"
	// DeviceStateRepairing 定义设备状态使用的固定值或共享状态。
	DeviceStateRepairing = "REPAIRING"
	// LoanStateBorrowed 定义借用状态使用的固定值或共享状态。
	LoanStateBorrowed = "BORROWED"
	// LoanStateReturned 定义借用状态使用的固定值或共享状态。
	LoanStateReturned = "RETURNED"
	// RepairStateInProgress 定义维修状态使用的固定值或共享状态。
	RepairStateInProgress = "IN_PROGRESS"
	// RepairStateCompleted 定义维修状态使用的固定值或共享状态。
	RepairStateCompleted = "COMPLETED"
)

var (
	// ErrInvalidDevice 定义相关设备使用的固定值或共享状态。
	ErrInvalidDevice = errors.New("设备字段无效")
	// ErrInvalidLoan 定义相关借用使用的固定值或共享状态。
	ErrInvalidLoan = errors.New("设备租借字段无效")
	// ErrInvalidRepair 定义相关维修使用的固定值或共享状态。
	ErrInvalidRepair = errors.New("设备维修字段无效")
	// ErrDeviceUnavailable 定义相关设备不可用状态使用的固定值或共享状态。
	ErrDeviceUnavailable = errors.New("设备当前状态不允许该操作")
)

// ActiveLoan 定义有效借用使用的数据结构。
type ActiveLoan struct {
	ID            int64  `json:"id"`
	BorrowerName  string `json:"borrowerName"`
	BorrowerPhone string `json:"borrowerPhone"`
	LentAt        string `json:"lentAt"`
	LenderName    string `json:"lenderName"`
	Version       int64  `json:"version"`
}

// ActiveRepair 定义有效维修使用的数据结构。
type ActiveRepair struct {
	ID         int64  `json:"id"`
	SentAt     string `json:"sentAt"`
	SenderName string `json:"senderName"`
	Version    int64  `json:"version"`
}

// Device 定义设备使用的数据结构。
type Device struct {
	ID             int64         `json:"id"`
	ProjectID      int64         `json:"projectId"`
	DeviceTypeCode string        `json:"deviceTypeCode"`
	DeviceTypeName string        `json:"deviceTypeName"`
	DeviceNumber   string        `json:"deviceNumber"`
	OrderNumber    int           `json:"orderNumber"`
	DeviceState    string        `json:"deviceState"`
	CreatorName    string        `json:"creatorName"`
	ActiveLoan     *ActiveLoan   `json:"activeLoan,omitempty"`
	ActiveRepair   *ActiveRepair `json:"activeRepair,omitempty"`
	DepartmentID   int64         `json:"departmentId"`
	OwnerUserID    int64         `json:"ownerUserId"`
	Status         string        `json:"status"`
	Version        int64         `json:"version"`
	CreatedAt      string        `json:"createdAt"`
	UpdatedAt      string        `json:"updatedAt"`
}

// DeviceInput 定义设备输入使用的数据结构。
type DeviceInput struct {
	DeviceTypeCode string `json:"deviceTypeCode"`
	DeviceNumber   string `json:"deviceNumber"`
	OrderNumber    int    `json:"orderNumber"`
	Version        int64  `json:"version"`
}

// DeviceQuery 定义设备查询使用的数据结构。
type DeviceQuery struct {
	DeviceTypeCode string
	DeviceState    string
	PageNum        int
	PageSize       int
}

// DevicePage 定义设备页面使用的数据结构。
type DevicePage struct {
	Rows     []Device `json:"rows"`
	Total    int      `json:"total"`
	PageNum  int      `json:"pageNum"`
	PageSize int      `json:"pageSize"`
}

// Loan 定义借用使用的数据结构。
type Loan struct {
	ID             int64  `json:"id"`
	ProjectID      int64  `json:"projectId"`
	DeviceID       int64  `json:"deviceId"`
	DeviceTypeCode string `json:"deviceTypeCode"`
	DeviceTypeName string `json:"deviceTypeName"`
	DeviceNumber   string `json:"deviceNumber"`
	BorrowerName   string `json:"borrowerName"`
	BorrowerPhone  string `json:"borrowerPhone"`
	LentAt         string `json:"lentAt"`
	LenderName     string `json:"lenderName"`
	ReturnedAt     string `json:"returnedAt"`
	ReceiverName   string `json:"receiverName"`
	LoanState      string `json:"loanState"`
	DepartmentID   int64  `json:"departmentId"`
	OwnerUserID    int64  `json:"ownerUserId"`
	Status         string `json:"status"`
	Version        int64  `json:"version"`
	CreatedAt      string `json:"createdAt"`
	UpdatedAt      string `json:"updatedAt"`
}

// LoanInput 定义借用输入使用的数据结构。
type LoanInput struct {
	BorrowerName     string `json:"borrowerName"`
	BorrowerPhone    string `json:"borrowerPhone"`
	LentAt           string `json:"lentAt"`
	LenderEmployeeNo string `json:"lenderEmployeeNo"`
	DeviceVersion    int64  `json:"deviceVersion"`
}

// LoanReturnInput 定义借用输入使用的数据结构。
type LoanReturnInput struct {
	ReturnedAt         string `json:"returnedAt"`
	ReceiverEmployeeNo string `json:"receiverEmployeeNo"`
	Version            int64  `json:"version"`
	DeviceVersion      int64  `json:"deviceVersion"`
}

// LoanQuery 定义借用查询使用的数据结构。
type LoanQuery struct {
	StartDate      string
	EndDate        string
	LoanState      string
	DeviceTypeCode string
	PageNum        int
	PageSize       int
}

// LoanPage 定义借用页面使用的数据结构。
type LoanPage struct {
	Rows     []Loan `json:"rows"`
	Total    int    `json:"total"`
	PageNum  int    `json:"pageNum"`
	PageSize int    `json:"pageSize"`
}

// Repair 定义维修使用的数据结构。
type Repair struct {
	ID             int64  `json:"id"`
	ProjectID      int64  `json:"projectId"`
	DeviceID       int64  `json:"deviceId"`
	DeviceTypeCode string `json:"deviceTypeCode"`
	DeviceTypeName string `json:"deviceTypeName"`
	DeviceNumber   string `json:"deviceNumber"`
	SentAt         string `json:"sentAt"`
	SenderName     string `json:"senderName"`
	CompletedAt    string `json:"completedAt"`
	ConfirmerName  string `json:"confirmerName"`
	RepairState    string `json:"repairState"`
	DepartmentID   int64  `json:"departmentId"`
	OwnerUserID    int64  `json:"ownerUserId"`
	Status         string `json:"status"`
	Version        int64  `json:"version"`
	CreatedAt      string `json:"createdAt"`
	UpdatedAt      string `json:"updatedAt"`
}

// RepairInput 定义维修输入使用的数据结构。
type RepairInput struct {
	SentAt        string `json:"sentAt"`
	DeviceVersion int64  `json:"deviceVersion"`
}

// RepairCompleteInput 定义维修输入使用的数据结构。
type RepairCompleteInput struct {
	CompletedAt   string `json:"completedAt"`
	Version       int64  `json:"version"`
	DeviceVersion int64  `json:"deviceVersion"`
}

// RepairQuery 定义维修查询使用的数据结构。
type RepairQuery struct {
	DeviceTypeCode string
	RepairState    string
	PageNum        int
	PageSize       int
}

// RepairPage 定义维修页面使用的数据结构。
type RepairPage struct {
	Rows     []Repair `json:"rows"`
	Total    int      `json:"total"`
	PageNum  int      `json:"pageNum"`
	PageSize int      `json:"pageSize"`
}

// Borrower 定义借用人使用的数据结构。
type Borrower struct {
	PatientID   string `json:"patientId"`
	Name        string `json:"name"`
	PhoneNumber string `json:"phoneNumber"`
	VisitCard   string `json:"visitCard"`
}

// AuditEvent 定义审计事件使用的数据结构。
type AuditEvent struct {
	Module string
	Action string
	Method string
	Path   string
	Detail string
	IP     string
}

// Repository 定义相关使用的接口契约。
type Repository interface {
	ListEquipmentDevices(context.Context, int64, model.User, DeviceQuery) (DevicePage, error)
	CreateEquipmentDeviceAudited(context.Context, int64, model.User, DeviceInput, AuditEvent) (Device, error)
	UpdateEquipmentDeviceAudited(context.Context, int64, int64, model.User, DeviceInput, AuditEvent) (Device, error)
	DeleteEquipmentDeviceAudited(context.Context, int64, int64, int64, model.User, AuditEvent) error
	ListEquipmentLoans(context.Context, int64, model.User, LoanQuery) (LoanPage, error)
	CreateEquipmentLoanAudited(context.Context, int64, int64, model.User, LoanInput, AuditEvent) (Loan, error)
	ReturnEquipmentLoanAudited(context.Context, int64, int64, int64, model.User, LoanReturnInput, AuditEvent) (Loan, error)
	ListEquipmentRepairs(context.Context, int64, model.User, RepairQuery) (RepairPage, error)
	CreateEquipmentRepairAudited(context.Context, int64, int64, model.User, RepairInput, AuditEvent) (Repair, error)
	CompleteEquipmentRepairAudited(context.Context, int64, int64, int64, model.User, RepairCompleteInput, AuditEvent) (Repair, error)
	RecordEquipmentAudit(context.Context, model.User, AuditEvent, map[string]any) error
}

// ExternalPolicy 定义外部系统使用的数据结构。
type ExternalPolicy struct {
	Timeout    time.Duration
	MaxRetries int
	RetryDelay time.Duration
}

// Service 定义服务使用的数据结构。
type Service struct {
	repository Repository
	mpi        integration.MPIClient
	policy     ExternalPolicy
}

// NewService 创建服务，并保持调用方约定的输入、输出和错误边界。
func NewService(repository Repository, mpi integration.MPIClient, policy ExternalPolicy) *Service {
	if policy.Timeout <= 0 {
		policy.Timeout = 5 * time.Second
	}
	if policy.RetryDelay <= 0 {
		policy.RetryDelay = 100 * time.Millisecond
	}
	return &Service{repository: repository, mpi: mpi, policy: policy}
}

// ListDevices 查询设备，并保持调用方约定的输入、输出和错误边界。
func (s *Service) ListDevices(ctx context.Context, projectID int64, user model.User, query DeviceQuery) (DevicePage, error) {
	if projectID <= 0 || s == nil || s.repository == nil {
		return DevicePage{}, ErrInvalidDevice
	}
	query.DeviceTypeCode = strings.TrimSpace(query.DeviceTypeCode)
	query.DeviceState = strings.ToUpper(strings.TrimSpace(query.DeviceState))
	if len(query.DeviceTypeCode) > 100 || !validOptionalState(query.DeviceState, DeviceStateAvailable, DeviceStateLoaned, DeviceStateRepairing) || !normalizePage(&query.PageNum, &query.PageSize, 500) {
		return DevicePage{}, ErrInvalidDevice
	}
	return s.repository.ListEquipmentDevices(ctx, projectID, user, query)
}

// CreateDevice 创建设备，并保持调用方约定的输入、输出和错误边界。
func (s *Service) CreateDevice(ctx context.Context, projectID int64, user model.User, input DeviceInput, event AuditEvent) (Device, error) {
	if projectID <= 0 || s == nil || s.repository == nil {
		return Device{}, ErrInvalidDevice
	}
	input.Version = 0
	if !normalizeDeviceInput(&input) {
		return Device{}, ErrInvalidDevice
	}
	return s.repository.CreateEquipmentDeviceAudited(ctx, projectID, user, input, event)
}

// UpdateDevice 更新设备，并保持调用方约定的输入、输出和错误边界。
func (s *Service) UpdateDevice(ctx context.Context, projectID, deviceID int64, user model.User, input DeviceInput, event AuditEvent) (Device, error) {
	if projectID <= 0 || deviceID <= 0 || s == nil || s.repository == nil || input.Version <= 0 || !normalizeDeviceInput(&input) {
		return Device{}, ErrInvalidDevice
	}
	return s.repository.UpdateEquipmentDeviceAudited(ctx, projectID, deviceID, user, input, event)
}

// DeleteDevice 删除设备，并保持调用方约定的输入、输出和错误边界。
func (s *Service) DeleteDevice(ctx context.Context, projectID, deviceID, version int64, user model.User, event AuditEvent) error {
	if projectID <= 0 || deviceID <= 0 || version <= 0 || s == nil || s.repository == nil {
		return ErrInvalidDevice
	}
	return s.repository.DeleteEquipmentDeviceAudited(ctx, projectID, deviceID, version, user, event)
}

// ListLoans 查询借用，并保持调用方约定的输入、输出和错误边界。
func (s *Service) ListLoans(ctx context.Context, projectID int64, user model.User, query LoanQuery) (LoanPage, error) {
	if projectID <= 0 || s == nil || s.repository == nil {
		return LoanPage{}, ErrInvalidLoan
	}
	query.StartDate = strings.TrimSpace(query.StartDate)
	query.EndDate = strings.TrimSpace(query.EndDate)
	query.LoanState = strings.ToUpper(strings.TrimSpace(query.LoanState))
	query.DeviceTypeCode = strings.TrimSpace(query.DeviceTypeCode)
	if !validDateRange(query.StartDate, query.EndDate) || !validOptionalState(query.LoanState, LoanStateBorrowed, LoanStateReturned) || len(query.DeviceTypeCode) > 100 || !normalizePage(&query.PageNum, &query.PageSize, 100) {
		return LoanPage{}, ErrInvalidLoan
	}
	return s.repository.ListEquipmentLoans(ctx, projectID, user, query)
}

// CreateLoan 创建借用，并保持调用方约定的输入、输出和错误边界。
func (s *Service) CreateLoan(ctx context.Context, projectID, deviceID int64, user model.User, input LoanInput, event AuditEvent) (Loan, error) {
	if projectID <= 0 || deviceID <= 0 || s == nil || s.repository == nil || !normalizeLoanInput(&input) {
		return Loan{}, ErrInvalidLoan
	}
	return s.repository.CreateEquipmentLoanAudited(ctx, projectID, deviceID, user, input, event)
}

// ReturnLoan 归还借用，并保持调用方约定的输入、输出和错误边界。
func (s *Service) ReturnLoan(ctx context.Context, projectID, deviceID, loanID int64, user model.User, input LoanReturnInput, event AuditEvent) (Loan, error) {
	input.ReturnedAt = strings.TrimSpace(input.ReturnedAt)
	input.ReceiverEmployeeNo = strings.TrimSpace(input.ReceiverEmployeeNo)
	if projectID <= 0 || deviceID <= 0 || loanID <= 0 || s == nil || s.repository == nil || input.Version <= 0 || input.DeviceVersion <= 0 || input.ReceiverEmployeeNo == "" || len(input.ReceiverEmployeeNo) > 100 || !validDateTime(input.ReturnedAt) {
		return Loan{}, ErrInvalidLoan
	}
	return s.repository.ReturnEquipmentLoanAudited(ctx, projectID, deviceID, loanID, user, input, event)
}

// ListRepairs 查询维修，并保持调用方约定的输入、输出和错误边界。
func (s *Service) ListRepairs(ctx context.Context, projectID int64, user model.User, query RepairQuery) (RepairPage, error) {
	if projectID <= 0 || s == nil || s.repository == nil {
		return RepairPage{}, ErrInvalidRepair
	}
	query.DeviceTypeCode = strings.TrimSpace(query.DeviceTypeCode)
	query.RepairState = strings.ToUpper(strings.TrimSpace(query.RepairState))
	if len(query.DeviceTypeCode) > 100 || !validOptionalState(query.RepairState, RepairStateInProgress, RepairStateCompleted) || !normalizePage(&query.PageNum, &query.PageSize, 100) {
		return RepairPage{}, ErrInvalidRepair
	}
	return s.repository.ListEquipmentRepairs(ctx, projectID, user, query)
}

// CreateRepair 创建维修，并保持调用方约定的输入、输出和错误边界。
func (s *Service) CreateRepair(ctx context.Context, projectID, deviceID int64, user model.User, input RepairInput, event AuditEvent) (Repair, error) {
	input.SentAt = strings.TrimSpace(input.SentAt)
	if projectID <= 0 || deviceID <= 0 || s == nil || s.repository == nil || input.DeviceVersion <= 0 || !validDateTime(input.SentAt) {
		return Repair{}, ErrInvalidRepair
	}
	return s.repository.CreateEquipmentRepairAudited(ctx, projectID, deviceID, user, input, event)
}

// CompleteRepair 完成维修，并保持调用方约定的输入、输出和错误边界。
func (s *Service) CompleteRepair(ctx context.Context, projectID, deviceID, repairID int64, user model.User, input RepairCompleteInput, event AuditEvent) (Repair, error) {
	input.CompletedAt = strings.TrimSpace(input.CompletedAt)
	if projectID <= 0 || deviceID <= 0 || repairID <= 0 || s == nil || s.repository == nil || input.Version <= 0 || input.DeviceVersion <= 0 || !validDateTime(input.CompletedAt) {
		return Repair{}, ErrInvalidRepair
	}
	return s.repository.CompleteEquipmentRepairAudited(ctx, projectID, deviceID, repairID, user, input, event)
}

// LookupBorrower 执行借用人，并保持调用方约定的输入、输出和错误边界。
func (s *Service) LookupBorrower(ctx context.Context, user model.User, visitCard string, event AuditEvent) (Borrower, error) {
	visitCard = strings.TrimSpace(visitCard)
	if s == nil || s.repository == nil || s.mpi == nil || visitCard == "" || len(visitCard) > 100 {
		return Borrower{}, ErrInvalidLoan
	}
	lookupCtx, cancel := context.WithTimeout(ctx, s.policy.Timeout)
	defer cancel()
	var patient integration.PatientSummary
	err := integration.Do(lookupCtx, integration.RetryPolicy{MaxRetries: s.policy.MaxRetries, Delay: s.policy.RetryDelay}, true, func(callCtx context.Context) error {
		var lookupErr error
		patient, lookupErr = s.mpi.GetPatientByCard(callCtx, visitCard)
		return lookupErr
	})
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(lookupCtx.Err(), context.DeadlineExceeded) {
			err = &integration.Error{Kind: integration.ErrorTimeout, System: "MPI", Operation: "GetPatientByCard", Err: err}
		} else {
			var externalError *integration.Error
			if !errors.As(err, &externalError) {
				err = &integration.Error{Kind: integration.ErrorUpstream, System: "MPI", Operation: "GetPatientByCard", Err: err}
			}
		}
		_ = s.repository.RecordEquipmentAudit(ctx, user, event, map[string]any{"outcome": "FAILED", "externalSystem": "MPI"})
		return Borrower{}, err
	}
	if strings.TrimSpace(patient.Name) == "" {
		_ = s.repository.RecordEquipmentAudit(ctx, user, event, map[string]any{"outcome": "INVALID_RESPONSE", "externalSystem": "MPI"})
		return Borrower{}, &integration.Error{Kind: integration.ErrorUpstream, System: "MPI", Operation: "GetPatientByCard", Err: errors.New("MPI returned an empty patient name")}
	}
	if err := s.repository.RecordEquipmentAudit(ctx, user, event, map[string]any{"outcome": "SUCCESS", "externalSystem": "MPI"}); err != nil {
		return Borrower{}, err
	}
	return Borrower{PatientID: patient.PatientID, Name: patient.Name, PhoneNumber: patient.PhoneNumber, VisitCard: patient.VisitCard}, nil
}

// normalizeDeviceInput 归一化设备输入，并保持调用方约定的输入、输出和错误边界。
func normalizeDeviceInput(input *DeviceInput) bool {
	input.DeviceTypeCode = strings.TrimSpace(input.DeviceTypeCode)
	input.DeviceNumber = strings.TrimSpace(input.DeviceNumber)
	return input.DeviceTypeCode != "" && len(input.DeviceTypeCode) <= 100 && input.DeviceNumber != "" && len(input.DeviceNumber) <= 100 && input.OrderNumber > 0 && input.OrderNumber <= 1_000_000
}

// normalizeLoanInput 归一化借用输入，并保持调用方约定的输入、输出和错误边界。
func normalizeLoanInput(input *LoanInput) bool {
	input.BorrowerName = strings.TrimSpace(input.BorrowerName)
	input.BorrowerPhone = strings.TrimSpace(input.BorrowerPhone)
	input.LentAt = strings.TrimSpace(input.LentAt)
	input.LenderEmployeeNo = strings.TrimSpace(input.LenderEmployeeNo)
	return input.BorrowerName != "" && len(input.BorrowerName) <= 150 && len(input.BorrowerPhone) <= 50 && input.LenderEmployeeNo != "" && len(input.LenderEmployeeNo) <= 100 && input.DeviceVersion > 0 && validDateTime(input.LentAt)
}

// normalizePage 归一化页面，并保持调用方约定的输入、输出和错误边界。
func normalizePage(pageNum, pageSize *int, maxSize int) bool {
	if *pageNum <= 0 {
		*pageNum = 1
	}
	if *pageSize <= 0 {
		*pageSize = 20
	}
	return *pageSize <= maxSize
}

// validDateTime 执行日期，并保持调用方约定的输入、输出和错误边界。
func validDateTime(value string) bool {
	_, err := time.ParseInLocation("2006-01-02 15:04:05", value, time.Local)
	return err == nil
}

// validDateRange 执行日期，并保持调用方约定的输入、输出和错误边界。
func validDateRange(start, end string) bool {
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

// validOptionalState 执行状态，并保持调用方约定的输入、输出和错误边界。
func validOptionalState(value string, allowed ...string) bool {
	if value == "" {
		return true
	}
	for _, candidate := range allowed {
		if value == candidate {
			return true
		}
	}
	return false
}
