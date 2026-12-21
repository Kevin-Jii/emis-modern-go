// Package model（业务模块）提供的能力包括：业务数据模型、请求对象与响应对象定义。
//
// 文件名称：model.go
// 功能说明：定义业务模块相关的领域模型、输入结构和输出结构。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package model

import (
	"strings"
	"time"
)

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
	CampusIDs          []int64                    `json:"campusIds,omitempty"`
	DefaultCampusID    int64                      `json:"defaultCampusId,omitempty"`
	Roles              []string                   `json:"roles,omitempty"`
	Permissions        []string                   `json:"permissions,omitempty"`
	ProjectRoles       map[int64][]string         `json:"-"`
	ProjectPermissions map[int64][]string         `json:"-"`
	ProjectAdmins      map[int64]bool             `json:"-"`
	ProjectMenuGrants  map[int64]map[int64]uint64 `json:"-"`
	ProjectRoleIDs     map[int64][]int64          `json:"-"`
	ProjectDataScopes  map[int64][]DataScopeGrant `json:"-"`
	// ProjectRoleGrants 是逐角色授权明细（二期院区维度）：合并字段
	// （ProjectRoles/ProjectMenuGrants 等）无法按当前院区拆分，session
	// 过滤与 introspection 透传角色院区都以此为准。
	ProjectRoleGrants map[int64][]ProjectRoleGrant `json:"-"`
	CreatedAt         time.Time                    `json:"createTime"`
}

type Department struct {
	ID        int64  `json:"deptId"`
	ProjectID int64  `json:"projectId"`
	ParentID  int64  `json:"parentId"`
	Name      string `json:"deptName"`
	Code      string `json:"deptCode"`
	OrderNum  int    `json:"orderNum"`
	Status    string `json:"status"`
	// CampusIDs 是部门院区限定（二期 department_campuses）；空集合 = 通用部门，
	// 全部院区适用。store 加载时保证非 nil，JSON 恒输出数组供前端分组。
	CampusIDs []int64 `json:"campusIds"`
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
	// CampusIDs 是角色院区限定（二期 role_campuses）；空集合 = 通用角色，
	// 全部院区生效。store 加载时保证非 nil，JSON 恒输出数组供前端分组。
	CampusIDs []int64 `json:"campusIds"`
}

type DataScopeGrant struct {
	RoleID        int64   `json:"roleId"`
	Scope         string  `json:"scope"`
	DepartmentIDs []int64 `json:"departmentIds"`
	// CampusIDs 是该角色的院区限定（二期）：当前院区不在集合内时该数据
	// 范围不生效；空集合 = 通用，全部院区生效。
	CampusIDs []int64 `json:"campusIds,omitempty"`
}

// ProjectRoleGrant 是单个角色的授权明细（二期）：角色院区限定与该角色
// 独立贡献的菜单授权/权限码，供 session 按当前院区重算合并授权，
// 并经 introspection 透传给业务服务。空 CampusIDs = 通用角色。
type ProjectRoleGrant struct {
	RoleID      int64            `json:"roleId"`
	Key         string           `json:"roleKey"`
	IsAdmin     bool             `json:"isAdmin,omitempty"`
	CanDelegate bool             `json:"canDelegate,omitempty"`
	CampusIDs   []int64          `json:"campusIds,omitempty"`
	MenuGrants  map[int64]uint64 `json:"menuGrants,omitempty"`
	Permissions []string         `json:"permissions,omitempty"`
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

// 菜单布局：standard 带左侧菜单的常规页；fullscreen 单页全屏（无左侧菜单）；
// bigscreen 数据大屏（无左侧菜单，大屏缩放由前端按此标识处理）。
const (
	MenuLayoutStandard   = "standard"
	MenuLayoutFullscreen = "fullscreen"
	MenuLayoutBigscreen  = "bigscreen"
)

// NormalizeMenuLayout 归一菜单布局：空值按 standard，大小写/空白不敏感；
// 非枚举值返回 ok=false，调用方应拒绝写入而不是静默落库。
func NormalizeMenuLayout(value string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", MenuLayoutStandard:
		return MenuLayoutStandard, true
	case MenuLayoutFullscreen:
		return MenuLayoutFullscreen, true
	case MenuLayoutBigscreen:
		return MenuLayoutBigscreen, true
	default:
		return "", false
	}
}

type Menu struct {
	ID           int64   `json:"menuId"`
	ProjectID    int64   `json:"projectId"`
	ParentID     int64   `json:"parentId"`
	Name         string  `json:"menuName"`
	Path         string  `json:"path"`
	Component    string  `json:"component"`
	MenuType     string  `json:"menuType"`
	ModuleCode   string  `json:"moduleCode"`
	CustomAction string  `json:"customAction"`
	Permission   string  `json:"perms"`
	Icon         string  `json:"icon"`
	OrderNum     int     `json:"orderNum"`
	Visible      string  `json:"visible"`
	Status       string  `json:"status"`
	Layout       string  `json:"layout"`
	CampusIDs    []int64 `json:"campusIds,omitempty"`
}

// IframePrintCapability 定义内嵌页面打印能力状态使用的数据结构。
type IframePrintCapability struct {
	ModuleCode         string `json:"moduleCode"`
	SourcePrefix       string `json:"sourcePrefix"`
	TableName          string `json:"tableName"`
	Status             string `json:"status"`
	PayloadSource      string `json:"payloadSource"`
	ServerDataContract bool   `json:"serverDataContract"`
	Message            string `json:"message"`
}

// NotMenuIframeAvailability 定义相关菜单内嵌页面使用的数据结构。
type NotMenuIframeAvailability struct {
	ProjectID    int64  `json:"projectId"`
	ModuleCode   string `json:"moduleCode"`
	SourcePrefix string `json:"sourcePrefix"`
	TableName    string `json:"tableName"`
	Status       string `json:"status"`
	Reason       string `json:"reason"`
}

// PortalMenu 是平台门户菜单，恒为 standard 布局（无全屏/大屏形态），
// Layout 仅为与项目菜单统一的下发字段。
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
	Layout     string `json:"layout"`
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

// Patient 定义患者使用的数据结构。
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
