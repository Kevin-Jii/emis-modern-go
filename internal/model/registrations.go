// Package model（业务模块）提供的能力包括：业务数据模型、请求对象与响应对象定义。
//
// 文件名称：registrations.go
// 功能说明：定义登记相关的领域模型、输入结构和输出结构。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package model

const (
	RegistrationDogInjury   = "dog-injuries"
	RegistrationGeneral     = "general-patients"
	RegistrationFever       = "fever-patients"
	RegistrationInfectious  = "infectious-diseases"
	RegistrationVaccination = "dog-vaccinations"
)

type RegistrationRecord struct {
	ID                 int64  `json:"id"`
	ProjectID          int64  `json:"projectId"`
	RegistrationType   string `json:"registrationType"`
	PatientName        string `json:"patientName"`
	IdentityNumber     string `json:"identityNumber"`
	VisitCard          string `json:"visitCard"`
	MedicalRecordNo    string `json:"medicalRecordNo"`
	SexCode            string `json:"sexCode"`
	BirthDate          string `json:"birthDate"`
	Age                string `json:"age"`
	AgeUnit            string `json:"ageUnit"`
	Phone              string `json:"phone"`
	CurrentAddress     string `json:"currentAddress"`
	HouseholdAddress   string `json:"householdAddress"`
	RegisteredAt       string `json:"registeredAt"`
	RegisteredByUserID int64  `json:"registeredByUserId"`
	RegisteredByName   string `json:"registeredByName"`
	DepartmentID       int64  `json:"departmentId"`
	OwnerUserID        int64  `json:"ownerUserId"`
	Status             string `json:"status"`
	Version            uint64 `json:"version"`
	Remark             string `json:"remark"`
	CreatedAt          string `json:"createdAt"`
	UpdatedAt          string `json:"updatedAt"`
}

type GeneralRegistration struct {
	RegistrationRecord
	EmergencySequence int64  `json:"emergencySequence"`
	PatientSourceID   string `json:"patientSourceId"`
	Temperature       string `json:"temperature"`
	Pulse             string `json:"pulse"`
	RespiratoryRate   string `json:"respiratoryRate"`
	SystolicPressure  string `json:"systolicPressure"`
	DiastolicPressure string `json:"diastolicPressure"`
	OxygenSaturation  string `json:"oxygenSaturation"`
	Symptoms          string `json:"symptoms"`
	DestinationCode   string `json:"destinationCode"`
}

type DogInjuryRegistration struct {
	RegistrationRecord
	WorkDate             string `json:"workDate"`
	HurtDate             string `json:"hurtDate"`
	HurtSite             string `json:"hurtSite"`
	HurtAnimalCode       string `json:"hurtAnimalCode"`
	HurtAnimalOther      string `json:"hurtAnimalOther"`
	HurtLocation         string `json:"hurtLocation"`
	ProfessionCode       string `json:"professionCode"`
	HurtCountCode        string `json:"hurtCountCode"`
	ExposureGrade        string `json:"exposureGrade"`
	WoundTreatmentCode   string `json:"woundTreatmentCode"`
	VaccineRequired      bool   `json:"vaccineRequired"`
	ImmunoglobulinNeeded bool   `json:"immunoglobulinNeeded"`
	AntiserumNeeded      bool   `json:"antiserumNeeded"`
	TreatmentCount       string `json:"treatmentCount"`
	WorkerName           string `json:"workerName"`
}

type SymptomRegistration struct {
	Temperature              string   `json:"temperature"`
	RespiratorySymptoms      []string `json:"respiratorySymptoms"`
	GastrointestinalSymptoms []string `json:"gastrointestinalSymptoms"`
	OtherSymptoms            []string `json:"otherSymptoms"`
	OtherSymptomDescription  string   `json:"otherSymptomDescription"`
	BodyPain                 bool     `json:"bodyPain"`
	SimilarSymptomExposure   bool     `json:"similarSymptomExposure"`
	SimilarCaseContact       bool     `json:"similarCaseContact"`
	RecentTravelAbroad       bool     `json:"recentTravelAbroad"`
	PoultryContact           bool     `json:"poultryContact"`
	SuspectedInfectious      bool     `json:"suspectedInfectious"`
	TriageDestination        string   `json:"triageDestination"`
	OtherTriageDestination   string   `json:"otherTriageDestination"`
	PrecheckEmployeeNo       string   `json:"precheckEmployeeNo"`
	PrecheckEmployeeName     string   `json:"precheckEmployeeName"`
}

type FeverRegistration struct {
	RegistrationRecord
	SymptomRegistration
	VisitType       string `json:"visitType"`
	FromRiskArea    bool   `json:"fromRiskArea"`
	HealthCodeColor string `json:"healthCodeColor"`
}

type InfectiousRegistration struct {
	RegistrationRecord
	SymptomRegistration
	Occupation         string `json:"occupation"`
	Workplace          string `json:"workplace"`
	VectorBiteExposure bool   `json:"vectorBiteExposure"`
	MaskWorn           bool   `json:"maskWorn"`
}

type DogVaccination struct {
	ID                 int64  `json:"id"`
	ProjectID          int64  `json:"projectId"`
	DogInjuryID        int64  `json:"dogInjuryId"`
	VaccinationDate    string `json:"vaccinationDate"`
	VaccineType        string `json:"vaccineType"`
	PatientName        string `json:"patientName"`
	SexCode            string `json:"sexCode"`
	ProfessionCode     string `json:"professionCode"`
	Phone              string `json:"phone"`
	VaccineBatchNumber string `json:"vaccineBatchNumber"`
	NurseName          string `json:"nurseName"`
	DepartmentID       int64  `json:"departmentId"`
	OwnerUserID        int64  `json:"ownerUserId"`
	Version            uint64 `json:"version"`
	CreatedAt          string `json:"createdAt"`
	UpdatedAt          string `json:"updatedAt"`
}

type EpidemiologySurvey struct {
	FeverRegistrationID       int64    `json:"feverRegistrationId"`
	PatientName               string   `json:"patientName"`
	Temperature               string   `json:"temperature"`
	Phone                     string   `json:"phone"`
	CurrentAddress            string   `json:"currentAddress"`
	HouseholdAddress          string   `json:"householdAddress"`
	DomesticRiskTravel        bool     `json:"domesticRiskTravel"`
	OverseasTravel            bool     `json:"overseasTravel"`
	RiskAreaContact           bool     `json:"riskAreaContact"`
	InfectedPersonContact     bool     `json:"infectedPersonContact"`
	ClusterCase               bool     `json:"clusterCase"`
	CohabitantCase            bool     `json:"cohabitantCase"`
	ColdChainFoodWorker       bool     `json:"coldChainFoodWorker"`
	ObservationSiteWorker     bool     `json:"observationSiteWorker"`
	COVIDCareWorker           bool     `json:"covidCareWorker"`
	BorderContactWorker       bool     `json:"borderContactWorker"`
	CommunityHealthMonitoring bool     `json:"communityHealthMonitoring"`
	RecentCOVIDSymptoms       []string `json:"recentCovidSymptoms"`
	PatientSignature          string   `json:"patientSignature"`
	PatientSignedAt           string   `json:"patientSignedAt"`
	ClinicianSignature        string   `json:"clinicianSignature"`
	ClinicianSignedAt         string   `json:"clinicianSignedAt"`
	Version                   uint64   `json:"version"`
	CreatedAt                 string   `json:"createdAt"`
	UpdatedAt                 string   `json:"updatedAt"`
}

type RegistrationListQuery struct {
	PageNum            int
	PageSize           int
	StartDate          string
	EndDate            string
	PatientName        string
	Condition          string
	VisitType          string
	TriageDestination  string
	TreatmentCount     string
	VaccineType        string
	VaccineBatchNumber string
	DogInjuryID        int64
}

type RegistrationPage struct {
	Rows     []any
	Total    int
	PageNum  int
	PageSize int
}
