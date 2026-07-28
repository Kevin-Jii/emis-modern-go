// Package model（业务模块）提供的能力包括：业务数据模型、请求对象与响应对象定义。
//
// 文件名称：doctor_workstation.go
// 功能说明：定义医生工作站相关的领域模型、输入结构和输出结构。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package model

const (
	DoctorWorkstationModuleCode = "menu_workstation_doctor"
	DoctorWorkstationTitle      = "医生工作站"
	DoctorWorkstationSource     = "menu-workstation-doctor"
	DoctorWorkstationTable      = NurseWorkstationTable
)

const (
	DoctorOrderModule           = "DOCTOR_ORDER"
	DoctorOrderRevocationModule = "DOCTOR_ORDER_REVOCATION"
	DoctorFeeCancellationModule = "DOCTOR_FEE_CANCELLATION"
)

var DoctorWorkstationPermissionModules = []string{
	DoctorOrderModule,
	DoctorOrderRevocationModule,
	DoctorFeeCancellationModule,
}

type DoctorWorkstationAvailability struct {
	ProjectID         int64    `json:"projectId"`
	ModuleCode        string   `json:"moduleCode"`
	Title             string   `json:"title"`
	SourcePrefix      string   `json:"sourcePrefix"`
	TableName         string   `json:"tableName"`
	Availability      string   `json:"availability"`
	SupportedPages    []string `json:"supportedPages"`
	PermissionModules []string `json:"permissionModules"`
}

type DoctorPermissionSet struct {
	Query  bool `json:"query"`
	Create bool `json:"create"`
	Update bool `json:"update"`
	Delete bool `json:"delete"`
	Export bool `json:"export"`
}

// DoctorWorkstationReady 判断医生工作站，并保持调用方约定的输入、输出和错误边界。
func DoctorWorkstationReady(projectID int64) DoctorWorkstationAvailability {
	return DoctorWorkstationAvailability{
		ProjectID: projectID, ModuleCode: DoctorWorkstationModuleCode, Title: DoctorWorkstationTitle,
		SourcePrefix: DoctorWorkstationSource, TableName: DoctorWorkstationTable, Availability: "READY",
		SupportedPages:    []string{"orders", "order-entry", "order-revocations", "fee-cancellations"},
		PermissionModules: append([]string(nil), DoctorWorkstationPermissionModules...),
	}
}
