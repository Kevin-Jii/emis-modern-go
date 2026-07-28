// Package model（业务模块）提供的能力包括：业务数据模型、请求对象与响应对象定义。
//
// 文件名称：patient_operations.go
// 功能说明：定义患者操作相关的领域模型、输入结构和输出结构。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package model

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

const PatientOperationsPermissionModule = "PATIENT"

const (
	PatientPrintTypeWristband    = "WRISTBAND"
	PatientPrintTypeMedicalOrder = "MEDICAL_ORDER"
)

type PatientVersionInput struct {
	Version int64 `json:"version"`
}

type PatientSignatureInput struct {
	Version          int64  `json:"version"`
	SignerEmployeeNo string `json:"signerEmployeeNo"`
}

type PatientGreenChannelInput struct {
	Version int64 `json:"version"`
	Enabled bool  `json:"enabled"`
}

type PatientOutcomeCreateInput struct {
	Version             int64  `json:"version"`
	OutcomeAt           string `json:"sqlDat"`
	StatusCode          string `json:"cstDspCod"`
	DepartmentCode      string `json:"ksdm"`
	DestinationCode     string `json:"cstHzqxCod"`
	EmergencyLevelCode  string `json:"emgDepCod"`
	BedID               int64  `json:"bedId"`
	BedVersion          int64  `json:"bedVersion"`
	InpatientNumber     string `json:"sqlInpatientNum"`
	MedicalRecordNo     string `json:"binganhao"`
	TransferredHospital string `json:"sqlDes"`
	TransferredCode     string `json:"zyCode"`
	OtherHospitalID     string `json:"abnId"`
	Remark              string `json:"sqlRemark"`
	OutcomeRemark       string `json:"remark"`
	Diagnosis           string `json:"jbzdDes"`
	DiagnosisCodes      string `json:"ryzdXy"`
	EscortNurse         string `json:"sqlNurNbr"`
	ReceivingNurse      string `json:"receiveNur"`
	DoctorSignature     string `json:"doctorQm"`
	DisposalFlag        int    `json:"czqkFlag"`
	DisposalDetails     string `json:"czqkInfo"`
	ROSC                string `json:"cstRosc"`
	TrachealIntubation  string `json:"qgcg"`
}

type PatientHealthEducationInput struct {
	EducationAt      string `json:"eduDat"`
	EducationContent string `json:"eduCont"`
	EducationItem    string `json:"eduItem"`
	EducationObject  string `json:"eduObj"`
	EducationTiming  string `json:"eduTime"`
	EducationMethod  string `json:"eduMethod"`
	EducationResult  string `json:"eduRes"`
	Remark           string `json:"eduOther"`
}

type PatientHealthEducation struct {
	EducationID      int64  `json:"eduSeq"`
	ProjectID        int64  `json:"projectId"`
	EmgSeq           int64  `json:"emgSeq"`
	EducationAt      string `json:"eduDat"`
	EducationContent string `json:"eduCont"`
	EducationItem    string `json:"eduItem"`
	EducationObject  string `json:"eduObj"`
	EducationTiming  string `json:"eduTime"`
	EducationMethod  string `json:"eduMethod"`
	EducationResult  string `json:"eduRes"`
	Remark           string `json:"eduOther"`
	DepartmentID     int64  `json:"departmentId"`
	OwnerUserID      int64  `json:"ownerUserId"`
	Version          int64  `json:"version"`
	CreatedAt        string `json:"createTime"`
	UpdatedAt        string `json:"updateTime"`
}

type PatientHealthEducationCatalogNode struct {
	ID       string                              `json:"id"`
	Label    string                              `json:"label"`
	Content  string                              `json:"content"`
	Disabled bool                                `json:"disabled,omitempty"`
	Children []PatientHealthEducationCatalogNode `json:"children,omitempty"`
}

type PatientHealthEducationCatalog struct {
	Tree    []PatientHealthEducationCatalogNode         `json:"tree"`
	Options map[string][]RegistrationEditDictionaryItem `json:"options"`
}

type PatientStatisticsItem struct {
	Code  string `json:"code"`
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type PatientStatistics struct {
	Total       int                     `json:"total"`
	Signed      int                     `json:"signed"`
	Unsigned    int                     `json:"unsigned"`
	Over72Hours int                     `json:"over72Hours"`
	Types       []PatientStatisticsItem `json:"types"`
}

type PatientVitalSign struct {
	RecordedAt        string `json:"recordedAt"`
	Temperature       string `json:"temperature"`
	Pulse             string `json:"pulse"`
	HeartRate         string `json:"heartRate"`
	RespiratoryRate   string `json:"respiratoryRate"`
	SystolicPressure  string `json:"systolicPressure"`
	DiastolicPressure string `json:"diastolicPressure"`
	OxygenSaturation  string `json:"oxygenSaturation"`
	PainScore         string `json:"painScore"`
	Intake            string `json:"intake"`
	Output            string `json:"output"`
	Weight            string `json:"weight"`
	Source            string `json:"source"`
}

type PatientPrintJobInput struct {
	Type string `json:"type"`
}

type PatientConsultationInput struct {
	ConsultationDate string `json:"cstDat"`
	Method           string `json:"hzfs"`
	Purpose          string `json:"hzTopic"`
	DepartmentCode   string `json:"cstDepCod"`
	DepartmentName   string `json:"cstDepName"`
	NotifiedAt       string `json:"cstTzDat"`
	Opinion          string `json:"cstComm"`
	Diagnosis        string `json:"jbzdDes"`
}

type PatientPrintJob struct {
	PrintJobID int64          `json:"printJobId"`
	ProjectID  int64          `json:"projectId"`
	EmgSeq     int64          `json:"emgSeq"`
	Type       string         `json:"type"`
	Payload    map[string]any `json:"payload"`
	Status     string         `json:"status"`
	Version    int64          `json:"version"`
	CreatedAt  string         `json:"createTime"`
}

type PatientOperationAuditEvent struct {
	Module string
	Action string
	Method string
	Path   string
	IP     string
	Detail string
}

// ValidatePatientVersion 校验患者版本，并保持调用方约定的输入、输出和错误边界。
func ValidatePatientVersion(version int64) error {
	if version <= 0 {
		return errors.New("version 必须是正整数")
	}
	return nil
}

// ValidatePatientSignatureInput 校验患者签名输入，并保持调用方约定的输入、输出和错误边界。
func ValidatePatientSignatureInput(input PatientSignatureInput) error {
	if err := ValidatePatientVersion(input.Version); err != nil {
		return err
	}
	employeeNo := strings.TrimSpace(input.SignerEmployeeNo)
	if employeeNo == "" {
		return errors.New("signerEmployeeNo 不能为空")
	}
	if len([]rune(employeeNo)) > 64 {
		return errors.New("signerEmployeeNo 长度超过限制")
	}
	return nil
}

// ValidatePatientGreenChannelInput 校验患者绿色通道输入，并保持调用方约定的输入、输出和错误边界。
func ValidatePatientGreenChannelInput(input PatientGreenChannelInput) error {
	return ValidatePatientVersion(input.Version)
}

// ValidatePatientOutcomeCreateInput 校验患者去向新增输入，并保持调用方约定的输入、输出和错误边界。
func ValidatePatientOutcomeCreateInput(input PatientOutcomeCreateInput) error {
	if err := ValidatePatientVersion(input.Version); err != nil {
		return err
	}
	if _, err := NormalizePatientOperationTimestamp(input.OutcomeAt); err != nil {
		return errors.New("sqlDat 时间格式无效")
	}
	status := strings.TrimSpace(input.StatusCode)
	if status == "" {
		return errors.New("cstDspCod 不能为空")
	}
	if (status == "2" || status == "20" || status == "21") && strings.TrimSpace(input.DepartmentCode) == "" {
		return errors.New("住院转归必须选择科室")
	}
	if status == "13" && strings.TrimSpace(input.TransferredHospital) == "" {
		return errors.New("转院时必须填写医院")
	}
	if input.BedID < 0 || input.BedVersion < 0 || (input.BedID == 0) != (input.BedVersion == 0) {
		return errors.New("bedId 和 bedVersion 必须同时提供")
	}
	_, requiresBed := PatientOutcomeBedType(status)
	if requiresBed && input.BedID == 0 {
		return errors.New("当前转归必须选择床位")
	}
	if !requiresBed && input.BedID > 0 {
		return errors.New("当前转归不能分配留观床位")
	}
	if input.DisposalFlag != 0 && input.DisposalFlag != 1 {
		return errors.New("czqkFlag 仅支持 0 或 1")
	}
	for name, value := range map[string]string{"cstRosc": input.ROSC, "qgcg": input.TrachealIntubation} {
		value = strings.TrimSpace(value)
		if value != "" && value != "1" && value != "2" {
			return fmt.Errorf("%s 仅支持 1、2 或空值", name)
		}
	}
	for name, value := range map[string]string{
		"ksdm": input.DepartmentCode, "sqlInpatientNum": input.InpatientNumber,
		"binganhao": input.MedicalRecordNo, "sqlDes": input.TransferredHospital,
		"sqlRemark": input.Remark, "remark": input.OutcomeRemark, "jbzdDes": input.Diagnosis,
		"ryzdXy": input.DiagnosisCodes, "cstHzqxCod": input.DestinationCode,
		"emgDepCod": input.EmergencyLevelCode, "zyCode": input.TransferredCode,
		"abnId": input.OtherHospitalID, "sqlNurNbr": input.EscortNurse,
		"receiveNur": input.ReceivingNurse, "doctorQm": input.DoctorSignature,
		"czqkInfo": input.DisposalDetails, "cstRosc": input.ROSC, "qgcg": input.TrachealIntubation,
	} {
		if len([]rune(value)) > 2000 {
			return fmt.Errorf("%s 长度超过限制", name)
		}
	}
	return nil
}

// PatientOutcomeBedType 执行患者去向床位，并保持调用方约定的输入、输出和错误边界。
func PatientOutcomeBedType(statusCode string) (string, bool) {
	switch strings.TrimSpace(statusCode) {
	case "1":
		return RoomObservationBedTypeResuscitation, true
	case "6":
		return RoomObservationBedTypeRescue, true
	case "11":
		return RoomObservationBedTypeObservation, true
	case "19":
		return RoomObservationBedTypeFever, true
	default:
		return "", false
	}
}

// ValidatePatientHealthEducationInput 校验患者健康宣教输入，并保持调用方约定的输入、输出和错误边界。
func ValidatePatientHealthEducationInput(input PatientHealthEducationInput) error {
	if _, err := NormalizePatientOperationTimestamp(input.EducationAt); err != nil {
		return errors.New("eduDat 时间格式无效")
	}
	required := map[string]string{
		"eduCont": input.EducationContent, "eduObj": input.EducationObject,
		"eduTime": input.EducationTiming, "eduMethod": input.EducationMethod,
		"eduRes": input.EducationResult,
	}
	for name, value := range required {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("%s 不能为空", name)
		}
	}
	for name, value := range map[string]string{
		"eduCont": input.EducationContent, "eduItem": input.EducationItem,
		"eduObj": input.EducationObject, "eduTime": input.EducationTiming,
		"eduMethod": input.EducationMethod, "eduRes": input.EducationResult,
		"eduOther": input.Remark,
	} {
		if len([]rune(value)) > 2000 {
			return fmt.Errorf("%s 长度超过限制", name)
		}
	}
	return nil
}

// NormalizePatientPrintType 归一化患者打印，并保持调用方约定的输入、输出和错误边界。
func NormalizePatientPrintType(value string) (string, error) {
	value = strings.ToUpper(strings.TrimSpace(value))
	switch value {
	case PatientPrintTypeWristband, PatientPrintTypeMedicalOrder:
		return value, nil
	default:
		return "", errors.New("type 仅支持 WRISTBAND 或 MEDICAL_ORDER")
	}
}

// ValidatePatientConsultationInput 校验患者会诊输入，并保持调用方约定的输入、输出和错误边界。
func ValidatePatientConsultationInput(input PatientConsultationInput) error {
	if strings.TrimSpace(input.ConsultationDate) == "" {
		return errors.New("cstDat 不能为空")
	}
	if _, err := NormalizePatientOperationTimestamp(input.ConsultationDate); err != nil {
		return errors.New("cstDat 时间格式无效")
	}
	if strings.TrimSpace(input.DepartmentCode) == "" {
		return errors.New("cstDepCod 不能为空")
	}
	if _, err := NormalizePatientOperationTimestamp(input.NotifiedAt); err != nil {
		return errors.New("cstTzDat 时间格式无效")
	}
	for name, value := range map[string]string{
		"hzfs": input.Method, "hzTopic": input.Purpose, "cstDepCod": input.DepartmentCode,
		"cstDepName": input.DepartmentName, "cstComm": input.Opinion, "jbzdDes": input.Diagnosis,
	} {
		if len([]rune(value)) > 8000 {
			return fmt.Errorf("%s 长度超过限制", name)
		}
	}
	return nil
}

// NormalizePatientOperationTimestamp 归一化患者操作，并保持调用方约定的输入、输出和错误边界。
func NormalizePatientOperationTimestamp(value string) (string, error) {
	value = strings.TrimSpace(value)
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02T15:04:05", time.RFC3339, "2006-01-02"} {
		if parsed, err := time.ParseInLocation(layout, value, time.Local); err == nil {
			return parsed.Format("2006-01-02 15:04:05"), nil
		}
	}
	return "", errors.New("timestamp format is invalid")
}
