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

func DoctorWorkstationReady(projectID int64) DoctorWorkstationAvailability {
	return DoctorWorkstationAvailability{
		ProjectID: projectID, ModuleCode: DoctorWorkstationModuleCode, Title: DoctorWorkstationTitle,
		SourcePrefix: DoctorWorkstationSource, TableName: DoctorWorkstationTable, Availability: "READY",
		SupportedPages:    []string{"orders", "order-entry", "order-revocations", "fee-cancellations"},
		PermissionModules: append([]string(nil), DoctorWorkstationPermissionModules...),
	}
}
