package model

import "time"

type User struct {
	ID                 int64                      `json:"userId"`
	Username           string                     `json:"userName"`
	EmployeeNo         string                     `json:"employeeNo"`
	PasswordHash       string                     `json:"-"`
	RealName           string                     `json:"empName"`
	NickName           string                     `json:"nickName"`
	DeptID             int64                      `json:"deptId"`
	DeptName           string                     `json:"deptName"`
	Phone              string                     `json:"phonenumber"`
	Email              string                     `json:"email"`
	Avatar             string                     `json:"avatar"`
	Sex                string                     `json:"sex"`
	Status             string                     `json:"status"`
	HospitalCode       string                     `json:"hospitalCode"`
	HospitalRDN        string                     `json:"hospitalRdn"`
	HospitalName       string                     `json:"hospitalName"`
	Roles              []string                   `json:"roles,omitempty"`
	Permissions        []string                   `json:"permissions,omitempty"`
	ProjectRoles       map[int64][]string         `json:"-"`
	ProjectPermissions map[int64][]string         `json:"-"`
	ProjectAdmins      map[int64]bool             `json:"-"`
	ProjectMenuGrants  map[int64]map[int64]uint64 `json:"-"`
	ProjectRoleIDs     map[int64][]int64          `json:"-"`
	ProjectDataScopes  map[int64][]DataScopeGrant `json:"-"`
	CreatedAt          time.Time                  `json:"createTime"`
}

type Department struct {
	ID        int64  `json:"deptId"`
	ProjectID int64  `json:"projectId"`
	ParentID  int64  `json:"parentId"`
	Name      string `json:"deptName"`
	Code      string `json:"deptCode"`
	OrderNum  int    `json:"orderNum"`
	Status    string `json:"status"`
}

type Role struct {
	ID           int64  `json:"roleId"`
	ProjectID    int64  `json:"projectId"`
	ParentRoleID int64  `json:"parentRoleId"`
	Name         string `json:"roleName"`
	Key          string `json:"roleKey"`
	IsAdmin      bool   `json:"isAdmin"`
	RoleLevel    int    `json:"roleLevel"`
	CanDelegate  bool   `json:"canDelegate"`
	DataScope    string `json:"dataScope"`
	ValidFrom    string `json:"validFrom"`
	ValidUntil   string `json:"validUntil"`
	Status       string `json:"status"`
	Remark       string `json:"remark"`
}

type DataScopeGrant struct {
	RoleID        int64   `json:"roleId"`
	Scope         string  `json:"scope"`
	DepartmentIDs []int64 `json:"departmentIds"`
}

type Campus struct {
	ID          int64  `json:"campusId"`
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Enabled     bool   `json:"enabled"`
}

type Project struct {
	ID          int64  `json:"id"`
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
	BaseURL     string `json:"baseUrl"`
	Enabled     bool   `json:"enabled"`
	SystemID    string `json:"systemId"`
}

type Menu struct {
	ID           int64  `json:"menuId"`
	ProjectID    int64  `json:"projectId"`
	ParentID     int64  `json:"parentId"`
	Name         string `json:"menuName"`
	Path         string `json:"path"`
	Component    string `json:"component"`
	MenuType     string `json:"menuType"`
	ModuleCode   string `json:"moduleCode"`
	CustomAction string `json:"customAction"`
	Permission   string `json:"perms"`
	Icon         string `json:"icon"`
	OrderNum     int    `json:"orderNum"`
	Visible      string `json:"visible"`
	Status       string `json:"status"`
}

// IframePrintCapability describes the intentionally narrow server boundary
// for the legacy hidden print route. The payload is owned by the parent DOM.
type IframePrintCapability struct {
	ModuleCode         string `json:"moduleCode"`
	SourcePrefix       string `json:"sourcePrefix"`
	TableName          string `json:"tableName"`
	Status             string `json:"status"`
	PayloadSource      string `json:"payloadSource"`
	ServerDataContract bool   `json:"serverDataContract"`
	Message            string `json:"message"`
}

// NotMenuIframeAvailability describes the migration boundary for the legacy
// not-menu-iframe route. The old application carries the target URL inside a
// dynamic menu component string, but no independently verifiable resource
// contract exists for that value yet.
type NotMenuIframeAvailability struct {
	ProjectID    int64  `json:"projectId"`
	ModuleCode   string `json:"moduleCode"`
	SourcePrefix string `json:"sourcePrefix"`
	TableName    string `json:"tableName"`
	Status       string `json:"status"`
	Reason       string `json:"reason"`
}

type PortalMenu struct {
	ID         int64  `json:"menuId"`
	GroupKey   string `json:"groupKey"`
	GroupName  string `json:"groupName"`
	Name       string `json:"menuName"`
	Path       string `json:"path"`
	Permission string `json:"perms"`
	Icon       string `json:"icon"`
	OrderNum   int    `json:"orderNum"`
	Visible    string `json:"visible"`
	Status     string `json:"status"`
}

type Token struct {
	Value     string
	UserID    int64
	ExpiresAt time.Time
}

type Page struct {
	Rows  any `json:"rows"`
	Total int `json:"total"`
}

// Patient is the normalized patient-list row shared by the new API and the
// legacy EMIS compatibility endpoints. The JSON names intentionally follow
// the existing Vue views so the business page can migrate without remapping
// every column at once.
type Patient struct {
	PatientID          int64  `json:"patientId"`
	ProjectID          int64  `json:"projectId"`
	EmgSeq             int64  `json:"emgSeq"`
	BingrenID          string `json:"bingrenid"`
	VstCad             string `json:"vstCad"`
	Mzh                string `json:"mzh"`
	Binganhao          string `json:"binganhao"`
	SqlInpatientNum    string `json:"sqlInpatientNum"`
	CstNam             string `json:"cstNam"`
	CstSexCod          string `json:"cstSexCod"`
	CstSexCodName      string `json:"cstSexCodName"`
	IdNbr              string `json:"idNbr"`
	PheNbr             string `json:"pheNbr"`
	CstAdr             string `json:"cstAdr"`
	BthDat             string `json:"bthDat"`
	CstAge             string `json:"cstAge"`
	CstAgeCod          string `json:"cstAgeCod"`
	CstAgeCodeNam      string `json:"cstAgeCodeNam"`
	EmgDat             string `json:"emgDat"`
	EmgDepCod          string `json:"emgDepCod"`
	EmgDepCodName      string `json:"emgDepCodName"`
	EmgAreCodName      string `json:"emgAreCodName"`
	EmgFkCode          string `json:"emgFkCode"`
	EmgFkCodName       string `json:"emgFkCodName"`
	PreDgnCod          string `json:"preDgnCod"`
	HisYsZd            string `json:"hisYsZd"`
	CstDspCod          string `json:"cstDspCod"`
	CstDspCodName      string `json:"cstDspCodName"`
	CstDspCodNameNew   string `json:"cstDspCodNameNew"`
	CstHzqx            string `json:"cstHzqx"`
	CstHzqxName        string `json:"cstHzqxName"`
	ClassiFication     string `json:"classiFication"`
	ClassiFicationName string `json:"classiFicationName"`
	ArvChlCod          string `json:"arvChlCod"`
	ArvChlCodName      string `json:"arvChlCodName"`
	GrnChl             string `json:"grnChl"`
	GrnChlName         string `json:"grnChlName"`
	HlNum              string `json:"hlNum"`
	WsNum              string `json:"wsNum"`
	RqDate             string `json:"rqDate"`
	RgDate             string `json:"rgDate"`
	SqlDat             string `json:"sqlDat"`
	HzqxDat            string `json:"hzqxDat"`
	Jhsj               string `json:"jhsj"`
	Jzsj               string `json:"jzsj"`
	DocDat             string `json:"docDat"`
	Rcsj               string `json:"rcsj"`
	LgZlsjStr          string `json:"lgZlsjStr"`
	LqZlsjStr          string `json:"lqZlsjStr"`
	LqBedNam           string `json:"lqBedNam"`
	FssBedNam          string `json:"fssBedNam"`
	LgBedNam           string `json:"lgBedNam"`
	FrlgBedNam         string `json:"frlgBedNam"`
	CyBed              string `json:"cyBed"`
	BedNum             string `json:"bedNum"`
	EmgBed             string `json:"emgBed"`
	PreUsrNam          string `json:"preUsrNam"`
	DoctorName         string `json:"doctorName"`
	ModUsrNam          string `json:"modUsrNam"`
	ShenqianrName      string `json:"shenqianrName"`
	ShenqianStatus     string `json:"shenqianStatus"`
	SzStatus           string `json:"szStatus"`
	NoWriteWs          string `json:"noWriteWs"`
	LssyFlag           string `json:"lssyFlag"`
	NewEmisFlag        string `json:"newEmisFlag"`
	TwiceTriage        string `json:"twiceTriage"`
	State              string `json:"state"`
	Version            int64  `json:"version"`
	SignedByUserID     int64  `json:"shenqianr"`
	SignedAt           string `json:"signedAt"`

	DepartmentID int64 `json:"-"`
	OwnerUserID  int64 `json:"-"`
}

type PatientListQuery struct {
	PageNum        int
	PageSize       int
	StartTime      string
	EndTime        string
	Condition      string
	CstNam         string
	VstCad         string
	CstDspCod      string
	EmgDepCod      string
	EmgFkCode      string
	ArvChlCod      string
	GrnChl         string
	UsingBed       string
	NoWriteWs      string
	SzStatus       string
	ShenqianStatus string
	Max24HzlFlag   string
	LssyFlag       string
	ZlsjFlag       string
	DataType       string
	CstHzqx        string
	ClassiFication string
	HzZgqx         string
	AgeType        string
	AgeOne         string
	AgeTwo         string
	TwiceTriage    string
	CqTimeSort     string
}

type PatientPage struct {
	Rows     []Patient
	Total    int
	PjZlsj   string
	PageNum  int
	PageSize int
}

type PatientField struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Type        string `json:"type"`
	Queryable   bool   `json:"queryable"`
	Sensitive   bool   `json:"sensitive"`
	Description string `json:"description,omitempty"`
}
