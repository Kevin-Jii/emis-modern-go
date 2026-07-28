// Package model（业务模块）提供的能力包括：业务数据模型、请求对象与响应对象定义。
//
// 文件名称：doctor_order_entry.go
// 功能说明：定义医生医嘱录入相关的领域模型、输入结构和输出结构。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package model

const (
	DoctorOrderKindMedication = "MEDICATION"
	DoctorOrderKindService    = "SERVICE"
	DoctorOrderKindText       = "TEXT"
)

type DoctorOrderOption struct {
	Code       string `json:"code"`
	Name       string `json:"name"`
	LegacyCode string `json:"legacyCode,omitempty"`
	Remark     string `json:"remark,omitempty"`
}

type DoctorOrderEntryOptions struct {
	OrderTypes            []DoctorOrderOption `json:"orderTypes"`
	MedicationSystems     []DoctorOrderOption `json:"medicationSystems"`
	DosageUnits           []DoctorOrderOption `json:"dosageUnits"`
	Routes                []DoctorOrderOption `json:"routes"`
	Frequencies           []DoctorOrderOption `json:"frequencies"`
	PickupFrequencies     []DoctorOrderOption `json:"pickupFrequencies"`
	PhysicianInstructions []DoctorOrderOption `json:"physicianInstructions"`
}

type DoctorOrderCatalogQuery struct {
	Kind       string
	Condition  string
	SystemCode string
	PageNum    int
	PageSize   int
}

type DoctorOrderCatalogItem struct {
	Kind                 string  `json:"kind"`
	ItemCode             string  `json:"itemCode"`
	ItemName             string  `json:"itemName"`
	GenericName          string  `json:"genericName,omitempty"`
	SystemCode           string  `json:"systemCode,omitempty"`
	SystemName           string  `json:"systemName,omitempty"`
	Specification        string  `json:"specification,omitempty"`
	DosageForm           string  `json:"dosageForm,omitempty"`
	DosageUnit           string  `json:"dosageUnit,omitempty"`
	QuantityUnit         string  `json:"quantityUnit,omitempty"`
	ConversionRatio      float64 `json:"conversionRatio,omitempty"`
	DefaultDosage        float64 `json:"defaultDosage,omitempty"`
	DefaultRouteCode     string  `json:"defaultRouteCode,omitempty"`
	DefaultRouteName     string  `json:"defaultRouteName,omitempty"`
	DefaultFrequencyCode string  `json:"defaultFrequencyCode,omitempty"`
	DefaultFrequencyName string  `json:"defaultFrequencyName,omitempty"`
	Price                float64 `json:"price,omitempty"`
	InventoryQuantity    float64 `json:"inventoryQuantity,omitempty"`
	SkinTestRequired     bool    `json:"skinTestRequired,omitempty"`
	WarningFlag          int     `json:"warningFlag,omitempty"`
}

type DoctorOrderCatalogPage struct {
	Rows     []DoctorOrderCatalogItem `json:"rows"`
	Total    int                      `json:"total"`
	PageNum  int                      `json:"pageNum"`
	PageSize int                      `json:"pageSize"`
}

type DoctorParentOrder struct {
	RecordID      int64   `json:"recordId"`
	OrderNo       string  `json:"orderNo"`
	OrderName     string  `json:"orderName"`
	Specification string  `json:"specification,omitempty"`
	Dosage        float64 `json:"dosage,omitempty"`
	DosageUnit    string  `json:"dosageUnit,omitempty"`
	RouteCode     string  `json:"routeCode,omitempty"`
	RouteName     string  `json:"routeName,omitempty"`
	FrequencyCode string  `json:"frequencyCode,omitempty"`
	FrequencyName string  `json:"frequencyName,omitempty"`
	StartTime     string  `json:"startTime,omitempty"`
	State         string  `json:"state"`
	Version       int64   `json:"version"`
}
