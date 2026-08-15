package aestheticstore

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"emis-unified-go/internal/aesthetic"
)

type listDefinition struct {
	table       string
	jsonObject  string
	queryField  string
	statusField string
	orderBy     string
}

var listDefinitions = map[string]listDefinition{
	"customers":                  {"customers", `JSON_OBJECT('customerId',customer_id,'customerNo',customer_no,'fullName',full_name,'mobile',CASE WHEN mobile='' THEN '' WHEN CHAR_LENGTH(mobile)<=7 THEN REPEAT('*',CHAR_LENGTH(mobile)) ELSE CONCAT(LEFT(mobile,3),'****',RIGHT(mobile,4)) END,'status',status,'version',version)`, "CONCAT(customer_no,' ',full_name,' ',mobile)", "status", "customer_id DESC"},
	"catalog":                    {"catalog_items", `JSON_OBJECT('catalogItemId',catalog_item_id,'itemCode',item_code,'name',item_name,'category',category_code,'price',CAST(price AS CHAR),'status',status,'version',version)`, "CONCAT(item_code,' ',item_name)", "status", "catalog_item_id DESC"},
	"packages":                   {"packages", `JSON_OBJECT('packageId',package_id,'packageCode',package_code,'name',package_name,'price',CAST(price AS CHAR),'status',status,'version',version)`, "CONCAT(package_code,' ',package_name)", "status", "package_id DESC"},
	"customer-packages":          {"customer_packages", `JSON_OBJECT('customerPackageId',customer_package_id,'customerId',customer_id,'packageId',package_id,'purchasedQuantity',CAST(purchased_quantity AS CHAR),'remainingQuantity',CAST(remaining_quantity AS CHAR),'status',status,'version',version)`, "customer_package_id", "status", "customer_package_id DESC"},
	"resources":                  {"resources", `JSON_OBJECT('resourceId',resource_id,'resourceCode',resource_code,'type',resource_type,'name',resource_name,'slotMinutes',slot_minutes,'status',status,'version',version)`, "CONCAT(resource_code,' ',resource_name)", "status", "resource_id DESC"},
	"work-schedules":             {"resource_work_schedules", `JSON_OBJECT('workScheduleId',work_schedule_id,'resourceId',resource_id,'scheduleDate',CAST(schedule_date AS CHAR),'startTime',CAST(start_time AS CHAR),'endTime',CAST(end_time AS CHAR),'capacity',capacity,'status',status,'version',version)`, "schedule_date", "status", "work_schedule_id DESC"},
	"appointments":               {"appointments", `JSON_OBJECT('appointmentId',appointment_id,'appointmentNo',appointment_no,'customerId',customer_id,'scheduledStart',DATE_FORMAT(scheduled_start,'%Y-%m-%dT%H:%i:%sZ'),'scheduledEnd',DATE_FORMAT(scheduled_end,'%Y-%m-%dT%H:%i:%sZ'),'status',status,'version',version)`, "appointment_no", "status", "scheduled_start DESC"},
	"consultations":              {"consultations", `JSON_OBJECT('consultationId',consultation_id,'consultationNo',consultation_no,'customerId',customer_id,'consultantUserId',consultant_user_id,'status',status,'version',version)`, "CONCAT(consultation_no,' ',needs_summary)", "status", "consultation_id DESC"},
	"treatment-plans":            {"treatment_plans", `JSON_OBJECT('treatmentPlanId',treatment_plan_id,'planNo',plan_no,'customerId',customer_id,'title',title,'status',status,'version',version)`, "CONCAT(plan_no,' ',title)", "status", "treatment_plan_id DESC"},
	"orders":                     {"orders", `JSON_OBJECT('orderId',order_id,'orderNo',order_no,'customerId',customer_id,'latestPaymentId',(SELECT COALESCE(MAX(p.payment_id),0) FROM payments p WHERE p.project_id=orders.project_id AND p.order_id=orders.order_id),'total',CAST(total AS CHAR),'paid',CAST(paid AS CHAR),'refunded',CAST(refunded AS CHAR),'status',status,'version',version)`, "order_no", "status", "order_id DESC"},
	"payments":                   {"payments", `JSON_OBJECT('paymentId',payment_id,'paymentNo',payment_no,'orderId',order_id,'amount',CAST(amount AS CHAR),'method',payment_method,'status',status,'version',version)`, "payment_no", "status", "payment_id DESC"},
	"treatments":                 {"treatment_records", `JSON_OBJECT('treatmentRecordId',treatment_record_id,'treatmentNo',record_no,'customerId',customer_id,'catalogItemId',catalog_item_id,'status',status,'version',version)`, "record_no", "status", "treatment_record_id DESC"},
	"consent-templates":          {"consent_templates", `JSON_OBJECT('consentTemplateId',consent_template_id,'templateCode',template_code,'templateName',template_name,'templateRevision',template_revision,'fileId',file_id,'fileSha256',file_sha256,'status',status,'version',version)`, "CONCAT(template_code,' ',template_name)", "status", "consent_template_id DESC"},
	"consents":                   {"consent_signatures", `JSON_OBJECT('consentSignatureId',consent_signature_id,'consentTemplateId',consent_template_id,'customerId',customer_id,'treatmentRecordId',COALESCE(treatment_record_id,0),'fileId',file_id,'fileSha256',file_sha256,'signerName',signer_name,'status',status,'version',version)`, "signer_name", "status", "consent_signature_id DESC"},
	"followups":                  {"follow_ups", `JSON_OBJECT('followUpId',follow_up_id,'customerId',customer_id,'scheduledAt',DATE_FORMAT(due_at,'%Y-%m-%dT%H:%i:%sZ'),'channel',channel,'status',status,'version',version)`, "channel", "status", "follow_up_id DESC"},
	"imports":                    {"import_jobs", `JSON_OBJECT('importJobId',import_job_id,'importType',source_type,'fileName',source_file_name,'status',status,'totalRows',total_rows,'succeededRows',succeeded_rows,'failedRows',failed_rows,'version',version)`, "source_file_name", "status", "import_job_id DESC"},
	"stores":                     {"aesthetic_stores", `JSON_OBJECT('aestheticStoreId',aesthetic_store_id,'storeCode',store_code,'storeName',store_name,'externalStoreId',external_store_id,'externalOrgId',external_org_id,'externalDepartmentId',external_department_id,'timezone',timezone,'status',status,'version',version)`, "CONCAT(store_code,' ',store_name,' ',external_store_id)", "status", "aesthetic_store_id DESC"},
	"customer-ownerships":        {"customer_ownerships", `JSON_OBJECT('customerOwnershipId',customer_ownership_id,'customerId',customer_id,'aestheticStoreId',aesthetic_store_id,'ownershipType',ownership_type,'effectiveAt',DATE_FORMAT(effective_at,'%Y-%m-%dT%H:%i:%sZ'),'effectiveUntil',IF(effective_until IS NULL,NULL,DATE_FORMAT(effective_until,'%Y-%m-%dT%H:%i:%sZ')),'status',status,'version',version)`, "CONCAT(customer_id,' ',aesthetic_store_id,' ',ownership_type)", "status", "effective_at DESC"},
	"customer-service-relations": {"customer_service_relations", `JSON_OBJECT('customerServiceRelationId',customer_service_relation_id,'customerId',customer_id,'customerOwnershipId',COALESCE(customer_ownership_id,0),'ownershipStoreId',COALESCE(ownership_store_id,0),'serviceStoreId',service_store_id,'businessType',business_type,'businessId',business_id,'externalServedByUserId',external_served_by_user_id,'servedAt',DATE_FORMAT(served_at,'%Y-%m-%dT%H:%i:%sZ'),'endedAt',IF(ended_at IS NULL,NULL,DATE_FORMAT(ended_at,'%Y-%m-%dT%H:%i:%sZ')),'status',status,'version',version)`, "CONCAT(customer_id,' ',business_type,' ',business_id)", "status", "served_at DESC"},
	"visit-receptions":           {"visit_receptions", `JSON_OBJECT('visitReceptionId',visit_reception_id,'receptionNo',reception_no,'customerId',customer_id,'customerServiceRelationId',customer_service_relation_id,'serviceStoreId',service_store_id,'appointmentId',COALESCE(appointment_id,0),'externalReceptionistUserId',external_receptionist_user_id,'externalDepartmentId',external_department_id,'arrivedAt',DATE_FORMAT(arrived_at,'%Y-%m-%dT%H:%i:%sZ'),'completedAt',IF(completed_at IS NULL,NULL,DATE_FORMAT(completed_at,'%Y-%m-%dT%H:%i:%sZ')),'status',status,'notes',notes,'version',version)`, "CONCAT(reception_no,' ',customer_id)", "status", "arrived_at DESC"},
	"shift-definitions":          {"shift_definitions", `JSON_OBJECT('shiftDefinitionId',shift_definition_id,'aestheticStoreId',aesthetic_store_id,'shiftCode',shift_code,'shiftName',shift_name,'startTime',CAST(start_time AS CHAR),'endTime',CAST(end_time AS CHAR),'spansNextDay',spans_next_day,'status',status,'version',version)`, "CONCAT(shift_code,' ',shift_name,' ',aesthetic_store_id)", "status", "shift_definition_id DESC"},
	"employee-schedules":         {"employee_schedules", `JSON_OBJECT('employeeScheduleId',employee_schedule_id,'aestheticStoreId',aesthetic_store_id,'shiftDefinitionId',shift_definition_id,'externalEmployeeUserId',external_employee_user_id,'externalDepartmentId',external_department_id,'scheduleDate',CAST(schedule_date AS CHAR),'scheduledStart',DATE_FORMAT(scheduled_start,'%Y-%m-%dT%H:%i:%sZ'),'scheduledEnd',DATE_FORMAT(scheduled_end,'%Y-%m-%dT%H:%i:%sZ'),'status',status,'version',version)`, "CONCAT(external_employee_user_id,' ',schedule_date)", "status", "scheduled_start DESC"},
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
	result := map[string]any{"projectId": projectID}
	counts := []struct {
		key, query string
		args       []any
	}{
		{"activeCustomers", `SELECT COUNT(*) FROM customers WHERE project_id=? AND status='ACTIVE' AND deleted_at IS NULL`, []any{projectID}},
		{"todayAppointments", `SELECT COUNT(*) FROM appointments WHERE project_id=? AND scheduled_start>=? AND scheduled_start<?`, []any{projectID, start, end}},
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
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM customers WHERE project_id=? AND created_at>=? AND created_at<?`, projectID, start, end).Scan(&value.CustomerCount); err != nil {
		return value, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM appointments WHERE project_id=? AND scheduled_start>=? AND scheduled_start<?`, projectID, start, end).Scan(&value.AppointmentCount); err != nil {
		return value, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM orders WHERE project_id=? AND created_at>=? AND created_at<? AND status<>'CANCELLED'`, projectID, start, end).Scan(&value.OrderCount); err != nil {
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
