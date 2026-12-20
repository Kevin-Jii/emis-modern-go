package aestheticstore

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"emis-unified-go/internal/aesthetic"
	"emis-unified-go/internal/campusctx"
)

type listDefinition struct {
	table       string
	jsonObject  string
	queryField  string
	statusField string
	orderBy     string
}

const treatmentPlanListJSON = `JSON_OBJECT(
	'treatmentPlanId',treatment_plan_id,
	'consultationId',COALESCE(consultation_id,0),
	'appointmentId',COALESCE(appointment_id,0),
	'planNo',plan_no,
	'customerId',customer_id,
	'title',title,
	'summary',COALESCE(summary,''),
	'ownerUserId',owner_user_id,
	'status',status,
	'version',version,
	'items',(SELECT COALESCE(JSON_ARRAYAGG(JSON_OBJECT(
		'treatmentPlanItemId',tpi.treatment_plan_item_id,
		'catalogItemId',tpi.catalog_item_id,
		'packageId',COALESCE(tpi.package_id,0),
		'description',tpi.notes,
		'quantity',tpi.quantity,
		'unitPrice',CAST(tpi.final_price AS CHAR)
	)),JSON_ARRAY()) FROM treatment_plan_items tpi
		WHERE tpi.project_id=treatment_plans.project_id AND tpi.treatment_plan_id=treatment_plans.treatment_plan_id)
)`

const orderListJSON = `JSON_OBJECT(
	'orderId',order_id,
	'orderNo',order_no,
	'customerId',customer_id,
	'treatmentPlanId',COALESCE(treatment_plan_id,0),
	'latestPaymentId',(SELECT COALESCE(MAX(p.payment_id),0) FROM payments p WHERE p.project_id=orders.project_id AND p.order_id=orders.order_id),
	'total',CAST(total AS CHAR),
	'paid',CAST(paid AS CHAR),
	'refunded',CAST(refunded AS CHAR),
	'status',status,
	'version',version,
	'items',(SELECT COALESCE(JSON_ARRAYAGG(JSON_OBJECT(
		'orderItemId',oi.order_item_id,
		'treatmentPlanItemId',COALESCE(oi.treatment_plan_item_id,0),
		'catalogItemId',COALESCE(oi.catalog_item_id,0),
		'packageId',COALESCE(oi.package_id,0),
		'description',oi.item_name,
		'quantity',oi.quantity,
		'unitPrice',CAST(oi.unit_price AS CHAR),
		'fulfilledQuantity',CAST(oi.fulfilled_quantity AS CHAR)
	)),JSON_ARRAY()) FROM order_items oi
		WHERE oi.project_id=orders.project_id AND oi.order_id=orders.order_id)
)`

const paymentListJSON = `JSON_OBJECT(
	'paymentId',payment_id,
	'paymentNo',payment_no,
	'orderId',order_id,
	'amount',CAST(amount AS CHAR),
	'refunded',(SELECT CAST(COALESCE(SUM(r.amount),0.00) AS CHAR) FROM refunds r
		WHERE r.project_id=payments.project_id AND r.payment_id=payments.payment_id AND r.status='CONFIRMED'),
	'method',payment_method,
	'referenceNo',COALESCE(provider_transaction_no,''),
	'status',status,
	'version',version,
	'confirmedAt',DATE_FORMAT(CONVERT_TZ(paid_at,'+08:00','+00:00'),'%Y-%m-%dT%H:%i:%sZ')
)`

const treatmentListJSON = `JSON_OBJECT(
	'treatmentRecordId',treatment_record_id,
	'treatmentNo',record_no,
	'customerId',customer_id,
	'orderId',(SELECT COALESCE(MAX(oi.order_id),0) FROM order_items oi
		WHERE oi.project_id=treatment_records.project_id AND oi.order_item_id=treatment_records.order_item_id),
	'orderItemId',COALESCE(order_item_id,0),
	'treatmentPlanItemId',COALESCE(treatment_plan_item_id,0),
	'appointmentId',COALESCE(appointment_id,0),
	'catalogItemId',catalog_item_id,
	'procedureName',procedure_name,
	'performedBy',practitioner_user_id,
	'performedAt',DATE_FORMAT(CONVERT_TZ(treatment_started_at,'+08:00','+00:00'),'%Y-%m-%dT%H:%i:%sZ'),
	'treatmentEndedAt',IF(treatment_ended_at IS NULL,NULL,DATE_FORMAT(CONVERT_TZ(treatment_ended_at,'+08:00','+00:00'),'%Y-%m-%dT%H:%i:%sZ')),
	'treatmentSite',treatment_site,
	'clinicalNotes',COALESCE(procedure_notes,''),
	'signedAt',IF(signed_at IS NULL,NULL,DATE_FORMAT(CONVERT_TZ(signed_at,'+08:00','+00:00'),'%Y-%m-%dT%H:%i:%sZ')),
	'status',status,
	'version',version
)`

const dailyCloseReopenRequestListJSON = `JSON_OBJECT(
	'reopenRequestId',reopen_request_id,
	'dailyClosureId',daily_closure_id,
	'businessDate',(SELECT DATE_FORMAT(dc.business_date,'%Y-%m-%d') FROM daily_closures dc
		WHERE dc.project_id=daily_closure_reopen_requests.project_id AND dc.daily_closure_id=daily_closure_reopen_requests.daily_closure_id),
	'reason',reason,
	'status',status,
	'requestedBy',requested_by,
	'requestedAt',DATE_FORMAT(CONVERT_TZ(requested_at,'+08:00','+00:00'),'%Y-%m-%dT%H:%i:%sZ'),
	'approvedBy',approved_by,
	'approvedAt',IF(approved_at IS NULL,NULL,DATE_FORMAT(CONVERT_TZ(approved_at,'+08:00','+00:00'),'%Y-%m-%dT%H:%i:%sZ')),
	'approvalReason',approval_reason,
	'version',version
)`

var listDefinitions = map[string]listDefinition{
	"customers":                    {"customers", `JSON_OBJECT('customerId',customer_id,'customerNo',customer_no,'fullName',full_name,'mobile',CASE WHEN mobile='' THEN '' WHEN CHAR_LENGTH(mobile)<=7 THEN REPEAT('*',CHAR_LENGTH(mobile)) ELSE CONCAT(LEFT(mobile,3),'****',RIGHT(mobile,4)) END,'gender',gender,'source',source,'status',status,'version',version)`, "CONCAT(customer_no,' ',full_name,' ',mobile)", "status", "customer_id DESC"},
	"catalog":                      {"catalog_items", `JSON_OBJECT('catalogItemId',catalog_item_id,'itemCode',item_code,'name',item_name,'category',category_code,'price',CAST(price AS CHAR),'durationMinutes',duration_minutes,'status',status,'version',version)`, "CONCAT(item_code,' ',item_name)", "status", "catalog_item_id DESC"},
	"packages":                     {"packages", `JSON_OBJECT('packageId',package_id,'packageCode',package_code,'name',package_name,'price',CAST(price AS CHAR),'status',status,'version',version,'items',(SELECT COALESCE(JSON_ARRAYAGG(JSON_OBJECT('catalogItemId',pi.catalog_item_id,'quantity',pi.quantity,'unitPrice',CAST(pi.unit_price AS CHAR))),JSON_ARRAY()) FROM package_items pi WHERE pi.project_id=packages.project_id AND pi.package_id=packages.package_id))`, "CONCAT(package_code,' ',package_name)", "status", "package_id DESC"},
	"customer-packages":            {"customer_packages", `JSON_OBJECT('customerPackageId',customer_package_id,'customerId',customer_id,'packageId',package_id,'packageCode',(SELECT p.package_code FROM packages p WHERE p.project_id=customer_packages.project_id AND p.package_id=customer_packages.package_id),'packageName',(SELECT p.package_name FROM packages p WHERE p.project_id=customer_packages.project_id AND p.package_id=customer_packages.package_id),'sourceOrderId',COALESCE(source_order_id,0),'purchasedQuantity',CAST(purchased_quantity AS CHAR),'remainingQuantity',CAST(remaining_quantity AS CHAR),'validFrom',DATE_FORMAT(valid_from,'%Y-%m-%d'),'validUntil',IF(valid_until IS NULL,NULL,DATE_FORMAT(valid_until,'%Y-%m-%d')),'status',status,'version',version)`, "customer_package_id", "status", "customer_package_id DESC"},
	"resources":                    {"resources", `JSON_OBJECT('resourceId',resource_id,'resourceCode',resource_code,'type',resource_type,'name',resource_name,'slotMinutes',slot_minutes,'externalUserId',external_user_id,'departmentId',department_id,'aestheticStoreId',COALESCE(aesthetic_store_id,0),'status',status,'version',version)`, "CONCAT(resource_code,' ',resource_name)", "status", "resource_id DESC"},
	"work-schedules":               {"resource_work_schedules", `JSON_OBJECT('workScheduleId',work_schedule_id,'resourceId',resource_id,'aestheticStoreId',COALESCE(aesthetic_store_id,0),'shiftDefinitionId',COALESCE(shift_definition_id,0),'employeeScheduleId',COALESCE(employee_schedule_id,0),'scheduleDate',CAST(schedule_date AS CHAR),'startTime',CAST(start_time AS CHAR),'endTime',CAST(end_time AS CHAR),'capacity',capacity,'status',status,'version',version)`, "schedule_date", "status", "work_schedule_id DESC"},
	"appointments":                 {"appointments", `JSON_OBJECT('appointmentId',appointment_id,'appointmentNo',appointment_no,'customerId',customer_id,'serviceStoreId',service_store_id,'appointmentType',appointment_type,'consultantUserId',COALESCE(consultant_user_id,0),'departmentId',COALESCE(department_id,0),'scheduledStart',DATE_FORMAT(CONVERT_TZ(scheduled_start,'+08:00','+00:00'),'%Y-%m-%dT%H:%i:%sZ'),'scheduledEnd',DATE_FORMAT(CONVERT_TZ(scheduled_end,'+08:00','+00:00'),'%Y-%m-%dT%H:%i:%sZ'),'status',status,'version',version)`, "appointment_no", "status", "scheduled_start DESC"},
	"consultations":                {"consultations", `JSON_OBJECT('consultationId',consultation_id,'consultationNo',consultation_no,'customerId',customer_id,'appointmentId',COALESCE(appointment_id,0),'consultantUserId',COALESCE(consultant_user_id,0),'needsSummary',COALESCE(needs_summary,''),'contraindications',COALESCE(contraindications,''),'recommendation',COALESCE(recommendation,''),'status',status,'version',version)`, "CONCAT(consultation_no,' ',needs_summary)", "status", "consultation_id DESC"},
	"treatment-plans":              {"treatment_plans", treatmentPlanListJSON, "CONCAT(plan_no,' ',title)", "status", "treatment_plan_id DESC"},
	"orders":                       {"orders", orderListJSON, "order_no", "status", "order_id DESC"},
	"payments":                     {"payments", paymentListJSON, "payment_no", "status", "payment_id DESC"},
	"treatments":                   {"treatment_records", treatmentListJSON, "record_no", "status", "treatment_record_id DESC"},
	"consent-templates":            {"consent_templates", `JSON_OBJECT('consentTemplateId',consent_template_id,'templateCode',template_code,'templateName',template_name,'templateRevision',template_revision,'fileId',COALESCE(file_id,0),'fileSha256',COALESCE(file_sha256,''),'dynamicFormId',COALESCE(dynamic_form_id,''),'dynamicFormVersion',COALESCE(dynamic_form_version,0),'definitionSnapshot',definition_snapshot,'definitionSha256',COALESCE(definition_sha256,''),'status',status,'version',version)`, "CONCAT(template_code,' ',template_name,' ',COALESCE(dynamic_form_id,''))", "status", "consent_template_id DESC"},
	"consents":                     {"consent_signatures", `JSON_OBJECT('consentSignatureId',consent_signature_id,'consentTemplateId',consent_template_id,'customerId',customer_id,'treatmentRecordId',COALESCE(treatment_record_id,0),'fileId',COALESCE(file_id,0),'fileSha256',COALESCE(file_sha256,''),'dynamicFormId',COALESCE(dynamic_form_id,''),'dynamicFormVersion',COALESCE(dynamic_form_version,0),'definitionSnapshot',definition_snapshot,'definitionSha256',COALESCE(definition_sha256,''),'formData',form_data,'formDataSha256',COALESCE(form_data_sha256,''),'signerUserId',signer_user_id,'signerName',signer_name,'signerRole',signer_role,'signatureMethod',signature_method,'signatureDigest',signature_digest,'signedContentHash',signed_content_hash,'signedAt',DATE_FORMAT(CONVERT_TZ(signed_at,'+08:00','+00:00'),'%Y-%m-%dT%H:%i:%sZ'),'status',status,'version',version)`, "signer_name", "status", "consent_signature_id DESC"},
	"followups":                    {"follow_ups", `JSON_OBJECT('followUpId',follow_up_id,'customerId',customer_id,'treatmentRecordId',COALESCE(treatment_record_id,0),'scheduledAt',DATE_FORMAT(CONVERT_TZ(due_at,'+08:00','+00:00'),'%Y-%m-%dT%H:%i:%sZ'),'channel',channel,'assigneeUserId',assignee_user_id,'status',status,'outcome',outcome,'version',version)`, "channel", "status", "follow_up_id DESC"},
	"imports":                      {"import_jobs", `JSON_OBJECT('importJobId',import_job_id,'importType',source_type,'fileName',source_file_name,'status',status,'totalRows',total_rows,'succeededRows',succeeded_rows,'failedRows',failed_rows,'createdBy',created_by,'createdAt',DATE_FORMAT(CONVERT_TZ(created_at,'+08:00','+00:00'),'%Y-%m-%dT%H:%i:%sZ'),'version',version)`, "source_file_name", "status", "import_job_id DESC"},
	"organizations":                {"aesthetic_organizations", `JSON_OBJECT('organizationId',organization_id,'parentOrganizationId',COALESCE(parent_organization_id,0),'organizationCode',organization_code,'organizationName',organization_name,'organizationType',organization_type,'status',status,'version',version)`, "CONCAT(organization_code,' ',organization_name)", "status", "organization_id DESC"},
	"stores":                       {"aesthetic_stores", `JSON_OBJECT('aestheticStoreId',aesthetic_store_id,'organizationId',organization_id,'storeCode',store_code,'storeName',store_name,'status',status,'version',version)`, "CONCAT(store_code,' ',store_name)", "status", "aesthetic_store_id DESC"},
	"platform-store-mappings":      {"aesthetic_store_platform_mappings", `JSON_OBJECT('platformStoreMappingId',platform_store_mapping_id,'aestheticStoreId',aesthetic_store_id,'platformStoreId',platform_store_id,'platformOrgId',platform_org_id,'platformDepartmentId',platform_department_id,'status',status,'version',version)`, "CONCAT(aesthetic_store_id,' ',platform_store_id,' ',platform_org_id,' ',platform_department_id)", "status", "platform_store_mapping_id DESC"},
	"departments":                  {"aesthetic_departments", `JSON_OBJECT('aestheticDepartmentId',aesthetic_department_id,'organizationId',organization_id,'aestheticStoreId',aesthetic_store_id,'parentDepartmentId',COALESCE(parent_department_id,0),'departmentCode',department_code,'departmentName',department_name,'departmentType',department_type,'platformDepartmentId',platform_department_id,'status',status,'version',version)`, "CONCAT(department_code,' ',department_name)", "status", "aesthetic_department_id DESC"},
	"employees":                    {"aesthetic_employees", `JSON_OBJECT('aestheticEmployeeId',aesthetic_employee_id,'organizationId',organization_id,'aestheticStoreId',aesthetic_store_id,'aestheticDepartmentId',aesthetic_department_id,'platformUserId',platform_user_id,'employeeNo',employee_no,'employeeName',employee_name,'positionType',position_type,'status',status,'version',version)`, "CONCAT(employee_no,' ',employee_name,' ',platform_user_id)", "status", "aesthetic_employee_id DESC"},
	"customer-service-assignments": {"customer_service_assignments", `JSON_OBJECT('customerServiceAssignmentId',customer_service_assignment_id,'customerId',customer_id,'customerOwnershipId',customer_ownership_id,'ownershipStoreId',ownership_store_id,'aestheticEmployeeId',aesthetic_employee_id,'serviceRole',service_role,'isPrimary',is_primary,'effectiveAt',DATE_FORMAT(CONVERT_TZ(effective_at,'+08:00','+00:00'),'%Y-%m-%dT%H:%i:%sZ'),'effectiveUntil',IF(effective_until IS NULL,NULL,DATE_FORMAT(CONVERT_TZ(effective_until,'+08:00','+00:00'),'%Y-%m-%dT%H:%i:%sZ')),'status',status,'version',version)`, "CONCAT(customer_id,' ',aesthetic_employee_id,' ',service_role)", "status", "effective_at DESC"},
	"department-schedules":         {"department_schedules", `JSON_OBJECT('departmentScheduleId',department_schedule_id,'aestheticStoreId',aesthetic_store_id,'aestheticDepartmentId',aesthetic_department_id,'shiftDefinitionId',shift_definition_id,'scheduleDate',CAST(schedule_date AS CHAR),'requiredStaffCount',required_staff_count,'notes',notes,'status',status,'version',version)`, "CONCAT(aesthetic_department_id,' ',schedule_date)", "status", "schedule_date DESC,department_schedule_id DESC"},
	"customer-ownerships":          {"customer_ownerships", `JSON_OBJECT('customerOwnershipId',customer_ownership_id,'customerId',customer_id,'aestheticStoreId',aesthetic_store_id,'ownershipType',ownership_type,'effectiveAt',DATE_FORMAT(CONVERT_TZ(effective_at,'+08:00','+00:00'),'%Y-%m-%dT%H:%i:%sZ'),'effectiveUntil',IF(effective_until IS NULL,NULL,DATE_FORMAT(CONVERT_TZ(effective_until,'+08:00','+00:00'),'%Y-%m-%dT%H:%i:%sZ')),'status',status,'version',version)`, "CONCAT(customer_id,' ',aesthetic_store_id,' ',ownership_type)", "status", "effective_at DESC"},
	"customer-service-relations":   {"customer_service_relations", `JSON_OBJECT('customerServiceRelationId',customer_service_relation_id,'customerId',customer_id,'customerOwnershipId',COALESCE(customer_ownership_id,0),'ownershipStoreId',COALESCE(ownership_store_id,0),'serviceStoreId',service_store_id,'businessType',business_type,'businessId',business_id,'externalServedByUserId',external_served_by_user_id,'servedAt',DATE_FORMAT(CONVERT_TZ(served_at,'+08:00','+00:00'),'%Y-%m-%dT%H:%i:%sZ'),'endedAt',IF(ended_at IS NULL,NULL,DATE_FORMAT(CONVERT_TZ(ended_at,'+08:00','+00:00'),'%Y-%m-%dT%H:%i:%sZ')),'status',status,'version',version)`, "CONCAT(customer_id,' ',business_type,' ',business_id)", "status", "served_at DESC"},
	"visit-receptions":             {"visit_receptions", `JSON_OBJECT('visitReceptionId',visit_reception_id,'receptionNo',reception_no,'customerId',customer_id,'customerServiceRelationId',customer_service_relation_id,'serviceStoreId',service_store_id,'appointmentId',COALESCE(appointment_id,0),'receptionistEmployeeId',COALESCE(receptionist_employee_id,0),'temporaryStewardEmployeeId',COALESCE(temporary_steward_employee_id,0),'externalReceptionistUserId',external_receptionist_user_id,'externalDepartmentId',external_department_id,'arrivedAt',DATE_FORMAT(CONVERT_TZ(arrived_at,'+08:00','+00:00'),'%Y-%m-%dT%H:%i:%sZ'),'completedAt',IF(completed_at IS NULL,NULL,DATE_FORMAT(CONVERT_TZ(completed_at,'+08:00','+00:00'),'%Y-%m-%dT%H:%i:%sZ')),'status',status,'notes',notes,'version',version)`, "CONCAT(reception_no,' ',customer_id)", "status", "arrived_at DESC"},
	"shift-definitions":            {"shift_definitions", `JSON_OBJECT('shiftDefinitionId',shift_definition_id,'aestheticStoreId',aesthetic_store_id,'shiftCode',shift_code,'shiftName',shift_name,'startTime',CAST(start_time AS CHAR),'endTime',CAST(end_time AS CHAR),'spansNextDay',spans_next_day,'status',status,'version',version)`, "CONCAT(shift_code,' ',shift_name,' ',aesthetic_store_id)", "status", "shift_definition_id DESC"},
	"employee-schedules":           {"employee_schedules", `JSON_OBJECT('employeeScheduleId',employee_schedule_id,'aestheticStoreId',aesthetic_store_id,'shiftDefinitionId',shift_definition_id,'aestheticEmployeeId',COALESCE(aesthetic_employee_id,0),'externalEmployeeUserId',external_employee_user_id,'externalDepartmentId',external_department_id,'scheduleDate',CAST(schedule_date AS CHAR),'scheduledStart',DATE_FORMAT(CONVERT_TZ(scheduled_start,'+08:00','+00:00'),'%Y-%m-%dT%H:%i:%sZ'),'scheduledEnd',DATE_FORMAT(CONVERT_TZ(scheduled_end,'+08:00','+00:00'),'%Y-%m-%dT%H:%i:%sZ'),'status',status,'version',version)`, "CONCAT(external_employee_user_id,' ',schedule_date)", "status", "scheduled_start DESC"},
	"daily-close-reopen-requests":  {"daily_closure_reopen_requests", dailyCloseReopenRequestListJSON, "reason", "status", "requested_at DESC"},
}

func (s *Store) List(ctx context.Context, projectID int64, resource string, query aesthetic.PageQuery) (aesthetic.Page, error) {
	definition, ok := listDefinitions[resource]
	if !ok || projectID <= 0 {
		return aesthetic.Page{}, aesthetic.ErrInvalidInput
	}
	if query.Page <= 0 {
		query.Page = 1
	}
	if query.PageSize <= 0 {
		query.PageSize = 20
	}
	if query.PageSize > 100 {
		query.PageSize = 100
	}
	where := []string{"project_id=?"}
	args := []any{projectID}
	if strings.TrimSpace(query.Query) != "" {
		where = append(where, definition.queryField+" LIKE ?")
		args = append(args, "%"+strings.TrimSpace(query.Query)+"%")
	}
	if strings.TrimSpace(query.Status) != "" {
		where = append(where, definition.statusField+"=?")
		args = append(args, normalizeStatus(query.Status, ""))
	}
	if strings.TrimSpace(query.Source) != "" {
		if resource != "customers" {
			return aesthetic.Page{}, aesthetic.ErrInvalidInput
		}
		where = append(where, "source=?")
		args = append(args, normalizeStatus(query.Source, ""))
	}
	if query.CustomerID > 0 {
		if !supportsCustomerIDFilter(resource) {
			return aesthetic.Page{}, aesthetic.ErrInvalidInput
		}
		where = append(where, "customer_id=?")
		args = append(args, query.CustomerID)
	}
	if err := appendOrganizationFilters(resource, query, &where, &args); err != nil {
		return aesthetic.Page{}, err
	}
	if query.StoreScope != nil {
		appendStoreScope(resource, query.StoreScope.StoreIDs, &where, &args)
	}
	if strings.TrimSpace(query.StartDate) != "" || strings.TrimSpace(query.EndDate) != "" {
		if resource != "appointments" || strings.TrimSpace(query.StartDate) == "" || strings.TrimSpace(query.EndDate) == "" {
			return aesthetic.Page{}, aesthetic.ErrInvalidInput
		}
		fromDate, start, _, err := shanghaiBusinessDateRange(query.StartDate)
		if err != nil {
			return aesthetic.Page{}, aesthetic.ErrInvalidInput
		}
		toDate, _, end, err := shanghaiBusinessDateRange(query.EndDate)
		if err != nil || toDate.Before(fromDate) {
			return aesthetic.Page{}, aesthetic.ErrInvalidInput
		}
		where = append(where, "scheduled_start>=?", "scheduled_start<?")
		args = append(args, start, end)
	}
	// 三期：核心业务表（客户/预约/订单）按当前院区收窄；其余资源表
	// 未加 campus_id 前不收窄（探针降级），加列后在此扩名单。
	switch resource {
	case "customers", "appointments", "orders":
		campusID, narrowing := campusctx.FilterWithoutUser(ctx)
		campusctx.AppendWhere(ctx, s.db, definition.table, "", campusID, narrowing, &where, &args)
	}
	whereSQL := strings.Join(where, " AND ")
	var total int64
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+definition.table+" WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return aesthetic.Page{}, err
	}
	queryArgs := append(append([]any{}, args...), query.PageSize, (query.Page-1)*query.PageSize)
	rows, err := s.db.QueryContext(ctx, "SELECT "+definition.jsonObject+" FROM "+definition.table+" WHERE "+whereSQL+" ORDER BY "+definition.orderBy+" LIMIT ? OFFSET ?", queryArgs...)
	if err != nil {
		return aesthetic.Page{}, err
	}
	defer rows.Close()
	items := make([]map[string]any, 0)
	for rows.Next() {
		var payload []byte
		if err := rows.Scan(&payload); err != nil {
			return aesthetic.Page{}, err
		}
		var item map[string]any
		if err := json.Unmarshal(payload, &item); err != nil {
			return aesthetic.Page{}, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return aesthetic.Page{}, err
	}
	return aesthetic.Page{Items: items, Total: total, Page: query.Page, PageSize: query.PageSize}, nil
}

func supportsCustomerIDFilter(resource string) bool {
	switch resource {
	case "customer-packages", "customer-ownerships", "customer-service-relations", "customer-service-assignments", "visit-receptions":
		return true
	default:
		return false
	}
}

func appendOrganizationFilters(resource string, query aesthetic.PageQuery, where *[]string, args *[]any) error {
	if query.AestheticStoreID > 0 {
		field := map[string]string{"stores": "aesthetic_store_id", "platform-store-mappings": "aesthetic_store_id", "departments": "aesthetic_store_id", "employees": "aesthetic_store_id", "customer-ownerships": "aesthetic_store_id", "customer-service-relations": "service_store_id", "customer-service-assignments": "ownership_store_id", "visit-receptions": "service_store_id", "shift-definitions": "aesthetic_store_id", "employee-schedules": "aesthetic_store_id", "department-schedules": "aesthetic_store_id", "resources": "aesthetic_store_id", "work-schedules": "aesthetic_store_id", "appointments": "service_store_id"}[resource]
		if field == "" {
			return aesthetic.ErrInvalidInput
		}
		*where = append(*where, field+"=?")
		*args = append(*args, query.AestheticStoreID)
	}
	if query.AestheticDepartmentID > 0 {
		field := map[string]string{"departments": "aesthetic_department_id", "employees": "aesthetic_department_id", "department-schedules": "aesthetic_department_id"}[resource]
		if field == "" {
			return aesthetic.ErrInvalidInput
		}
		*where = append(*where, field+"=?")
		*args = append(*args, query.AestheticDepartmentID)
	}
	if query.AestheticEmployeeID > 0 {
		field := map[string]string{"employees": "aesthetic_employee_id", "customer-service-assignments": "aesthetic_employee_id", "employee-schedules": "aesthetic_employee_id", "visit-receptions": "temporary_steward_employee_id"}[resource]
		if field == "" {
			return aesthetic.ErrInvalidInput
		}
		*where = append(*where, field+"=?")
		*args = append(*args, query.AestheticEmployeeID)
	}
	if query.OrganizationID > 0 {
		field := map[string]string{"organizations": "organization_id", "stores": "organization_id", "departments": "organization_id", "employees": "organization_id"}[resource]
		if field == "" {
			return aesthetic.ErrInvalidInput
		}
		*where = append(*where, field+"=?")
		*args = append(*args, query.OrganizationID)
	}
	return nil
}

func appendStoreScope(resource string, storeIDs []int64, where *[]string, args *[]any) {
	if len(storeIDs) == 0 {
		*where = append(*where, "1=0")
		return
	}
	marks := placeholders(len(storeIDs))
	field := map[string]string{"stores": "aesthetic_store_id", "platform-store-mappings": "aesthetic_store_id", "departments": "aesthetic_store_id", "employees": "aesthetic_store_id", "customer-ownerships": "aesthetic_store_id", "customer-service-relations": "service_store_id", "customer-service-assignments": "ownership_store_id", "visit-receptions": "service_store_id", "shift-definitions": "aesthetic_store_id", "employee-schedules": "aesthetic_store_id", "department-schedules": "aesthetic_store_id", "resources": "aesthetic_store_id", "work-schedules": "aesthetic_store_id", "appointments": "service_store_id"}[resource]
	if resource == "organizations" {
		*where = append(*where, "organization_id IN (SELECT organization_id FROM aesthetic_stores scoped_store WHERE scoped_store.project_id=aesthetic_organizations.project_id AND scoped_store.aesthetic_store_id IN ("+marks+"))")
	} else if resource == "customers" {
		*where = append(*where, "customer_id IN (SELECT customer_id FROM customer_ownerships scoped_ownership WHERE scoped_ownership.project_id=customers.project_id AND scoped_ownership.status='ACTIVE' AND scoped_ownership.aesthetic_store_id IN ("+marks+"))")
	} else if field != "" {
		*where = append(*where, field+" IN ("+marks+")")
	} else {
		*where = append(*where, "1=0")
		return
	}
	for _, id := range storeIDs {
		*args = append(*args, id)
	}
}

// campusCountSuffix 给聚合计数查询拼院区收窄后缀（迁移未跑/未声明时为空）。
func (s *Store) campusCountSuffix(ctx context.Context, table string) (string, []any) {
	campusID, narrowing := campusctx.FilterWithoutUser(ctx)
	clause, args := campusctx.WhereClause(ctx, s.db, table, "", campusID, narrowing)
	if clause == "" {
		return "", nil
	}
	return " AND " + clause, args
}

func (s *Store) Dashboard(ctx context.Context, projectID int64) (map[string]any, error) {
	if projectID <= 0 {
		return nil, aesthetic.ErrInvalidInput
	}
	location, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return nil, err
	}
	today := s.now().In(location).Format(time.DateOnly)
	_, start, end, err := shanghaiBusinessDateRange(today)
	if err != nil {
		return nil, err
	}
	customerSuffix, customerArgs := s.campusCountSuffix(ctx, "customers")
	appointmentSuffix, appointmentArgs := s.campusCountSuffix(ctx, "appointments")
	result := map[string]any{"projectId": projectID}
	counts := []struct {
		key, query string
		args       []any
	}{
		{"activeCustomers", `SELECT COUNT(*) FROM customers WHERE project_id=? AND status='ACTIVE' AND deleted_at IS NULL` + customerSuffix, append([]any{projectID}, customerArgs...)},
		{"todayAppointments", `SELECT COUNT(*) FROM appointments WHERE project_id=? AND scheduled_start>=? AND scheduled_start<?` + appointmentSuffix, append([]any{projectID, start, end}, appointmentArgs...)},
		{"pendingFollowups", `SELECT COUNT(*) FROM follow_ups WHERE project_id=? AND status='PENDING'`, []any{projectID}},
		{"pendingImports", `SELECT COUNT(*) FROM import_jobs WHERE project_id=? AND status IN ('PENDING','PROCESSING')`, []any{projectID}},
	}
	for _, item := range counts {
		var count int64
		if err := s.db.QueryRowContext(ctx, item.query, item.args...).Scan(&count); err != nil {
			return nil, err
		}
		result[item.key] = count
	}
	var gross, refund aesthetic.Money
	if err := s.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount),0.00) FROM payments WHERE project_id=? AND paid_at>=? AND paid_at<? AND status IN ('CONFIRMED','REFUNDED')`, projectID, start, end).Scan(&gross); err != nil {
		return nil, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount),0.00) FROM refunds WHERE project_id=? AND completed_at>=? AND completed_at<? AND status='CONFIRMED'`, projectID, start, end).Scan(&refund); err != nil {
		return nil, err
	}
	grossMinor, _ := aesthetic.ParseMoney(gross)
	refundMinor, _ := aesthetic.ParseMoney(refund)
	result["todayGross"], result["todayRefund"], result["todayNet"] = gross, refund, aesthetic.FormatMoney(grossMinor-refundMinor)
	return result, nil
}

func (s *Store) ReportSummary(ctx context.Context, projectID int64, from, to string) (aesthetic.ReportSummary, error) {
	if projectID <= 0 {
		return aesthetic.ReportSummary{}, aesthetic.ErrInvalidInput
	}
	fromDate, start, _, err := shanghaiBusinessDateRange(from)
	if err != nil {
		return aesthetic.ReportSummary{}, aesthetic.ErrInvalidInput
	}
	toDate, _, end, err := shanghaiBusinessDateRange(to)
	if err != nil || toDate.Before(fromDate) {
		return aesthetic.ReportSummary{}, aesthetic.ErrInvalidInput
	}
	value := aesthetic.ReportSummary{ProjectID: projectID, From: from, To: to}
	customerSuffix, customerArgs := s.campusCountSuffix(ctx, "customers")
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM customers WHERE project_id=? AND created_at>=? AND created_at<?`+customerSuffix, append([]any{projectID, start, end}, customerArgs...)...).Scan(&value.CustomerCount); err != nil {
		return value, err
	}
	appointmentSuffix, appointmentArgs := s.campusCountSuffix(ctx, "appointments")
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM appointments WHERE project_id=? AND scheduled_start>=? AND scheduled_start<?`+appointmentSuffix, append([]any{projectID, start, end}, appointmentArgs...)...).Scan(&value.AppointmentCount); err != nil {
		return value, err
	}
	orderSuffix, orderArgs := s.campusCountSuffix(ctx, "orders")
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM orders WHERE project_id=? AND created_at>=? AND created_at<? AND status<>'CANCELLED'`+orderSuffix, append([]any{projectID, start, end}, orderArgs...)...).Scan(&value.OrderCount); err != nil {
		return value, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(CASE WHEN direction='CREDIT' THEN amount ELSE 0 END),0.00),COALESCE(SUM(CASE WHEN direction='DEBIT' THEN amount ELSE 0 END),0.00) FROM account_ledger WHERE project_id=? AND business_date BETWEEN ? AND ?`, projectID, from, to).Scan(&value.Gross, &value.Refund); err != nil {
		return value, err
	}
	gross, _ := aesthetic.ParseMoney(value.Gross)
	refund, _ := aesthetic.ParseMoney(value.Refund)
	value.Net = aesthetic.FormatMoney(gross - refund)
	return value, nil
}
