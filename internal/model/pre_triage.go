// Package model（业务模块）提供的能力包括：业务数据模型、请求对象与响应对象定义。
//
// 文件名称：pre_triage.go
// 功能说明：定义预检分诊相关的领域模型、输入结构和输出结构。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package model

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

const PreTriagePermissionModule = "PRE_TRIAGE"

var preTriageCodePattern = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,100}$`)

type PreTriageRegistrationInput struct {
	VstCad            string   `json:"vstCad"`
	Binganhao         string   `json:"binganhao"`
	SqlInpatientNum   string   `json:"sqlInpatientNum"`
	EmgDat            string   `json:"emgDat"`
	CstNam            string   `json:"cstNam"`
	CstSexCod         string   `json:"cstSexCod"`
	BthDat            string   `json:"bthDat"`
	CstAge            string   `json:"cstAge"`
	CstAgeCod         string   `json:"cstAgeCod"`
	IdNbr             string   `json:"idNbr"`
	PheNbr            string   `json:"pheNbr"`
	CstAdr            string   `json:"cstAdr"`
	QuickTriage       []string `json:"quickTriage"`
	ArvChlCod         string   `json:"arvChlCod"`
	SenRctCod         string   `json:"senRctCod"`
	SenStuCod         string   `json:"senStuCod"`
	CspgFlg           string   `json:"cspgFlg"`
	CspgCod           string   `json:"cspgCod"`
	GxyFlag           string   `json:"gxyFlag"`
	ZdFlag            string   `json:"zdFlag"`
	ZdCod             string   `json:"zdCod"`
	DjsBszz           string   `json:"djsBszz"`
	HxknFlg           string   `json:"hxknFlg"`
	HxknCod           string   `json:"hxknCod"`
	HxknSubCod        string   `json:"hxknSubCod"`
	XtFlg             string   `json:"xtFlg"`
	XtCod             string   `json:"xtCod"`
	XtSubCod          string   `json:"xtSubCod"`
	XtStzk            string   `json:"xtStzk"`
	XtCxzt            string   `json:"xtCxzt"`
	XtXtlx            string   `json:"xtXtlx"`
	XtKfhj            string   `json:"xtKfhj"`
	XtHxqk            string   `json:"xtHxqk"`
	CzFlag            string   `json:"czFlag"`
	MtCod             string   `json:"mtCod"`
	SzthCod           string   `json:"szthCod"`
	WlCod             string   `json:"wlCod"`
	FbsjFlag          string   `json:"fbsjFlag"`
	ChiefComplaint    string   `json:"chiefComplaint"`
	PreDgnID          string   `json:"preDgnId"`
	PreDgnCod         string   `json:"preDgnCod"`
	CstDspCod         string   `json:"cstDspCod"`
	EmgFkCod          string   `json:"emgFkCod"`
	AlgHon            string   `json:"algHon"`
	GrnChl            bool     `json:"grnChl"`
	GrnChlRsn         string   `json:"grnChlRsn"`
	SwChl             bool     `json:"swChl"`
	ChkLvlCod         string   `json:"chkLvlCod"`
	EmgAreCod         string   `json:"emgAreCod"`
	TmpNbr            *float64 `json:"tmpNbr"`
	HrtRte            *int     `json:"hrtRte"`
	BreNbr            *int     `json:"breNbr"`
	SbpupNbr          *int     `json:"sbpupNbr"`
	SbpdownNbr        *int     `json:"sbpdownNbr"`
	OxyNbr            *float64 `json:"oxyNbr"`
	BloodGlucose      *float64 `json:"xt"`
	XtFlag            string   `json:"xtFlag"`
	ModDes            string   `json:"modDes"`
	Qsid              string   `json:"qsid"`
	NrsSco            *int     `json:"nrsSco"`
	NrsType           string   `json:"nrsType"`
	NrsXmbg           string   `json:"nrsXmbg"`
	NrsTtbw           string   `json:"nrsTtbw"`
	NrsTtbwQt         string   `json:"nrsTtbwQt"`
	NrsTtxz           string   `json:"nrsTtxz"`
	NrsTtxzQt         string   `json:"nrsTtxzQt"`
	NrsTtsj           string   `json:"nrsTtsj"`
	NrsTtkz           string   `json:"nrsTtkz"`
	NrsMemo           string   `json:"nrsMemo"`
	MewsSco           *int     `json:"mewsSco"`
	GcsSco            *int     `json:"gcsSco"`
	EyeRctCod         string   `json:"eyeRctCod"`
	LanRctCod         string   `json:"lanRctCod"`
	ActRctCod         string   `json:"actRctCod"`
	CramsSco          *int     `json:"cramsSco"`
	CirLvlCod         string   `json:"cirLvlCod"`
	BreLvlCod         string   `json:"breLvlCod"`
	BdyLvlCod         string   `json:"bdyLvlCod"`
	SptLvlCod         string   `json:"sptLvlCod"`
	LanLvlCod         string   `json:"lanLvlCod"`
	ZcddexpfType      string   `json:"zcddexpfType"`
	ZcddexpfMy        string   `json:"zcddexpfMy"`
	ZcddexpfNl        string   `json:"zcddexpfNl"`
	ZcddexpfYnbmdd    string   `json:"zcddexpfYnbmdd"`
	ZcddexpfTnxr      string   `json:"zcddexpfTnxr"`
	ZcddexpfZyywjr    string   `json:"zcddexpfZyywjr"`
	ZcddexpfJrpb      string   `json:"zcddexpfJrpb"`
	ZcddexpfHdza      string   `json:"zcddexpfHdza"`
	ZcddexpfYsza      string   `json:"zcddexpfYsza"`
	ZcddexpfSlza      string   `json:"zcddexpfSlza"`
	ZcddexpfTyxy      string   `json:"zcddexpfTyxy"`
	ZcddexpfZyywjrInf string   `json:"zcddexpfZyywjrInf"`
	ZcddexpfCs        string   `json:"zcddexpfCs"`
	ZcddexpfSco       *int     `json:"zcddexpfSco"`
	ZcddexpfMemo      string   `json:"zcddexpfMemo"`
	MnsSitCod         string   `json:"mnsSitCod"`
	IsFetation        string   `json:"isFetation"`
	AlgTypCod         string   `json:"algTypCod"`
	AlgTypeName       string   `json:"algTypeName"`
	AlgHonName        string   `json:"algHonName"`
	RefusedSurvey     string   `json:"refusedSurvey"`
	PastHisCod        string   `json:"pastHisCod"`
	BedLgs            string   `json:"bedLgs"`
	EmgBed            string   `json:"emgBed"`
	FssBed            string   `json:"fssBed"`
	FrlgBed           string   `json:"frlgBed"`
	Jzys              string   `json:"jzys"`
	Ysxm              string   `json:"ysxm"`
	YmQuBie           string   `json:"ymQuBie"`
	HisYsZd           string   `json:"hisYsZd"`
	YnxtGhid          string   `json:"ynxtGhid"`
	ID                string   `json:"id"`
	RegisterID        string   `json:"registerId"`
	PatientName       string   `json:"patientName"`
	PatientIdentity   string   `json:"patientIdentity"`
	PatientBirthday   string   `json:"patientBirthday"`
	PatientPhone      string   `json:"patientPhone"`
	PatientAge        string   `json:"patientAge"`
	PatientAgeUnit    string   `json:"patientAgeUnit"`
	PatientSexCod     string   `json:"patientSexCod"`
	PatientTemp       *float64 `json:"patientTemp"`
	LctzHxdZz         string   `json:"lctzHxdZz"`
	LctzWcdZz         string   `json:"lctzWcdZz"`
	LctzQtzzBm        string   `json:"lctzQtzzBm"`
	LctzQsttBz        string   `json:"lctzQsttBz"`
	LxbxsYwjcglszzbl  string   `json:"lxbxsYwjcglszzbl"`
	LxbxsJqywlsbljcs  string   `json:"lxbxsJqywlsbljcs"`
	LxbxsJqywcgs      string   `json:"lxbxsJqywcgs"`
	LxbxsQjcs         string   `json:"lxbxsQjcs"`
	YscrbFlag         string   `json:"yscrbFlag"`
	FenzhenQx         string   `json:"fenzhenQx"`
	FenzhenQxQt       string   `json:"fenzhenQxQt"`
	RegisterDate      string   `json:"registerDate"`
	PrecheckGh        string   `json:"precheckGh"`
	PrecheckName      string   `json:"precheckName"`
	InfectiousRemark  string   `json:"infectiousRemark"`
	Remark            string   `json:"remark"`
	EmgRemark         string   `json:"emgRemark"`
}

type PreTriageImpression struct {
	ID     string `json:"id"`
	Value  string `json:"value"`
	Source string `json:"source"`
}

// PreTriageFormParameter 表示旧 getBaseParmCode 接口中的项目级表单控制规则。
type PreTriageFormParameter struct {
	ID         int64  `json:"id"`
	ParamCode  string `json:"paramCode"`
	Info       string `json:"info"`
	IsRequired bool   `json:"isRequired"`
	IsShow     bool   `json:"isShow"`
	IsAlert    bool   `json:"isAlert"`
	OrderNum   int    `json:"orderNum"`
}

type PreTriageRegistrationResult struct {
	PatientID int64          `json:"patientId"`
	ProjectID int64          `json:"projectId"`
	EmgSeq    int64          `json:"emgSeq"`
	Version   int64          `json:"version"`
	Fields    map[string]any `json:"fields"`
	CreatedAt string         `json:"createTime"`
}

// Normalize 清理请求文本、统一预检时间格式，并在业务校验前去除重复快速分诊编码。
func (input *PreTriageRegistrationInput) Normalize() error {
	textFields := []*string{
		&input.VstCad, &input.Binganhao, &input.SqlInpatientNum, &input.CstNam,
		&input.CstSexCod, &input.BthDat, &input.CstAge, &input.CstAgeCod,
		&input.IdNbr, &input.PheNbr, &input.CstAdr, &input.ArvChlCod,
		&input.SenRctCod, &input.SenStuCod, &input.CspgFlg, &input.GxyFlag,
		&input.CspgCod, &input.ZdFlag, &input.ZdCod, &input.DjsBszz,
		&input.HxknFlg, &input.HxknCod, &input.HxknSubCod, &input.XtFlg,
		&input.XtCod, &input.XtSubCod, &input.XtStzk, &input.XtCxzt,
		&input.XtXtlx, &input.XtKfhj, &input.XtHxqk, &input.CzFlag,
		&input.MtCod, &input.SzthCod, &input.WlCod, &input.FbsjFlag,
		&input.ChiefComplaint, &input.PreDgnID, &input.PreDgnCod, &input.CstDspCod, &input.EmgFkCod,
		&input.AlgHon, &input.GrnChlRsn, &input.ChkLvlCod, &input.EmgAreCod, &input.EmgRemark,
		&input.XtFlag, &input.ModDes, &input.Qsid, &input.NrsType, &input.NrsXmbg,
		&input.NrsTtbw, &input.NrsTtbwQt, &input.NrsTtxz, &input.NrsTtxzQt,
		&input.NrsTtsj, &input.NrsTtkz, &input.NrsMemo, &input.EyeRctCod,
		&input.LanRctCod, &input.ActRctCod, &input.CirLvlCod, &input.BreLvlCod,
		&input.BdyLvlCod, &input.SptLvlCod, &input.LanLvlCod, &input.ZcddexpfType,
		&input.ZcddexpfMy, &input.ZcddexpfNl, &input.ZcddexpfYnbmdd, &input.ZcddexpfTnxr,
		&input.ZcddexpfZyywjr, &input.ZcddexpfJrpb, &input.ZcddexpfHdza, &input.ZcddexpfYsza,
		&input.ZcddexpfSlza, &input.ZcddexpfTyxy, &input.ZcddexpfZyywjrInf, &input.ZcddexpfCs,
		&input.ZcddexpfMemo, &input.MnsSitCod, &input.IsFetation, &input.AlgTypCod,
		&input.AlgTypeName, &input.AlgHonName, &input.RefusedSurvey, &input.PastHisCod,
		&input.BedLgs, &input.EmgBed, &input.FssBed, &input.FrlgBed, &input.Jzys, &input.Ysxm,
		&input.YmQuBie, &input.HisYsZd, &input.YnxtGhid, &input.ID, &input.RegisterID,
		&input.PatientName, &input.PatientIdentity,
		&input.PatientBirthday, &input.PatientPhone, &input.PatientAge, &input.PatientAgeUnit,
		&input.PatientSexCod, &input.LctzHxdZz, &input.LctzWcdZz, &input.LctzQtzzBm,
		&input.LctzQsttBz, &input.LxbxsYwjcglszzbl, &input.LxbxsJqywlsbljcs,
		&input.LxbxsJqywcgs, &input.LxbxsQjcs, &input.YscrbFlag, &input.FenzhenQx,
		&input.FenzhenQxQt, &input.RegisterDate, &input.PrecheckGh, &input.PrecheckName,
		&input.InfectiousRemark, &input.Remark,
	}
	for _, field := range textFields {
		*field = strings.TrimSpace(*field)
	}
	if input.InfectiousRemark == "" {
		input.InfectiousRemark = input.Remark
	}
	input.Remark = input.InfectiousRemark
	timestamp, err := NormalizeRegistrationEditTimestamp(input.EmgDat)
	if err != nil {
		return errors.New("emgDat 预检时间格式无效")
	}
	input.EmgDat = timestamp
	quickTriage := make([]string, 0, len(input.QuickTriage))
	seen := make(map[string]bool)
	for _, code := range input.QuickTriage {
		code = strings.TrimSpace(code)
		if code == "" || seen[code] {
			continue
		}
		if !preTriageCodePattern.MatchString(code) {
			return errors.New("quickTriage 包含无效编码")
		}
		seen[code] = true
		quickTriage = append(quickTriage, code)
	}
	input.QuickTriage = quickTriage
	return nil
}

// ValidatePreTriageRegistrationInput 校验旧页面必填项、编码格式和生理评分范围，不改写临床分级结果。
func ValidatePreTriageRegistrationInput(input PreTriageRegistrationInput) error {
	required := []struct {
		name  string
		value string
	}{
		{"vstCad", input.VstCad}, {"cstNam", input.CstNam}, {"cstAge", input.CstAge},
		{"cstSexCod", input.CstSexCod}, {"cstAgeCod", input.CstAgeCod},
		{"arvChlCod", input.ArvChlCod}, {"cstDspCod", input.CstDspCod},
		{"emgFkCod", input.EmgFkCod}, {"algHon", input.AlgHon},
		{"chkLvlCod", input.ChkLvlCod}, {"emgAreCod", input.EmgAreCod},
	}
	for _, field := range required {
		if strings.TrimSpace(field.value) == "" {
			return fmt.Errorf("%s 不能为空", field.name)
		}
	}
	if input.ChiefComplaint == "" && input.PreDgnCod == "" {
		return errors.New("chiefComplaint 和 preDgnCod 至少填写一项")
	}
	for _, field := range []struct {
		name  string
		value string
	}{
		{"cstSexCod", input.CstSexCod}, {"cstAgeCod", input.CstAgeCod},
		{"arvChlCod", input.ArvChlCod}, {"senRctCod", input.SenRctCod},
		{"senStuCod", input.SenStuCod}, {"cstDspCod", input.CstDspCod},
		{"emgFkCod", input.EmgFkCod}, {"algHon", input.AlgHon},
		{"chkLvlCod", input.ChkLvlCod}, {"emgAreCod", input.EmgAreCod},
	} {
		if field.value != "" && !preTriageCodePattern.MatchString(field.value) {
			return fmt.Errorf("%s 编码无效", field.name)
		}
	}
	if input.CstSexCod != "0" && input.CstSexCod != "1" {
		return errors.New("cstSexCod 只能为 0 或 1")
	}
	if input.CstAgeCod != "0" && input.CstAgeCod != "1" && input.CstAgeCod != "2" {
		return errors.New("cstAgeCod 只能为 0、1 或 2")
	}
	if !containsPreTriageCode([]string{"0", "1", "2", "3", "4"}, input.ChkLvlCod) {
		return errors.New("chkLvlCod 必须为有效预检等级")
	}
	if !containsPreTriageCode([]string{"0", "1", "2"}, input.EmgAreCod) {
		return errors.New("emgAreCod 必须为有效急诊分区")
	}
	if input.NrsSco == nil || *input.NrsSco < 0 || *input.NrsSco > 10 {
		return errors.New("nrsSco 必须在 0 至 10 之间")
	}
	if err := validatePreTriageFloat("tmpNbr", input.TmpNbr, 25, 45); err != nil {
		return err
	}
	if err := validatePreTriageFloat("oxyNbr", input.OxyNbr, 0, 100); err != nil {
		return err
	}
	if err := validatePreTriageFloat("xt", input.BloodGlucose, 0, 50); err != nil {
		return err
	}
	if err := validatePreTriageFloat("patientTemp", input.PatientTemp, 25, 45); err != nil {
		return err
	}
	for _, field := range []struct {
		name     string
		value    *int
		min, max int
	}{
		{"hrtRte", input.HrtRte, 0, 300}, {"breNbr", input.BreNbr, 0, 100},
		{"sbpupNbr", input.SbpupNbr, 0, 300}, {"sbpdownNbr", input.SbpdownNbr, 0, 300},
		{"mewsSco", input.MewsSco, 0, 20}, {"gcsSco", input.GcsSco, 3, 15},
		{"cramsSco", input.CramsSco, 0, 10}, {"zcddexpfSco", input.ZcddexpfSco, 0, 100},
	} {
		if field.value != nil && (*field.value < field.min || *field.value > field.max) {
			return fmt.Errorf("%s 必须在 %d 至 %d 之间", field.name, field.min, field.max)
		}
	}
	if input.Qsid != "" {
		qsid, err := strconv.ParseInt(input.Qsid, 10, 64)
		if err != nil || qsid <= 0 {
			return errors.New("qsid 必须为正整数")
		}
	}
	for _, field := range []struct {
		name  string
		value string
		max   int
	}{
		{"vstCad", input.VstCad, 100}, {"cstNam", input.CstNam, 100},
		{"idNbr", input.IdNbr, 100}, {"pheNbr", input.PheNbr, 100},
		{"binganhao", input.Binganhao, 100}, {"sqlInpatientNum", input.SqlInpatientNum, 100},
		{"grnChlRsn", input.GrnChlRsn, 100}, {"ynxtGhid", input.YnxtGhid, 100},
		{"id", input.ID, 100}, {"registerId", input.RegisterID, 100},
		{"patientName", input.PatientName, 100}, {"patientIdentity", input.PatientIdentity, 100},
		{"patientPhone", input.PatientPhone, 100}, {"precheckGh", input.PrecheckGh, 100},
		{"precheckName", input.PrecheckName, 100}, {"jzys", input.Jzys, 100},
		{"ysxm", input.Ysxm, 100}, {"cstAdr", input.CstAdr, 255},
		{"algTypeName", input.AlgTypeName, 255}, {"algHonName", input.AlgHonName, 255},
		{"chiefComplaint", input.ChiefComplaint, 1000}, {"preDgnCod", input.PreDgnCod, 1000},
		{"modDes", input.ModDes, 1000}, {"hisYsZd", input.HisYsZd, 1000},
		{"nrsMemo", input.NrsMemo, 1000}, {"zcddexpfMemo", input.ZcddexpfMemo, 1000},
		{"fenzhenQxQt", input.FenzhenQxQt, 1000}, {"infectiousRemark", input.InfectiousRemark, 1000},
		{"remark", input.Remark, 1000}, {"emgRemark", input.EmgRemark, 1000},
	} {
		if err := validatePreTriageTextLength(field.name, field.value, field.max); err != nil {
			return err
		}
	}
	return nil
}

// LegacyFields 生成 Vue2 使用的旧字段映射，供登记修改页面和历史数据适配器继续复用。
func (input PreTriageRegistrationInput) LegacyFields(user User) map[string]any {
	return map[string]any{
		"yjlqType": "YJDJ", "vstCad": input.VstCad, "binganhao": input.Binganhao,
		"sqlInpatientNum": input.SqlInpatientNum, "emgDat": input.EmgDat,
		"cstNam": input.CstNam, "cstSexCod": input.CstSexCod, "bthDat": input.BthDat,
		"cstAge": input.CstAge, "cstAgeCod": input.CstAgeCod, "idNbr": input.IdNbr,
		"pheNbr": input.PheNbr, "cstAdr": input.CstAdr,
		"ksfz": strings.Join(input.QuickTriage, ","), "arvChlCod": input.ArvChlCod,
		"senRctCod": input.SenRctCod, "senStuCod": input.SenStuCod,
		"cspgFlg": input.CspgFlg, "gxyFlag": input.GxyFlag, "zdFlag": input.ZdFlag,
		"cspgCod": input.CspgCod, "zdCod": input.ZdCod, "djsBszz": input.DjsBszz,
		"hxknFlg": input.HxknFlg, "hxknCod": input.HxknCod, "hxknSubCod": input.HxknSubCod,
		"xtFlg": input.XtFlg, "xtCod": input.XtCod, "xtSubCod": input.XtSubCod,
		"xtStzk": input.XtStzk, "xtCxzt": input.XtCxzt, "xtXtlx": input.XtXtlx,
		"xtKfhj": input.XtKfhj, "xtHxqk": input.XtHxqk,
		"czFlag": input.CzFlag, "mtCod": input.MtCod, "szthCod": input.SzthCod,
		"wlCod": input.WlCod, "fbsjFlag": input.FbsjFlag,
		"chiefComplaint": input.ChiefComplaint, "preDgnId": input.PreDgnID, "preDgnCod": input.PreDgnCod,
		"cstDspCod": input.CstDspCod, "emgFkCod": input.EmgFkCod, "algHon": input.AlgHon,
		"grnChl": preTriageBoolCode(input.GrnChl), "grnChlRsn": input.GrnChlRsn,
		"swChl":     preTriageBoolCode(input.SwChl),
		"chkLvlCod": input.ChkLvlCod, "emgDepCod": input.ChkLvlCod, "emgAreCod": input.EmgAreCod,
		"tmpNbr": input.TmpNbr, "hrtRte": input.HrtRte, "breNbr": input.BreNbr,
		"sbpupNbr": input.SbpupNbr, "sbpdownNbr": input.SbpdownNbr, "oxyNbr": input.OxyNbr,
		"xt": input.BloodGlucose, "xtFlag": input.XtFlag, "modDes": input.ModDes,
		"qsid":   input.Qsid,
		"nrsSco": input.NrsSco, "nrsType": input.NrsType, "nrsXmbg": input.NrsXmbg,
		"nrsTtbw": input.NrsTtbw, "nrsTtbwQt": input.NrsTtbwQt,
		"nrsTtxz": input.NrsTtxz, "nrsTtxzQt": input.NrsTtxzQt,
		"nrsTtsj": input.NrsTtsj, "nrsTtkz": input.NrsTtkz, "nrsMemo": input.NrsMemo,
		"mewsSco": input.MewsSco, "gcsSco": input.GcsSco,
		"eyeRctCod": input.EyeRctCod, "lanRctCod": input.LanRctCod, "actRctCod": input.ActRctCod,
		"cramsSco": input.CramsSco, "cirLvlCod": input.CirLvlCod, "breLvlCod": input.BreLvlCod,
		"bdyLvlCod": input.BdyLvlCod, "sptLvlCod": input.SptLvlCod, "lanLvlCod": input.LanLvlCod,
		"zcddexpfType": input.ZcddexpfType, "zcddexpfMy": input.ZcddexpfMy,
		"zcddexpfNl": input.ZcddexpfNl, "zcddexpfYnbmdd": input.ZcddexpfYnbmdd,
		"zcddexpfTnxr": input.ZcddexpfTnxr, "zcddexpfZyywjr": input.ZcddexpfZyywjr,
		"zcddexpfJrpb": input.ZcddexpfJrpb, "zcddexpfHdza": input.ZcddexpfHdza,
		"zcddexpfYsza": input.ZcddexpfYsza, "zcddexpfSlza": input.ZcddexpfSlza,
		"zcddexpfTyxy": input.ZcddexpfTyxy, "zcddexpfZyywjrInf": input.ZcddexpfZyywjrInf,
		"zcddexpfCs": input.ZcddexpfCs, "zcddexpfSco": input.ZcddexpfSco,
		"zcddexpfMemo": input.ZcddexpfMemo, "mnsSitCod": input.MnsSitCod,
		"isFetation": input.IsFetation, "algTypCod": input.AlgTypCod,
		"algTypeName": input.AlgTypeName, "algHonName": input.AlgHonName,
		"refusedSurvey": input.RefusedSurvey, "pastHisCod": input.PastHisCod,
		"bedLgs": input.BedLgs, "emgBed": input.EmgBed, "fssBed": input.FssBed,
		"frlgBed": input.FrlgBed, "jzys": input.Jzys, "ysxm": input.Ysxm,
		"ymQuBie": input.YmQuBie, "hisYsZd": input.HisYsZd,
		"ynxtGhid": input.YnxtGhid, "id": input.ID, "registerId": input.RegisterID,
		"patientName": input.PatientName, "patientIdentity": input.PatientIdentity,
		"patientBirthday": input.PatientBirthday, "patientPhone": input.PatientPhone,
		"patientAge": input.PatientAge, "patientAgeUnit": input.PatientAgeUnit,
		"patientSexCod": input.PatientSexCod, "patientTemp": input.PatientTemp,
		"lctzHxdZz": input.LctzHxdZz, "lctzWcdZz": input.LctzWcdZz,
		"lctzQtzzBm": input.LctzQtzzBm, "lctzQsttBz": input.LctzQsttBz,
		"lxbxsYwjcglszzbl": input.LxbxsYwjcglszzbl,
		"lxbxsJqywlsbljcs": input.LxbxsJqywlsbljcs, "lxbxsJqywcgs": input.LxbxsJqywcgs,
		"lxbxsQjcs": input.LxbxsQjcs, "yscrbFlag": input.YscrbFlag,
		"fenzhenQx": input.FenzhenQx, "fenzhenQxQt": input.FenzhenQxQt,
		"registerDate": input.RegisterDate, "precheckGh": input.PrecheckGh,
		"precheckName": input.PrecheckName, "infectiousRemark": input.preTriageInfectiousRemark(),
		"remark":    input.preTriageInfectiousRemark(),
		"emgRemark": input.EmgRemark,
		"cmpPsnCod": user.EmployeeNo, "preUsrNam": user.RealName,
	}
}

// preTriageInfectiousRemark 返回规范的传染病筛查备注，并兼容 Vue2 使用的 remark 字段。
func (input PreTriageRegistrationInput) preTriageInfectiousRemark() string {
	if input.InfectiousRemark != "" {
		return input.InfectiousRemark
	}
	return input.Remark
}

// validatePreTriageFloat 统一校验可空的小数生命体征是否落在闭区间内。
func validatePreTriageFloat(name string, value *float64, min, max float64) error {
	if value != nil && (*value < min || *value > max) {
		return fmt.Errorf("%s 必须在 %.0f 至 %.0f 之间", name, min, max)
	}
	return nil
}

// validatePreTriageTextLength 按字符数限制自由文本，避免中文被 UTF-8 字节数误判。
func validatePreTriageTextLength(name, value string, max int) error {
	if len([]rune(value)) > max {
		return fmt.Errorf("%s 不能超过 %d 个字符", name, max)
	}
	return nil
}

// containsPreTriageCode 校验一个编码是否属于固定临床枚举。
func containsPreTriageCode(values []string, value string) bool {
	for _, item := range values {
		if item == value {
			return true
		}
	}
	return false
}

// preTriageBoolCode 把 Vue3 布尔开关转换为患者列表旧契约使用的 1/0 字符串。
func preTriageBoolCode(value bool) string {
	if value {
		return "1"
	}
	return "0"
}
