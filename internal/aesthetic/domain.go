package aesthetic

import (
	"errors"
	"time"
)

var (
	ErrNotFound             = errors.New("aesthetic record not found")
	ErrConflict             = errors.New("aesthetic record conflict")
	ErrVersionConflict      = errors.New("aesthetic record version conflict")
	ErrInvalidTransition    = errors.New("invalid aesthetic state transition")
	ErrAppointmentConflict  = errors.New("aesthetic appointment conflicts with an existing resource booking")
	ErrIdempotencyConflict  = errors.New("idempotency key was used for a different request")
	ErrRefundExceedsPayment = errors.New("refund exceeds the confirmed payment balance")
	ErrDailyCloseLocked     = errors.New("daily close is locked")
	ErrSignatureEvidence    = errors.New("signature evidence is incomplete")
	ErrFileEvidence         = errors.New("platform file evidence is invalid")
	ErrInvalidInput         = errors.New("invalid aesthetic input")
)

type Actor struct {
	ProjectID int64
	UserID    int64
	Name      string
}

// Money is a CNY decimal string with exactly two fractional digits. JSON uses a
// string so values never pass through binary floating point.
type Money string

type Customer struct {
	ID            int64      `json:"customerId"`
	ProjectID     int64      `json:"projectId"`
	CustomerNo    string     `json:"customerNo"`
	MPIPatientID  string     `json:"mpiPatientId,omitempty"`
	FullName      string     `json:"fullName"`
	PreferredName string     `json:"preferredName,omitempty"`
	Mobile        string     `json:"mobile,omitempty"`
	WechatID      string     `json:"wechatId,omitempty"`
	Gender        string     `json:"gender,omitempty"`
	BirthDate     *time.Time `json:"birthDate,omitempty"`
	Source        string     `json:"source,omitempty"`
	AllergyNotes  string     `json:"allergyNotes,omitempty"`
	Status        string     `json:"status"`
	Version       int64      `json:"version"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
}

type CustomerInput struct {
	CustomerNo    string     `json:"customerNo"`
	MPIPatientID  string     `json:"mpiPatientId"`
	FullName      string     `json:"fullName"`
	PreferredName string     `json:"preferredName"`
	Mobile        string     `json:"mobile"`
	WechatID      string     `json:"wechatId"`
	Gender        string     `json:"gender"`
	BirthDate     *time.Time `json:"birthDate"`
	Source        string     `json:"source"`
	AllergyNotes  string     `json:"allergyNotes"`
	Status        string     `json:"status"`
	Version       int64      `json:"version"`
}

type CatalogItem struct {
	ID              int64     `json:"catalogItemId"`
	ProjectID       int64     `json:"projectId"`
	ItemCode        string    `json:"itemCode"`
	Name            string    `json:"name"`
	Category        string    `json:"category"`
	Price           Money     `json:"price"`
	DurationMinutes int       `json:"durationMinutes"`
	Status          string    `json:"status"`
	Version         int64     `json:"version"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

type CatalogItemInput struct {
	ItemCode        string `json:"itemCode"`
	Name            string `json:"name"`
	Category        string `json:"category"`
	Price           Money  `json:"price"`
	DurationMinutes int    `json:"durationMinutes"`
	Status          string `json:"status"`
	Version         int64  `json:"version"`
}

type PackageItemInput struct {
	CatalogItemID int64 `json:"catalogItemId"`
	Quantity      int   `json:"quantity"`
	UnitPrice     Money `json:"unitPrice"`
}

type PackageInput struct {
	PackageCode string             `json:"packageCode"`
	Name        string             `json:"name"`
	Price       Money              `json:"price"`
	Status      string             `json:"status"`
	Items       []PackageItemInput `json:"items"`
}

type Package struct {
	ID          int64              `json:"packageId"`
	ProjectID   int64              `json:"projectId"`
	PackageCode string             `json:"packageCode"`
	Name        string             `json:"name"`
	Price       Money              `json:"price"`
	Status      string             `json:"status"`
	Version     int64              `json:"version"`
	Items       []PackageItemInput `json:"items"`
	CreatedAt   time.Time          `json:"createdAt"`
}

type Resource struct {
	ID               int64     `json:"resourceId"`
	ProjectID        int64     `json:"projectId"`
	ResourceCode     string    `json:"resourceCode"`
	Type             string    `json:"type"`
	Name             string    `json:"name"`
	SlotMinutes      int       `json:"slotMinutes"`
	ExternalUserID   int64     `json:"externalUserId,omitempty"`
	DepartmentID     int64     `json:"departmentId,omitempty"`
	AestheticStoreID int64     `json:"aestheticStoreId,omitempty"`
	Status           string    `json:"status"`
	Version          int64     `json:"version"`
	CreatedAt        time.Time `json:"createdAt"`
}

type ResourceInput struct {
	ResourceCode     string `json:"resourceCode"`
	Type             string `json:"type"`
	Name             string `json:"name"`
	SlotMinutes      int    `json:"slotMinutes"`
	ExternalUserID   int64  `json:"externalUserId"`
	DepartmentID     int64  `json:"departmentId"`
	AestheticStoreID int64  `json:"aestheticStoreId"`
	Status           string `json:"status"`
}

type WorkScheduleInput struct {
	ResourceID         int64  `json:"resourceId"`
	AestheticStoreID   int64  `json:"aestheticStoreId"`
	ShiftDefinitionID  int64  `json:"shiftDefinitionId"`
	EmployeeScheduleID int64  `json:"employeeScheduleId"`
	ScheduleDate       string `json:"scheduleDate"`
	StartTime          string `json:"startTime"`
	EndTime            string `json:"endTime"`
	Capacity           int    `json:"capacity"`
}

type WorkSchedule struct {
	ID                 int64  `json:"workScheduleId"`
	ProjectID          int64  `json:"projectId"`
	ResourceID         int64  `json:"resourceId"`
	AestheticStoreID   int64  `json:"aestheticStoreId,omitempty"`
	ShiftDefinitionID  int64  `json:"shiftDefinitionId,omitempty"`
	EmployeeScheduleID int64  `json:"employeeScheduleId,omitempty"`
	ScheduleDate       string `json:"scheduleDate"`
	StartTime          string `json:"startTime"`
	EndTime            string `json:"endTime"`
	Capacity           int    `json:"capacity"`
	Status             string `json:"status"`
	Version            int64  `json:"version"`
}

type Appointment struct {
	ID               int64     `json:"appointmentId"`
	ProjectID        int64     `json:"projectId"`
	CustomerID       int64     `json:"customerId"`
	ServiceStoreID   int64     `json:"serviceStoreId"`
	AppointmentNo    string    `json:"appointmentNo"`
	AppointmentType  string    `json:"appointmentType"`
	ScheduledStart   time.Time `json:"scheduledStart"`
	ScheduledEnd     time.Time `json:"scheduledEnd"`
	ConsultantUserID int64     `json:"consultantUserId,omitempty"`
	DepartmentID     int64     `json:"departmentId,omitempty"`
	Status           string    `json:"status"`
	Notes            string    `json:"notes,omitempty"`
	ResourceIDs      []int64   `json:"resourceIds"`
	Version          int64     `json:"version"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

type AppointmentInput struct {
	CustomerID       int64     `json:"customerId"`
	ServiceStoreID   int64     `json:"serviceStoreId"`
	AppointmentNo    string    `json:"appointmentNo"`
	AppointmentType  string    `json:"appointmentType"`
	ScheduledStart   time.Time `json:"scheduledStart"`
	ScheduledEnd     time.Time `json:"scheduledEnd"`
	ConsultantUserID int64     `json:"consultantUserId"`
	DepartmentID     int64     `json:"departmentId"`
	Notes            string    `json:"notes"`
	ResourceIDs      []int64   `json:"resourceIds"`
}

type PlanItemInput struct {
	TreatmentPlanItemID int64  `json:"treatmentPlanItemId,omitempty"`
	CatalogItemID       int64  `json:"catalogItemId"`
	PackageID           int64  `json:"packageId"`
	Description         string `json:"description"`
	Quantity            int    `json:"quantity"`
	UnitPrice           Money  `json:"unitPrice"`
}

type ConsultationPlanInput struct {
	ConsultationID int64           `json:"consultationId"`
	AppointmentID  int64           `json:"appointmentId"`
	CustomerID     int64           `json:"customerId"`
	PlanNo         string          `json:"planNo"`
	Title          string          `json:"title"`
	Summary        string          `json:"summary"`
	OwnerUserID    int64           `json:"ownerUserId"`
	Items          []PlanItemInput `json:"items"`
}

type ConsultationPlan struct {
	ConsultationID int64           `json:"consultationId,omitempty"`
	AppointmentID  int64           `json:"appointmentId,omitempty"`
	ID             int64           `json:"treatmentPlanId"`
	ProjectID      int64           `json:"projectId"`
	CustomerID     int64           `json:"customerId"`
	PlanNo         string          `json:"planNo"`
	Title          string          `json:"title"`
	Summary        string          `json:"summary"`
	OwnerUserID    int64           `json:"ownerUserId"`
	Status         string          `json:"status"`
	Version        int64           `json:"version"`
	Items          []PlanItemInput `json:"items"`
	CreatedAt      time.Time       `json:"createdAt"`
	UpdatedAt      time.Time       `json:"updatedAt"`
}

type ConsultationInput struct {
	ConsultationNo    string `json:"consultationNo"`
	CustomerID        int64  `json:"customerId"`
	AppointmentID     int64  `json:"appointmentId"`
	ConsultantUserID  int64  `json:"consultantUserId"`
	NeedsSummary      string `json:"needsSummary"`
	Contraindications string `json:"contraindications"`
	Recommendation    string `json:"recommendation"`
}

type Consultation struct {
	ID                int64     `json:"consultationId"`
	ProjectID         int64     `json:"projectId"`
	ConsultationNo    string    `json:"consultationNo"`
	CustomerID        int64     `json:"customerId"`
	AppointmentID     int64     `json:"appointmentId,omitempty"`
	ConsultantUserID  int64     `json:"consultantUserId"`
	NeedsSummary      string    `json:"needsSummary"`
	Contraindications string    `json:"contraindications"`
	Recommendation    string    `json:"recommendation"`
	Status            string    `json:"status"`
	Version           int64     `json:"version"`
	CreatedAt         time.Time `json:"createdAt"`
}
