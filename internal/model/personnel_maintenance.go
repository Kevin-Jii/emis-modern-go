// Package model（业务模块）提供的能力包括：业务数据模型、请求对象与响应对象定义。
//
// 文件名称：personnel_maintenance.go
// 功能说明：定义人员维护相关的领域模型、输入结构和输出结构。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package model

// PersonnelBasicInfoModule 定义人员模块使用的固定值或共享状态。
const (
	PersonnelBasicInfoModule          = "PERSONNEL_BASIC_INFO"
	PersonnelDoctorHandoverModule     = "PERSONNEL_DOCTOR_HANDOVER"
	PersonnelMeetingHandoverModule    = "PERSONNEL_MEETING_HANDOVER"
	PersonnelScheduleModule           = "PERSONNEL_SCHEDULE"
	PersonnelShiftChangeModule        = "PERSONNEL_SHIFT_CHANGE"
	PersonnelShiftDocumentModule      = "PERSONNEL_SHIFT_DOCUMENT_CHANGE"
	PersonnelShiftMaintenanceModule   = "PERSONNEL_SHIFT_MAINTENANCE"
	PersonnelHandoverKindNurse        = "NURSE"
	PersonnelHandoverKindDoctor       = "DOCTOR"
	PersonnelMaintenanceActiveStatus  = "ACTIVE"
	PersonnelMaintenanceDeletedStatus = "DELETED"
)

type PersonnelAuditEvent struct {
	Module string
	Action string
	Method string
	Path   string
	IP     string
	Detail string
}

type PersonnelPageQuery struct {
	Condition string
	PageNum   int
	PageSize  int
}

type PersonnelStaff struct {
	StaffID           int64    `json:"staffId"`
	ProjectID         int64    `json:"projectId"`
	UserID            int64    `json:"userId"`
	EmpID             string   `json:"empId"`
	EmpName           string   `json:"empName"`
	Sex               string   `json:"sex"`
	Phone             string   `json:"phone"`
	DepartmentID      int64    `json:"departmentId"`
	Department        string   `json:"departmentName"`
	RoleKeys          []string `json:"roleKeys"`
	Position          string   `json:"position"`
	IdentityNo        string   `json:"idcard"`
	Hierarchy         string   `json:"hierarchy"`
	Education         string   `json:"education"`
	EmploymentDate    string   `json:"jobIndate"`
	EmergencyDate     string   `json:"jizhenIndate"`
	WorkHistory       string   `json:"workHistory"`
	SortNumber        int      `json:"sortNum"`
	DepartmentIDScope int64    `json:"-"`
	OwnerUserID       int64    `json:"-"`
	Version           int64    `json:"version"`
	CreatedAt         string   `json:"createTime"`
	UpdatedAt         string   `json:"updateTime"`
}

type PersonnelStaffPage struct {
	Rows     []PersonnelStaff `json:"rows"`
	Total    int              `json:"total"`
	PageNum  int              `json:"pageNum"`
	PageSize int              `json:"pageSize"`
}

type PersonnelCandidate struct {
	UserID       int64    `json:"userId"`
	EmpID        string   `json:"empId"`
	EmpName      string   `json:"empName"`
	Sex          string   `json:"sex"`
	Phone        string   `json:"phone"`
	DepartmentID int64    `json:"departmentId"`
	Department   string   `json:"departmentName"`
	RoleKeys     []string `json:"roleKeys"`
}

type PersonnelCandidatePage struct {
	Rows     []PersonnelCandidate `json:"rows"`
	Total    int                  `json:"total"`
	PageNum  int                  `json:"pageNum"`
	PageSize int                  `json:"pageSize"`
}

type PersonnelStaffAssignmentInput struct {
	EmployeeNumbers []string `json:"employeeNumbers"`
}

type PersonnelStaffUpdateInput struct {
	StaffID        int64  `json:"staffId"`
	DisplayName    string `json:"empName"`
	Sex            string `json:"sex"`
	Phone          string `json:"phone"`
	Position       string `json:"position"`
	IdentityNo     string `json:"idcard"`
	Hierarchy      string `json:"hierarchy"`
	Education      string `json:"education"`
	EmploymentDate string `json:"jobIndate"`
	EmergencyDate  string `json:"jizhenIndate"`
	WorkHistory    string `json:"workHistory"`
	Version        int64  `json:"version"`
}

type PersonnelStaffOrderInput struct {
	StaffID    int64 `json:"staffId"`
	SortNumber int   `json:"sortNum"`
	Version    int64 `json:"version"`
}

type PersonnelStaffOrderBatchInput struct {
	Rows []PersonnelStaffOrderInput `json:"rows"`
}

type PersonnelShift struct {
	BanciID    int64  `json:"banciId"`
	ProjectID  int64  `json:"projectId"`
	BanciName  string `json:"banciName"`
	StartTime  string `json:"startBsz"`
	EndTime    string `json:"endBsz"`
	Duration   string `json:"bancisd"`
	TimeRange  string `json:"banshizhi"`
	Foreground string `json:"qjColor"`
	Background string `json:"bjColor"`
	FontSize   int    `json:"typefaceSize"`
	Bold       bool   `json:"bold"`
	UseFlag    int    `json:"useflag"`
	SortNumber int    `json:"sortNum"`
	Version    int64  `json:"version"`
	CreatedAt  string `json:"createTime"`
	UpdatedAt  string `json:"updateTime"`
}

type PersonnelShiftPage struct {
	Rows     []PersonnelShift `json:"rows"`
	Total    int              `json:"total"`
	PageNum  int              `json:"pageNum"`
	PageSize int              `json:"pageSize"`
}

type PersonnelShiftQuery struct {
	Name     string
	UseFlag  *int
	PageNum  int
	PageSize int
}

type PersonnelShiftInput struct {
	BanciID    int64  `json:"banciId"`
	BanciName  string `json:"banciName"`
	StartTime  string `json:"startBsz"`
	EndTime    string `json:"endBsz"`
	Foreground string `json:"qjColor"`
	Background string `json:"bjColor"`
	FontSize   int    `json:"typefaceSize"`
	Bold       bool   `json:"bold"`
	UseFlag    int    `json:"useflag"`
	Version    int64  `json:"version"`
}

type PersonnelShiftStateInput struct {
	BanciID int64 `json:"banciId"`
	UseFlag int   `json:"useflag"`
	Version int64 `json:"version"`
}

type PersonnelShiftReorderInput struct {
	FirstShiftID  int64 `json:"banciId1"`
	SecondShiftID int64 `json:"banciId2"`
	FirstVersion  int64 `json:"version1"`
	SecondVersion int64 `json:"version2"`
}

type PersonnelScheduleRow struct {
	StaffID   int64             `json:"staffId"`
	UserID    int64             `json:"userId"`
	EmpID     string            `json:"empid"`
	EmpName   string            `json:"empname"`
	Hierarchy string            `json:"cengji"`
	Seniority string            `json:"gongling"`
	Paiban    map[string]*int64 `json:"paiban"`
	Versions  map[string]int64  `json:"versions"`
}

type PersonnelWeeklySchedule struct {
	WeekDates []string               `json:"weekDates"`
	Rows      []PersonnelScheduleRow `json:"rows"`
}

type PersonnelWeeklyScheduleInput struct {
	WeekDates []string               `json:"weekDates"`
	Rows      []PersonnelScheduleRow `json:"rows"`
}

type PersonnelHandoverDetail struct {
	EmergencySequence  int64  `json:"emgSeq"`
	BedNumber          string `json:"yscw"`
	PatientName        string `json:"cstName"`
	PatientSex         string `json:"cstSex"`
	PatientAge         string `json:"cstAge"`
	BirthDate          string `json:"cstBrithday"`
	TriageTime         string `json:"emgDat"`
	TriageLevel        string `json:"fzdj"`
	RescueTime         string `json:"rqsjDat"`
	Diagnosis          string `json:"hzzd"`
	BriefHistory       string `json:"hzJybs"`
	NursingProblem     string `json:"hzZyhlwt"`
	Recommendation     string `json:"czjy"`
	ExpectedDepartment string `json:"ysks"`
	RejectionReason    string `json:"jsyy"`
	BedsideNurse       string `json:"gchs"`
}

type PersonnelHandover struct {
	JJID                 int64                     `json:"jjid"`
	ProjectID            int64                     `json:"projectId"`
	JobFlag              int                       `json:"jobFlag"`
	ShiftID              *int64                    `json:"jjbc,omitempty"`
	OutgoingEmployeeNos  []string                  `json:"outgoingEmployeeNumbers"`
	OutgoingNames        []string                  `json:"outgoingNames"`
	SuccessorEmployeeNos []string                  `json:"successorEmployeeNumbers"`
	SuccessorNames       []string                  `json:"successorNames"`
	JiaoID               string                    `json:"jiaoId"`
	JiaoName             string                    `json:"jiaoName"`
	JbrID                string                    `json:"jbrId"`
	JbrName              string                    `json:"jbrName"`
	Summary              string                    `json:"fzrsTjms"`
	Announcements        string                    `json:"announcements"`
	Details              []PersonnelHandoverDetail `json:"jieBanMxList"`
	CreateID             string                    `json:"createId"`
	CreateName           string                    `json:"createName"`
	AffirmedAt           string                    `json:"affirmTime"`
	PatientCount         int                       `json:"jbhzrs"`
	DepartmentID         int64                     `json:"-"`
	OwnerUserID          int64                     `json:"-"`
	Version              int64                     `json:"version"`
	CreatedAt            string                    `json:"createTime"`
	UpdatedAt            string                    `json:"updateTime"`
}

type PersonnelHandoverInput struct {
	JJID                 int64                     `json:"jjid"`
	JobFlag              int                       `json:"jobFlag"`
	ShiftID              *int64                    `json:"jjbc"`
	OutgoingEmployeeNos  []string                  `json:"outgoingEmployeeNumbers"`
	SuccessorEmployeeNos []string                  `json:"successorEmployeeNumbers"`
	Summary              string                    `json:"fzrsTjms"`
	Announcements        string                    `json:"announcements"`
	Details              []PersonnelHandoverDetail `json:"details"`
	Version              int64                     `json:"version"`
}

type PersonnelHandoverQuery struct {
	JobFlag   int
	StartDate string
	EndDate   string
	PageNum   int
	PageSize  int
}

type PersonnelHandoverPage struct {
	Rows     []PersonnelHandover `json:"rows"`
	Total    int                 `json:"total"`
	PageNum  int                 `json:"pageNum"`
	PageSize int                 `json:"pageSize"`
}

type PersonnelUserReference struct {
	UserID       int64    `json:"userId"`
	EmployeeNo   string   `json:"USERNO"`
	Name         string   `json:"USERNAME"`
	DepartmentID int64    `json:"departmentId"`
	Department   string   `json:"departmentName"`
	RoleKeys     []string `json:"roleKeys"`
}

type PersonnelMorningMeeting struct {
	ID                int64  `json:"id"`
	ProjectID         int64  `json:"projectId"`
	MeetingDate       string `json:"meetingDate"`
	SourceReference   string `json:"sourceReference"`
	EmergencySequence int64  `json:"emgSeq"`
	VisitCard         string `json:"vstCad"`
	BedNumber         string `json:"bedNum"`
	BedPlace          string `json:"bedPlace"`
	PatientName       string `json:"cstNam"`
	PatientSex        string `json:"cstSex"`
	PatientAge        string `json:"cstAge"`
	AdmissionTime     string `json:"ryDate"`
	RescueTime        string `json:"rqDate"`
	Diagnosis         string `json:"hzzd"`
	ChiefComplaint    string `json:"preDgnCod"`
	SpecialItems      string `json:"ycxm"`
	ConditionChange   string `json:"bqbh"`
	EmergencyMeasures string `json:"jjcs"`
	NursingContent    string `json:"zdnr"`
	DepartmentID      int64  `json:"-"`
	OwnerUserID       int64  `json:"-"`
	Version           int64  `json:"version"`
	CreatedAt         string `json:"createTime"`
	UpdatedAt         string `json:"updateTime"`
}

type PersonnelMorningMeetingInput struct {
	ID                int64  `json:"id"`
	MeetingDate       string `json:"meetingDate"`
	SourceReference   string `json:"sourceReference"`
	EmergencySequence int64  `json:"emgSeq"`
	VisitCard         string `json:"vstCad"`
	BedNumber         string `json:"bedNum"`
	BedPlace          string `json:"bedPlace"`
	PatientName       string `json:"cstNam"`
	PatientSex        string `json:"cstSex"`
	PatientAge        string `json:"cstAge"`
	AdmissionTime     string `json:"ryDate"`
	RescueTime        string `json:"rqDate"`
	Diagnosis         string `json:"hzzd"`
	ChiefComplaint    string `json:"preDgnCod"`
	SpecialItems      string `json:"ycxm"`
	ConditionChange   string `json:"bqbh"`
	EmergencyMeasures string `json:"jjcs"`
	NursingContent    string `json:"zdnr"`
	Version           int64  `json:"version"`
}

type PersonnelMorningMeetingQuery struct {
	BeginDate   string
	PatientName string
	BedPlace    string
	PageNum     int
	PageSize    int
}

type PersonnelMorningMeetingPage struct {
	Rows     []PersonnelMorningMeeting `json:"rows"`
	Total    int                       `json:"total"`
	PageNum  int                       `json:"pageNum"`
	PageSize int                       `json:"pageSize"`
}
