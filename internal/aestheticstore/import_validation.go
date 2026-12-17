package aestheticstore

import (
	"emis-unified-go/internal/aesthetic"
	"encoding/json"
	"strings"
)

const importTimezone = "Asia/Shanghai"

var supportedImportTypes = map[string]struct{}{
	"CUSTOMERS":         {},
	"CATALOG":           {},
	"PACKAGES":          {},
	"CUSTOMER_PACKAGES": {},
	"ENTITLEMENTS":      {},
	"OPENING_BALANCES":  {},
	"APPOINTMENTS":      {},
	"ORDERS":            {},
	"PAYMENTS":          {},
	"REFUNDS":           {},
	"TREATMENTS":        {},
	"FOLLOWUPS":         {},
}

type importRowIssue struct {
	status  string
	code    string
	message string
}

type importValidatedRow struct {
	number int64
	data   map[string]any
	raw    []byte
	issue  *importRowIssue
}

func normalizeImportType(value string) (string, bool) {
	value = normalizeStatus(value, "")
	switch value {
	case "TREATMENT_ITEMS":
		value = "CATALOG"
	case "TRANSACTIONS":
		value = "ORDERS"
	}
	_, ok := supportedImportTypes[value]
	return value, ok
}

func validateImportRows(importType string, input []aesthetic.ImportRowInput) ([]importValidatedRow, int64, error) {
	rows := make([]importValidatedRow, 0, len(input))
	seenNumbers := make(map[int64]struct{}, len(input))
	for index, source := range input {
		number := source.RowNumber
		if number <= 0 {
			number = int64(index + 1)
		}
		row := importValidatedRow{number: number, data: source.Data}
		if _, exists := seenNumbers[number]; exists {
			setImportIssue(&row, "INVALID", "DUPLICATE_ROW_NUMBER", "rowNumber must be unique within the import")
		}
		seenNumbers[number] = struct{}{}
		if len(source.Data) == 0 {
			setImportIssue(&row, "INVALID", "EMPTY_ROW", "import row cannot be empty")
		} else if row.issue == nil {
			validateImportRowFields(importType, &row)
		}
		var err error
		row.raw, err = json.Marshal(source.Data)
		if err != nil {
			return nil, 0, aesthetic.ErrInvalidInput
		}
		rows = append(rows, row)
	}
	validateImportBatch(importType, rows)
	var failed int64
	for index := range rows {
		if rows[index].issue != nil {
			failed++
		}
	}
	return rows, failed, nil
}

func validateImportRowFields(importType string, row *importValidatedRow) {
	switch importType {
	case "CUSTOMERS":
		validateCustomerImportRow(row)
	case "CATALOG":
		validateCatalogImportRow(row)
	case "PACKAGES":
		validatePackageImportRow(row)
	case "CUSTOMER_PACKAGES", "ENTITLEMENTS":
		validateEntitlementImportRow(row)
	case "OPENING_BALANCES":
		validateOpeningBalanceImportRow(row)
	case "APPOINTMENTS":
		validateAppointmentImportRow(row)
	case "ORDERS", "PAYMENTS", "REFUNDS":
		validateFinanceImportRow(importType, row)
	case "TREATMENTS":
		validateTreatmentImportRow(row)
	case "FOLLOWUPS":
		validateFollowUpImportRow(row)
	default:
		setImportIssue(row, "UNSUPPORTED", "UNSUPPORTED_IMPORT_TYPE", "import type is not supported")
	}
}

func validateCustomerImportRow(row *importValidatedRow) {
	requireImportString(row, "customer_no", 64)
	requireImportString(row, "full_name", 100)
	optionalImportString(row, "mpi_patient_id", 100)
	optionalImportString(row, "identity_number", 100)
	optionalImportString(row, "preferred_name", 100)
	optionalImportString(row, "mobile", 50)
	optionalImportString(row, "wechat_id", 100)
	optionalImportString(row, "source", 64)
	optionalImportString(row, "membership_level", 40)
	optionalImportString(row, "allergy_notes", 2000)
	optionalImportString(row, "risk_notes", 2000)
	optionalImportDate(row, "birth_date")
	optionalImportEnum(row, "gender", "UNKNOWN", "FEMALE", "MALE", "OTHER")
	optionalImportEnum(row, "status", "ACTIVE", "INACTIVE")
	if value, ok := importValue(row.data, "tags"); ok && value != nil {
		switch typed := value.(type) {
		case string:
			if len(typed) > 2000 {
				setImportIssue(row, "INVALID", "FIELD_TOO_LONG", "tags exceeds 2000 characters")
			}
		case []any, []string:
		default:
			setImportIssue(row, "INVALID", "FIELD_TYPE_INVALID", "tags must be a comma-separated string or array")
		}
	}
}

func validateCatalogImportRow(row *importValidatedRow) {
	requireImportString(row, "item_code", 64)
	requireImportString(row, "item_name", 200)
	optionalImportString(row, "category_code", 64)
	optionalImportString(row, "description", 2000)
	requireImportMoney(row, "price_cny", false)
	duration, ok := importInt64(row.data, "duration_minutes")
	if !ok || duration < 0 || duration > 1440 {
		setImportIssue(row, "INVALID", "DURATION_INVALID", "duration_minutes must be an integer from 0 to 1440")
	}
	optionalImportString(row, "tax_category_code", 64)
	optionalImportEnum(row, "status", "ACTIVE", "INACTIVE")
}

func validatePackageImportRow(row *importValidatedRow) {
	requireImportString(row, "package_code", 64)
	requireImportString(row, "package_name", 200)
	optionalImportString(row, "description", 2000)
	requireImportMoney(row, "package_price_cny", false)
	validDays, ok := importInt64(row.data, "valid_days")
	if !ok || validDays < 0 || validDays > 36500 {
		setImportIssue(row, "INVALID", "VALID_DAYS_INVALID", "valid_days must be an integer from 0 to 36500")
	}
	requireImportString(row, "item_code", 64)
	requireImportQuantity(row, "quantity", true)
	requireImportMoney(row, "item_unit_price_cny", false)
	if value, exists := importValue(row.data, "sort_order"); exists && importText(value) != "" {
		if _, ok := importInt64(row.data, "sort_order"); !ok {
			setImportIssue(row, "INVALID", "SORT_ORDER_INVALID", "sort_order must be an integer")
		}
	}
	optionalImportEnum(row, "status", "ACTIVE", "INACTIVE")
}

func validateEntitlementImportRow(row *importValidatedRow) {
	requireImportString(row, "batch_no", 128)
	requireImportString(row, "source_row_no", 128)
	requireImportString(row, "customer_no", 64)
	requireImportEnum(row, "entry_type", "PACKAGE_ENTITLEMENT")
	requireImportString(row, "package_code", 64)
	requireImportString(row, "item_code", 64)
	requireImportQuantity(row, "quantity", true)
	optionalImportDate(row, "expires_on")
	requireImportDate(row, "as_of_date")
	optionalImportString(row, "source_document_no", 128)
	optionalImportString(row, "notes", 1000)
}

func validateOpeningBalanceImportRow(row *importValidatedRow) {
	requireImportString(row, "batch_no", 128)
	requireImportString(row, "source_row_no", 128)
	requireImportString(row, "customer_no", 64)
	requireImportEnum(row, "entry_type", "ACCOUNT_BALANCE")
	requireImportMoney(row, "amount_cny", true)
	requireImportDate(row, "as_of_date")
	optionalImportString(row, "source_document_no", 128)
	optionalImportString(row, "notes", 1000)
}

func validateAppointmentImportRow(row *importValidatedRow) {
	requireImportString(row, "appointment_no", 64)
	requireImportString(row, "customer_no", 64)
	optionalImportString(row, "appointment_type", 40)
	start, startOK := requireImportTime(row, "start_at")
	end, endOK := requireImportTime(row, "end_at")
	if startOK && endOK && !end.After(start) {
		setImportIssue(row, "INVALID", "TIME_RANGE_INVALID", "end_at must be later than start_at")
	}
	if value, ok := importValue(row.data, "consultant_employee_no"); !ok || importText(value) == "" {
		setImportIssue(row, "INVALID", "REQUIRED_FIELD", "consultant_employee_no is required")
	} else if id, ok := importPositiveInt64(row.data, "consultant_employee_no"); !ok || id <= 0 {
		setImportIssue(row, "UNSUPPORTED", "EXTERNAL_EMPLOYEE_ID_REQUIRED", "consultant_employee_no must contain the positive platform user ID")
	}
	if value, ok := importValue(row.data, "department_code"); !ok || importText(value) == "" {
		setImportIssue(row, "INVALID", "REQUIRED_FIELD", "department_code is required")
	} else if id, ok := importPositiveInt64(row.data, "department_code"); !ok || id <= 0 {
		setImportIssue(row, "UNSUPPORTED", "EXTERNAL_DEPARTMENT_ID_REQUIRED", "department_code must contain the positive platform department ID")
	}
	requireImportEnum(row, "resource_type", "STAFF", "ROOM", "EQUIPMENT")
	requireImportString(row, "resource_code", 64)
	optionalImportString(row, "notes", 1000)
	requireImportEnum(row, "status", "REQUESTED", "CONFIRMED")
}

func validateFinanceImportRow(importType string, row *importValidatedRow) {
	requireImportString(row, "order_no", 64)
	requireImportString(row, "customer_no", 64)
	event := requireImportEnum(row, "event_type", "ORDER_ITEM", "PAYMENT", "REFUND")
	if importType == "PAYMENTS" && event != "PAYMENT" {
		setImportIssue(row, "INVALID", "EVENT_TYPE_MISMATCH", "PAYMENTS imports only accept PAYMENT rows")
	}
	if importType == "REFUNDS" && event != "REFUND" {
		setImportIssue(row, "INVALID", "EVENT_TYPE_MISMATCH", "REFUNDS imports only accept REFUND rows")
	}
	requireImportString(row, "transaction_no", 64)
	requireImportTime(row, "occurred_at")
	optionalImportString(row, "source_row_no", 128)
	optionalImportString(row, "notes", 1000)
	switch event {
	case "ORDER_ITEM":
		requireImportEnum(row, "item_type", "SERVICE", "PACKAGE")
		requireImportString(row, "item_code", 64)
		requireImportString(row, "item_name", 200)
		quantity, quantityOK := requireImportQuantity(row, "quantity", true)
		unit, unitOK := requireImportMoney(row, "unit_price_cny", false)
		discount, discountOK := requireImportMoney(row, "discount_cny", false)
		amount, amountOK := requireImportMoney(row, "amount_cny", false)
		if quantityOK && unitOK && discountOK && amountOK {
			expected, ok := multiplyMoneyByQuantity(unit, quantity)
			if !ok || discount > expected || amount != expected-discount {
				setImportIssue(row, "INVALID", "ORDER_ITEM_TOTAL_INVALID", "amount_cny must equal unit_price_cny * quantity - discount_cny")
			}
		}
	case "PAYMENT":
		requireImportMoney(row, "amount_cny", true)
		requireImportEnum(row, "payment_method", "CASH", "BANK_CARD", "BANK_TRANSFER")
		requireImportEnum(row, "status", "CONFIRMED")
	case "REFUND":
		requireImportString(row, "original_transaction_no", 128)
		requireImportMoney(row, "amount_cny", true)
		requireImportEnum(row, "status", "CONFIRMED")
	}
}

func validateTreatmentImportRow(row *importValidatedRow) {
	requireImportString(row, "record_no", 64)
	requireImportString(row, "customer_no", 64)
	requireImportString(row, "item_code", 64)
	if value, ok := importValue(row.data, "practitioner_employee_no"); !ok || importText(value) == "" {
		setImportIssue(row, "INVALID", "REQUIRED_FIELD", "practitioner_employee_no is required")
	} else if id, ok := importPositiveInt64(row.data, "practitioner_employee_no"); !ok || id <= 0 {
		setImportIssue(row, "UNSUPPORTED", "EXTERNAL_EMPLOYEE_ID_REQUIRED", "practitioner_employee_no must contain the positive platform user ID")
	}
	start, startOK := requireImportTime(row, "started_at")
	end, endOK := optionalImportTime(row, "ended_at")
	if startOK && endOK && end.Before(start) {
		setImportIssue(row, "INVALID", "TIME_RANGE_INVALID", "ended_at cannot be earlier than started_at")
	}
	optionalImportString(row, "appointment_no", 64)
	optionalImportString(row, "order_no", 64)
	optionalImportString(row, "treatment_site", 200)
	optionalImportString(row, "procedure_notes", 10000)
	optionalImportString(row, "outcome_notes", 10000)
	if value := importString(row.data, "parameters_json"); value != "" && !json.Valid([]byte(value)) {
		setImportIssue(row, "INVALID", "JSON_INVALID", "parameters_json must be a JSON object")
	}
	status := requireImportEnum(row, "status", "DRAFT", "SIGNED", "AMENDED")
	if status != "DRAFT" {
		setImportIssue(row, "UNSUPPORTED", "SIGNED_EVIDENCE_INCOMPLETE", "only DRAFT treatment records can be imported; signed/amended rows lack the complete original signer evidence")
	}
	for _, field := range []string{"consent_file_id", "before_photo_file_ids", "after_photo_file_ids", "signed_content_hash", "signature_digest", "signed_at"} {
		if importString(row.data, field) != "" {
			setImportIssue(row, "UNSUPPORTED", "FILE_EVIDENCE_INCOMPLETE", "treatment evidence files cannot be imported without their platform SHA-256 metadata")
		}
	}
}

func validateFollowUpImportRow(row *importValidatedRow) {
	requireImportString(row, "follow_up_no", 64)
	requireImportString(row, "customer_no", 64)
	optionalImportString(row, "treatment_record_no", 64)
	requireImportString(row, "follow_up_type", 40)
	requireImportEnum(row, "channel", "PHONE", "WECHAT", "SMS", "IN_PERSON", "OTHER")
	requireImportTime(row, "due_at")
	if value, ok := importValue(row.data, "assignee_employee_no"); !ok || importText(value) == "" {
		setImportIssue(row, "INVALID", "REQUIRED_FIELD", "assignee_employee_no is required")
	} else if id, ok := importPositiveInt64(row.data, "assignee_employee_no"); !ok || id <= 0 {
		setImportIssue(row, "UNSUPPORTED", "EXTERNAL_EMPLOYEE_ID_REQUIRED", "assignee_employee_no must contain the positive platform user ID")
	}
	status := requireImportEnum(row, "status", "PENDING", "COMPLETED", "CANCELLED")
	optionalImportString(row, "outcome", 2000)
	optionalImportString(row, "notes", 2000)
	completed, completedOK := optionalImportTime(row, "completed_at")
	_ = completed
	if status == "COMPLETED" && (!completedOK || importString(row.data, "outcome") == "") {
		setImportIssue(row, "INVALID", "COMPLETION_EVIDENCE_REQUIRED", "completed follow-up requires outcome and completed_at")
	}
	if status != "COMPLETED" && completedOK {
		setImportIssue(row, "INVALID", "COMPLETION_TIME_INVALID", "completed_at is only allowed for COMPLETED follow-ups")
	}
}

func validateImportBatch(importType string, rows []importValidatedRow) {
	keyFields := map[string][]string{
		"CUSTOMERS":         {"customer_no"},
		"CATALOG":           {"item_code"},
		"CUSTOMER_PACKAGES": {"batch_no", "source_row_no"},
		"ENTITLEMENTS":      {"batch_no", "source_row_no"},
		"OPENING_BALANCES":  {"batch_no", "source_row_no"},
		"TREATMENTS":        {"record_no"},
		"FOLLOWUPS":         {"follow_up_no"},
	}
	if fields := keyFields[importType]; len(fields) > 0 {
		seen := make(map[string]int)
		for index := range rows {
			if rows[index].issue != nil {
				continue
			}
			parts := make([]string, len(fields))
			for fieldIndex, field := range fields {
				parts[fieldIndex] = importString(rows[index].data, field)
			}
			key := strings.Join(parts, "\x00")
			if previous, exists := seen[key]; exists {
				setImportIssue(&rows[index], "INVALID", "DUPLICATE_BUSINESS_KEY", "business key is duplicated within the import")
				setImportIssue(&rows[previous], "INVALID", "DUPLICATE_BUSINESS_KEY", "business key is duplicated within the import")
			} else {
				seen[key] = index
			}
		}
	}
	if importType == "CUSTOMERS" {
		for _, field := range []string{"mobile", "identity_number", "mpi_patient_id"} {
			seen := make(map[string]int)
			for index := range rows {
				if rows[index].issue != nil {
					continue
				}
				value := importString(rows[index].data, field)
				if value == "" {
					continue
				}
				if previous, exists := seen[value]; exists {
					setImportIssue(&rows[index], "INVALID", "DUPLICATE_CUSTOMER_IDENTITY", field+" is duplicated within the import")
					setImportIssue(&rows[previous], "INVALID", "DUPLICATE_CUSTOMER_IDENTITY", field+" is duplicated within the import")
				} else {
					seen[value] = index
				}
			}
		}
	}
	switch importType {
	case "PACKAGES":
		validatePackageBatch(rows)
	case "APPOINTMENTS":
		validateAppointmentBatch(rows)
	case "ORDERS", "PAYMENTS", "REFUNDS":
		validateFinanceBatch(importType, rows)
	}
}
