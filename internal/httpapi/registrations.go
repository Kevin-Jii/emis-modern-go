// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：registrations.go
// 功能说明：负责登记相关的路由注册、请求校验、权限检查和响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/registration"
	"emis-unified-go/internal/store"
)

var (
	identityNumberPattern = regexp.MustCompile(`^(?:\d{15}|\d{17}[0-9Xx])$`)
	nonNegativeInteger    = regexp.MustCompile(`^\d+$`)
	temperaturePattern    = regexp.MustCompile(`^\d{1,3}(?:\.\d)?$`)
)

var registrationModules = map[string]string{
	model.RegistrationVaccination: "DOG_VACCINATION",
	model.RegistrationDogInjury:   "DOG_INJURY",
	model.RegistrationGeneral:     "GENERAL_REGISTRATION",
	model.RegistrationFever:       "FEVER_REGISTRATION",
	model.RegistrationInfectious:  "INFECTIOUS_REGISTRATION",
}

type registrationAPIPath struct {
	ProjectID   int64
	Resource    string
	ID          int64
	Subresource string
}

// apiProjectRegistrations 处理登记接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectRegistrations(w http.ResponseWriter, r *http.Request) {
	path, ok := projectRegistrationPath(r.URL.Path)
	if !ok {
		s.writeMessage(w, http.StatusNotFound, "登记接口路径无效")
		return
	}
	user, ok := s.currentUser(r)
	if !ok {
		s.writeMessage(w, http.StatusUnauthorized, "登录已失效")
		return
	}
	if !registrationPathAllowsMethod(path, r.Method) {
		registrationPathMethodNotAllowed(w, path)
		return
	}

	permissionResource := path.Resource
	if path.Subresource == "vaccinations" {
		permissionResource = model.RegistrationVaccination
	}
	if path.Subresource == "epidemiology" {
		permissionResource = model.RegistrationFever
	}
	if !s.requireRegistrationPermission(w, user, path.ProjectID, permissionResource, r.Method) {
		return
	}

	if path.Subresource != "" {
		s.apiRegistrationSubresource(w, r, user, path)
		return
	}
	if path.Resource == model.RegistrationVaccination {
		s.apiDogVaccinations(w, r, user, path)
		return
	}
	s.apiRegistrationRecords(w, r, user, path)
}

// apiRegistrationRecords 处理登记记录接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiRegistrationRecords(w http.ResponseWriter, r *http.Request, user model.User, path registrationAPIPath) {
	switch {
	case path.ID == 0 && r.Method == http.MethodGet:
		query, err := validatedRegistrationQuery(r.URL.Query())
		if err != nil {
			s.writeMessage(w, http.StatusBadRequest, err.Error())
			return
		}
		page, err := s.registrationService.List(r.Context(), path.Resource, path.ProjectID, user, query)
		if err != nil {
			s.writeMessage(w, http.StatusInternalServerError, "查询登记列表失败")
			return
		}
		s.writeJSON(w, http.StatusOK, registrationPageResponse(page))
	case path.ID == 0 && r.Method == http.MethodPost:
		value, err := decodeRegistrationBody(r, path.Resource)
		if err != nil {
			s.writeMessage(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := prepareRegistration(value, path.ProjectID, user, true); err != nil {
			s.writeMessage(w, http.StatusBadRequest, err.Error())
			return
		}
		event := registrationAuditEvent(r, registrationModules[path.Resource], "create", fmt.Sprintf("创建 %s 登记", path.Resource))
		created, err := s.registrationService.Create(r.Context(), path.Resource, user, value, event)
		if err != nil {
			s.writeRegistrationStoreError(w, err, "创建登记失败")
			return
		}
		s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "success", "data": created})
	case path.ID > 0 && r.Method == http.MethodGet:
		value, err := s.registrationService.Get(r.Context(), path.Resource, path.ProjectID, path.ID, user)
		if err != nil {
			s.writeRegistrationStoreError(w, err, "查询登记详情失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": value})
	case path.ID > 0 && r.Method == http.MethodPut:
		value, err := decodeRegistrationBody(r, path.Resource)
		if err != nil {
			s.writeMessage(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := prepareRegistration(value, path.ProjectID, user, false); err != nil {
			s.writeMessage(w, http.StatusBadRequest, err.Error())
			return
		}
		event := registrationAuditEvent(r, registrationModules[path.Resource], "update", fmt.Sprintf("更新登记 %d", path.ID))
		updated, err := s.registrationService.Update(r.Context(), path.Resource, path.ProjectID, path.ID, user, value, event)
		if err != nil {
			s.writeRegistrationStoreError(w, err, "更新登记失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": updated})
	case path.ID > 0 && r.Method == http.MethodDelete:
		event := registrationAuditEvent(r, registrationModules[path.Resource], "delete", fmt.Sprintf("删除登记 %d", path.ID))
		if err := s.registrationService.Delete(r.Context(), path.Resource, path.ProjectID, path.ID, user, event); err != nil {
			s.writeRegistrationStoreError(w, err, "删除登记失败")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		registrationMethodNotAllowed(w, path.ID > 0)
	}
}

// apiDogVaccinations 处理犬伤注射接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiDogVaccinations(w http.ResponseWriter, r *http.Request, user model.User, path registrationAPIPath) {
	switch {
	case path.ID == 0 && r.Method == http.MethodGet:
		query, err := validatedRegistrationQuery(r.URL.Query())
		if err != nil {
			s.writeMessage(w, http.StatusBadRequest, err.Error())
			return
		}
		page, err := s.registrationService.ListVaccinations(r.Context(), path.ProjectID, user, query)
		if err != nil {
			s.writeMessage(w, http.StatusInternalServerError, "查询犬伤注射列表失败")
			return
		}
		s.writeJSON(w, http.StatusOK, registrationPageResponse(page))
	case path.ID == 0 && r.Method == http.MethodPost:
		value, err := decodeDogVaccination(r)
		if err != nil {
			s.writeMessage(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := validateDogVaccination(value); err != nil {
			s.writeMessage(w, http.StatusBadRequest, err.Error())
			return
		}
		event := registrationAuditEvent(r, registrationModules[path.Resource], "create", "创建犬伤注射")
		created, err := s.registrationService.CreateVaccination(r.Context(), path.ProjectID, user, value, event)
		if err != nil {
			s.writeRegistrationStoreError(w, err, "创建犬伤注射记录失败")
			return
		}
		s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "success", "data": created})
	case path.ID > 0 && r.Method == http.MethodGet:
		value, err := s.registrationService.GetVaccination(r.Context(), path.ProjectID, path.ID, user)
		if err != nil {
			s.writeRegistrationStoreError(w, err, "查询犬伤注射详情失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": value})
	case path.ID > 0 && r.Method == http.MethodPut:
		value, err := decodeDogVaccination(r)
		if err != nil {
			s.writeMessage(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := validateDogVaccination(value); err != nil {
			s.writeMessage(w, http.StatusBadRequest, err.Error())
			return
		}
		event := registrationAuditEvent(r, registrationModules[path.Resource], "update", fmt.Sprintf("更新犬伤注射 %d", path.ID))
		updated, err := s.registrationService.UpdateVaccination(r.Context(), path.ProjectID, path.ID, user, value, event)
		if err != nil {
			s.writeRegistrationStoreError(w, err, "更新犬伤注射记录失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": updated})
	case path.ID > 0 && r.Method == http.MethodDelete:
		event := registrationAuditEvent(r, registrationModules[path.Resource], "delete", fmt.Sprintf("删除犬伤注射 %d", path.ID))
		if err := s.registrationService.DeleteVaccination(r.Context(), path.ProjectID, path.ID, user, event); err != nil {
			s.writeRegistrationStoreError(w, err, "删除犬伤注射记录失败")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		registrationMethodNotAllowed(w, path.ID > 0)
	}
}

// apiRegistrationSubresource 处理登记接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiRegistrationSubresource(w http.ResponseWriter, r *http.Request, user model.User, path registrationAPIPath) {
	switch path.Subresource {
	case "vaccinations":
		switch r.Method {
		case http.MethodGet:
			query, err := validatedRegistrationQuery(r.URL.Query())
			if err != nil {
				s.writeMessage(w, http.StatusBadRequest, err.Error())
				return
			}
			query.DogInjuryID = path.ID
			if _, err := s.registrationService.Get(r.Context(), model.RegistrationDogInjury, path.ProjectID, path.ID, user); err != nil {
				s.writeRegistrationStoreError(w, err, "犬伤门诊登记不存在")
				return
			}
			page, err := s.registrationService.ListVaccinations(r.Context(), path.ProjectID, user, query)
			if err != nil {
				s.writeMessage(w, http.StatusInternalServerError, "查询犬伤注射列表失败")
				return
			}
			s.writeJSON(w, http.StatusOK, registrationPageResponse(page))
		case http.MethodPost:
			values, isBatch, err := decodeDogVaccinationBatch(r)
			if err != nil {
				s.writeMessage(w, http.StatusBadRequest, err.Error())
				return
			}
			for index := range values {
				values[index].DogInjuryID = path.ID
				if err := validateDogVaccination(values[index]); err != nil {
					s.writeMessage(w, http.StatusBadRequest, fmt.Sprintf("vaccinations[%d]: %s", index, err))
					return
				}
			}
			detail := fmt.Sprintf("为犬伤登记 %d 创建 %d 条注射记录", path.ID, len(values))
			event := registrationAuditEvent(r, registrationModules[model.RegistrationVaccination], "create", detail)
			created, err := s.registrationService.CreateVaccinations(r.Context(), path.ProjectID, user, values, event)
			if err != nil {
				s.writeRegistrationStoreError(w, err, "创建犬伤注射记录失败")
				return
			}
			data := any(created[0])
			if isBatch {
				data = created
			}
			s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "success", "data": data})
		default:
			w.Header().Set("Allow", "GET, POST")
			s.writeMessage(w, http.StatusMethodNotAllowed, "请求方法不允许")
		}
	case "epidemiology":
		switch r.Method {
		case http.MethodGet:
			value, err := s.registrationService.GetEpidemiology(r.Context(), path.ProjectID, path.ID, user)
			if err != nil {
				s.writeRegistrationStoreError(w, err, "流行病学调查不存在")
				return
			}
			s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": value})
		case http.MethodPut:
			var value model.EpidemiologySurvey
			if err := decodeStrictJSON(r, &value); err != nil {
				s.writeMessage(w, http.StatusBadRequest, err.Error())
				return
			}
			if err := prepareEpidemiologySurvey(&value); err != nil {
				s.writeMessage(w, http.StatusBadRequest, err.Error())
				return
			}
			value.FeverRegistrationID = path.ID
			detail := fmt.Sprintf("保存发热登记 %d 的流行病学调查", path.ID)
			event := registrationAuditEvent(r, registrationModules[model.RegistrationFever], "update", detail)
			updated, err := s.registrationService.PutEpidemiology(r.Context(), path.ProjectID, path.ID, user, value, event)
			if err != nil {
				s.writeRegistrationStoreError(w, err, "保存流行病学调查失败")
				return
			}
			s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": updated})
		default:
			w.Header().Set("Allow", "GET, PUT")
			s.writeMessage(w, http.StatusMethodNotAllowed, "请求方法不允许")
		}
	}
}

// requireRegistrationPermission 校验并取得登记权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Server) requireRegistrationPermission(w http.ResponseWriter, user model.User, projectID int64, resource, method string) bool {
	moduleCode, ok := registrationModules[resource]
	if !ok || projectID <= 0 {
		s.writeMessage(w, http.StatusBadRequest, "登记资源或项目 ID 无效")
		return false
	}
	bit := registrationPermissionBit(method)
	if bit == 0 {
		w.Header().Set("Allow", "GET, POST, PUT, DELETE")
		s.writeMessage(w, http.StatusMethodNotAllowed, "请求方法不允许")
		return false
	}
	if !authz.HasBusinessPermission(user, projectID, moduleCode, bit) {
		s.writeJSON(w, http.StatusForbidden, map[string]any{
			"code": http.StatusForbidden, "message": "没有该登记资源的操作权限",
			"projectId":  projectID,
			"permission": authz.BusinessCode(projectID, moduleCode, authz.PermissionMaskCode(bit)),
		})
		return false
	}
	return true
}

// registrationPermissionBit 执行登记权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func registrationPermissionBit(method string) uint64 {
	switch method {
	case http.MethodGet:
		return authz.PermQuery
	case http.MethodPost:
		return authz.PermCreate
	case http.MethodPut, http.MethodPatch:
		return authz.PermUpdate
	case http.MethodDelete:
		return authz.PermDelete
	default:
		return 0
	}
}

// projectRegistrationPath 生成登记，并保持调用方约定的输入、输出和错误边界。
func projectRegistrationPath(path string) (registrationAPIPath, bool) {
	parts := strings.Split(strings.Trim(strings.TrimPrefix(path, "/api/v1/projects/"), "/"), "/")
	if len(parts) < 3 || len(parts) > 5 || parts[1] != "registrations" {
		return registrationAPIPath{}, false
	}
	projectID, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || projectID <= 0 {
		return registrationAPIPath{}, false
	}
	resource := parts[2]
	if _, ok := registrationModules[resource]; !ok {
		return registrationAPIPath{}, false
	}
	result := registrationAPIPath{ProjectID: projectID, Resource: resource}
	if len(parts) >= 4 {
		result.ID, err = strconv.ParseInt(parts[3], 10, 64)
		if err != nil || result.ID <= 0 {
			return registrationAPIPath{}, false
		}
	}
	if len(parts) == 5 {
		result.Subresource = parts[4]
		validVaccinations := resource == model.RegistrationDogInjury && result.Subresource == "vaccinations"
		validEpidemiology := resource == model.RegistrationFever && result.Subresource == "epidemiology"
		if !validVaccinations && !validEpidemiology {
			return registrationAPIPath{}, false
		}
	}
	return result, true
}

// isProjectRegistrationPath 判断是否为登记，并保持调用方约定的输入、输出和错误边界。
func isProjectRegistrationPath(path string) bool {
	_, ok := projectRegistrationPath(path)
	return ok
}

// registrationQueryFromValues 执行登记查询，并保持调用方约定的输入、输出和错误边界。
func registrationQueryFromValues(values url.Values) model.RegistrationListQuery {
	return model.RegistrationListQuery{
		PageNum:            int(int64Value(firstValue(values, "pageNum", "page"))),
		PageSize:           int(int64Value(firstValue(values, "pageSize", "limit"))),
		StartDate:          firstValue(values, "startDate", "startTime"),
		EndDate:            firstValue(values, "endDate", "endTime"),
		PatientName:        firstValue(values, "patientName"),
		Condition:          firstValue(values, "condition"),
		VisitType:          firstValue(values, "visitType"),
		TriageDestination:  firstValue(values, "triageDestination"),
		TreatmentCount:     firstValue(values, "treatmentCount"),
		VaccineType:        firstValue(values, "vaccineType"),
		VaccineBatchNumber: firstValue(values, "vaccineBatchNumber"),
	}
}

// validatedRegistrationQuery 执行登记查询，并保持调用方约定的输入、输出和错误边界。
func validatedRegistrationQuery(values url.Values) (model.RegistrationListQuery, error) {
	query := registrationQueryFromValues(values)
	var err error
	if query.StartDate, err = normalizeOptionalDate(query.StartDate); err != nil {
		return model.RegistrationListQuery{}, fmt.Errorf("startDate 格式无效")
	}
	if query.EndDate, err = normalizeOptionalDate(query.EndDate); err != nil {
		return model.RegistrationListQuery{}, fmt.Errorf("endDate 格式无效")
	}
	if query.StartDate != "" && query.EndDate != "" && query.StartDate > query.EndDate {
		return model.RegistrationListQuery{}, fmt.Errorf("startDate 不能晚于 endDate")
	}
	return query, nil
}

// decodeRegistrationBody 解码登记，并保持调用方约定的输入、输出和错误边界。
func decodeRegistrationBody(r *http.Request, resource string) (any, error) {
	var value any
	switch resource {
	case model.RegistrationGeneral:
		value = &model.GeneralRegistration{}
	case model.RegistrationDogInjury:
		value = &model.DogInjuryRegistration{}
	case model.RegistrationFever:
		value = &model.FeverRegistration{}
	case model.RegistrationInfectious:
		value = &model.InfectiousRegistration{}
	default:
		return nil, fmt.Errorf("不支持的登记资源")
	}
	if err := decodeStrictJSON(r, value); err != nil {
		return nil, err
	}
	return value, nil
}

// decodeDogVaccination 解码犬伤注射，并保持调用方约定的输入、输出和错误边界。
func decodeDogVaccination(r *http.Request) (model.DogVaccination, error) {
	var value model.DogVaccination
	err := decodeStrictJSON(r, &value)
	return value, err
}

// decodeDogVaccinationBatch 解码犬伤注射批量，并保持调用方约定的输入、输出和错误边界。
func decodeDogVaccinationBatch(r *http.Request) ([]model.DogVaccination, bool, error) {
	var raw json.RawMessage
	if err := decodeStrictJSON(r, &raw); err != nil {
		return nil, false, err
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, false, fmt.Errorf("请求 JSON 无效: 请求体不能为空")
	}
	if trimmed[0] != '[' {
		var value model.DogVaccination
		if err := decodeStrictJSONReader(bytes.NewReader(trimmed), &value); err != nil {
			return nil, false, err
		}
		return []model.DogVaccination{value}, false, nil
	}
	var values []model.DogVaccination
	if err := decodeStrictJSONReader(bytes.NewReader(trimmed), &values); err != nil {
		return nil, true, err
	}
	if len(values) == 0 || len(values) > 3 {
		return nil, true, fmt.Errorf("vaccinations 必须包含 1 至 3 条注射记录")
	}
	seenTypes := make(map[string]bool, len(values))
	for _, value := range values {
		if seenTypes[value.VaccineType] {
			return nil, true, fmt.Errorf("vaccinations 不能重复提交同一 vaccineType")
		}
		seenTypes[value.VaccineType] = true
	}
	return values, true, nil
}

// decodeStrictJSON 解码JSON，并保持调用方约定的输入、输出和错误边界。
func decodeStrictJSON(r *http.Request, target any) error {
	return decodeStrictJSONReader(io.LimitReader(r.Body, 1<<20), target)
}

// decodeStrictJSONReader 解码JSON，并保持调用方约定的输入、输出和错误边界。
func decodeStrictJSONReader(reader io.Reader, target any) error {
	decoder := json.NewDecoder(reader)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("请求 JSON 无效: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return fmt.Errorf("请求体只能包含一个 JSON 对象")
	}
	return nil
}

// prepareRegistration 准备登记，并保持调用方约定的输入、输出和错误边界。
func prepareRegistration(value any, projectID int64, user model.User, creating bool) error {
	base := registrationBaseFromPayload(value)
	if base == nil {
		return fmt.Errorf("登记数据类型无效")
	}
	base.ID = 0
	base.ProjectID = projectID
	base.DepartmentID, base.OwnerUserID = 0, 0
	base.RegisteredByUserID, base.RegisteredByName = 0, ""
	base.PatientName = strings.TrimSpace(base.PatientName)
	base.IdentityNumber = strings.TrimSpace(base.IdentityNumber)
	base.SexCode = strings.TrimSpace(base.SexCode)
	if base.PatientName == "" {
		return fmt.Errorf("patientName 患者姓名不能为空")
	}
	if base.IdentityNumber != "" && !identityNumberPattern.MatchString(base.IdentityNumber) {
		return fmt.Errorf("identityNumber 必须是 15 位或 18 位身份证号")
	}
	if base.Age != "" && !nonNegativeInteger.MatchString(base.Age) {
		return fmt.Errorf("age 必须是非负整数")
	}
	var err error
	if base.BirthDate, err = normalizeOptionalDate(base.BirthDate); err != nil {
		return fmt.Errorf("birthDate 格式无效")
	}
	if dogInjury, ok := value.(*model.DogInjuryRegistration); ok && base.RegisteredAt == "" && dogInjury.WorkDate != "" {
		base.RegisteredAt = dogInjury.WorkDate + " 00:00:00"
	}
	if base.RegisteredAt == "" && creating {
		base.RegisteredAt = time.Now().Format("2006-01-02 15:04:05")
	}
	if base.RegisteredAt, err = normalizeDateTime(base.RegisteredAt); err != nil {
		return fmt.Errorf("registeredAt 格式无效")
	}
	base.Status = strings.ToUpper(strings.TrimSpace(base.Status))
	if base.Status != "" && base.Status != "ACTIVE" && base.Status != "INACTIVE" && base.Status != "CANCELLED" {
		return fmt.Errorf("status 必须为 ACTIVE、INACTIVE 或 CANCELLED")
	}

	switch item := value.(type) {
	case *model.GeneralRegistration:
		return validateOptionalTemperature(item.Temperature)
	case *model.DogInjuryRegistration:
		if item.WorkDate, err = normalizeOptionalDate(item.WorkDate); err != nil || item.WorkDate == "" {
			return fmt.Errorf("workDate 日期不能为空且必须为 YYYY-MM-DD")
		}
		if item.HurtDate, err = normalizeOptionalDate(item.HurtDate); err != nil || item.HurtDate == "" {
			return fmt.Errorf("hurtDate 被伤日期不能为空且必须为 YYYY-MM-DD")
		}
		if base.IdentityNumber == "" || base.SexCode == "" {
			return fmt.Errorf("identityNumber 和 sexCode 均不能为空")
		}
		if item.HurtAnimalCode == "" || item.HurtCountCode == "" || item.WoundTreatmentCode == "" || strings.TrimSpace(item.WorkerName) == "" {
			return fmt.Errorf("hurtAnimalCode、hurtCountCode、woundTreatmentCode 和 workerName 均不能为空")
		}
		if item.HurtAnimalCode == "4" && strings.TrimSpace(item.HurtAnimalOther) == "" {
			return fmt.Errorf("hurtAnimalCode 为其他时 hurtAnimalOther 不能为空")
		}
		if item.ExposureGrade == "3" && !item.VaccineRequired && !item.ImmunoglobulinNeeded && !item.AntiserumNeeded {
			return fmt.Errorf("三级暴露至少需要选择一种处置措施")
		}
		base.RegisteredAt = item.WorkDate + " 00:00:00"
	case *model.FeverRegistration:
		return validateSymptomRegistration(item.SymptomRegistration, item.VisitType, true)
	case *model.InfectiousRegistration:
		return validateSymptomRegistration(item.SymptomRegistration, "", false)
	}
	return nil
}

// registrationBaseFromPayload 构建登记基础，并保持调用方约定的输入、输出和错误边界。
func registrationBaseFromPayload(value any) *model.RegistrationRecord {
	switch item := value.(type) {
	case *model.GeneralRegistration:
		return &item.RegistrationRecord
	case *model.DogInjuryRegistration:
		return &item.RegistrationRecord
	case *model.FeverRegistration:
		return &item.RegistrationRecord
	case *model.InfectiousRegistration:
		return &item.RegistrationRecord
	default:
		return nil
	}
}

// validateSymptomRegistration 校验登记，并保持调用方约定的输入、输出和错误边界。
func validateSymptomRegistration(value model.SymptomRegistration, visitType string, fever bool) error {
	if err := validateOptionalTemperature(value.Temperature); err != nil {
		return err
	}
	if len(value.RespiratorySymptoms) == 0 || len(value.GastrointestinalSymptoms) == 0 || len(value.OtherSymptoms) == 0 {
		return fmt.Errorf("respiratorySymptoms、gastrointestinalSymptoms 和 otherSymptoms 均至少选择一项")
	}
	if strings.TrimSpace(value.TriageDestination) == "" {
		return fmt.Errorf("triageDestination 分诊去向不能为空")
	}
	if strings.TrimSpace(value.PrecheckEmployeeNo) == "" {
		return fmt.Errorf("precheckEmployeeNo 预检人员工号不能为空")
	}
	if fever && visitType != "12" && visitType != "13" {
		return fmt.Errorf("visitType 必须为 12（首诊）或 13（复诊）")
	}
	return nil
}

// validateDogVaccination 校验犬伤注射，并保持调用方约定的输入、输出和错误边界。
func validateDogVaccination(value model.DogVaccination) error {
	if value.DogInjuryID <= 0 {
		return fmt.Errorf("dogInjuryId 犬伤门诊登记 ID 不能为空")
	}
	date, err := normalizeOptionalDate(value.VaccinationDate)
	if err != nil || date == "" {
		return fmt.Errorf("vaccinationDate 注射日期不能为空且必须为 YYYY-MM-DD")
	}
	if value.VaccineType != "1" && value.VaccineType != "2" && value.VaccineType != "3" {
		return fmt.Errorf("vaccineType 必须为 1（疫苗）、2（免疫球蛋白）或 3（抗血清）")
	}
	if strings.TrimSpace(value.VaccineBatchNumber) == "" || strings.TrimSpace(value.NurseName) == "" {
		return fmt.Errorf("vaccineBatchNumber 和 nurseName 不能为空")
	}
	return nil
}

// prepareEpidemiologySurvey 规范化流行病学调查输入，补齐关联发热登记标识并校验签名和症状字段。
func prepareEpidemiologySurvey(value *model.EpidemiologySurvey) error {
	if err := validateOptionalTemperature(value.Temperature); err != nil {
		return err
	}
	var err error
	if value.PatientSignedAt, err = normalizeOptionalDateTime(value.PatientSignedAt); err != nil {
		return fmt.Errorf("patientSignedAt 格式无效")
	}
	if value.ClinicianSignedAt, err = normalizeOptionalDateTime(value.ClinicianSignedAt); err != nil {
		return fmt.Errorf("clinicianSignedAt 格式无效")
	}
	return nil
}

// validateOptionalTemperature 校验体温，并保持调用方约定的输入、输出和错误边界。
func validateOptionalTemperature(value string) error {
	if value != "" && !temperaturePattern.MatchString(value) {
		return fmt.Errorf("temperature 必须是最多保留 1 位小数的数值")
	}
	return nil
}

// normalizeOptionalDate 归一化日期，并保持调用方约定的输入、输出和错误边界。
func normalizeOptionalDate(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		return "", err
	}
	return parsed.Format("2006-01-02"), nil
}

// normalizeDateTime 归一化日期，并保持调用方约定的输入、输出和错误边界。
func normalizeDateTime(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", fmt.Errorf("empty datetime")
	}
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02T15:04:05", time.RFC3339} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed.Format("2006-01-02 15:04:05"), nil
		}
	}
	return "", fmt.Errorf("invalid datetime")
}

// normalizeOptionalDateTime 归一化日期，并保持调用方约定的输入、输出和错误边界。
func normalizeOptionalDateTime(value string) (string, error) {
	if strings.TrimSpace(value) == "" {
		return "", nil
	}
	return normalizeDateTime(value)
}

// registrationPageResponse 构建登记页面响应，并保持调用方约定的输入、输出和错误边界。
func registrationPageResponse(page model.RegistrationPage) map[string]any {
	return map[string]any{
		"code": 200, "message": "success",
		"data":  map[string]any{"rows": page.Rows, "total": page.Total, "pageNum": page.PageNum, "pageSize": page.PageSize},
		"total": page.Total,
		"page":  map[string]any{"pageNum": page.PageNum, "pageSize": page.PageSize, "total": page.Total},
	}
}

// registrationAuditEvent 执行登记审计事件，并保持调用方约定的输入、输出和错误边界。
func registrationAuditEvent(r *http.Request, module, action, detail string) registration.AuditEvent {
	return registration.AuditEvent{
		Module: module,
		Action: action,
		Method: r.Method,
		Path:   r.URL.Path,
		Detail: detail,
		IP:     r.RemoteAddr,
	}
}

// registrationMethodNotAllowed 执行登记，并保持调用方约定的输入、输出和错误边界。
func registrationMethodNotAllowed(w http.ResponseWriter, detail bool) {
	if detail {
		w.Header().Set("Allow", "GET, PUT, DELETE")
	} else {
		w.Header().Set("Allow", "GET, POST")
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusMethodNotAllowed)
	_, _ = w.Write([]byte(`{"code":405,"message":"请求方法不允许","msg":"请求方法不允许"}`))
}

// registrationPathAllowsMethod 执行登记，并保持调用方约定的输入、输出和错误边界。
func registrationPathAllowsMethod(path registrationAPIPath, method string) bool {
	if path.Subresource == "vaccinations" {
		return method == http.MethodGet || method == http.MethodPost
	}
	if path.Subresource == "epidemiology" {
		return method == http.MethodGet || method == http.MethodPut
	}
	if path.ID > 0 {
		return method == http.MethodGet || method == http.MethodPut || method == http.MethodDelete
	}
	return method == http.MethodGet || method == http.MethodPost
}

// registrationPathMethodNotAllowed 执行登记，并保持调用方约定的输入、输出和错误边界。
func registrationPathMethodNotAllowed(w http.ResponseWriter, path registrationAPIPath) {
	switch path.Subresource {
	case "vaccinations":
		w.Header().Set("Allow", "GET, POST")
	case "epidemiology":
		w.Header().Set("Allow", "GET, PUT")
	default:
		registrationMethodNotAllowed(w, path.ID > 0)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusMethodNotAllowed)
	_, _ = w.Write([]byte(`{"code":405,"message":"请求方法不允许","msg":"请求方法不允许"}`))
}

// writeRegistrationStoreError 写入登记存储错误，并保持调用方约定的输入、输出和错误边界。
func (s *Server) writeRegistrationStoreError(w http.ResponseWriter, err error, fallback string) {
	switch {
	case errors.Is(err, store.ErrConflict):
		s.writeAPIError(w, http.StatusConflict, "CONCURRENT_MODIFICATION", "记录已被其他用户修改，请刷新后重试")
	case errors.Is(err, store.ErrNotFound):
		s.writeMessage(w, http.StatusNotFound, "登记记录不存在")
	case errors.Is(err, store.ErrAccessDenied):
		s.writeMessage(w, http.StatusForbidden, "登记记录不在当前数据权限范围内")
	default:
		s.writeMessage(w, http.StatusInternalServerError, fallback)
	}
}
