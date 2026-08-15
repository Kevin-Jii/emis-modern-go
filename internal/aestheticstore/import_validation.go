package aestheticstore

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"emis-unified-go/internal/aesthetic"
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

func validatePackageBatch(rows []importValidatedRow) {
	type packageHeader struct{ name, description, price, validDays, status string }
	headers := make(map[string]packageHeader)
	items := make(map[string]int)
	for index := range rows {
		if rows[index].issue != nil {
			continue
		}
		code := importString(rows[index].data, "package_code")
		header := packageHeader{
			name: importString(rows[index].data, "package_name"), description: importString(rows[index].data, "description"),
			price: fixed2Text(rows[index].data, "package_price_cny"), validDays: importString(rows[index].data, "valid_days"), status: defaultImportString(rows[index].data, "status", "ACTIVE"),
		}
		if existing, ok := headers[code]; ok && existing != header {
			setImportIssue(&rows[index], "INVALID", "PACKAGE_HEADER_MISMATCH", "rows for the same package_code must have identical package fields")
		} else {
			headers[code] = header
		}
		key := code + "\x00" + importString(rows[index].data, "item_code")
		if previous, exists := items[key]; exists {
			setImportIssue(&rows[index], "INVALID", "DUPLICATE_PACKAGE_ITEM", "package_code and item_code must be unique")
			setImportIssue(&rows[previous], "INVALID", "DUPLICATE_PACKAGE_ITEM", "package_code and item_code must be unique")
		} else {
			items[key] = index
		}
	}
}

func validateAppointmentBatch(rows []importValidatedRow) {
	type group struct {
		indexes []int
		fields  string
		types   map[string]bool
		codes   map[string]bool
	}
	groups := make(map[string]*group)
	for index := range rows {
		if rows[index].issue != nil {
			continue
		}
		key := importString(rows[index].data, "appointment_no")
		fingerprint := strings.Join([]string{
			importString(rows[index].data, "customer_no"), importString(rows[index].data, "appointment_type"),
			importString(rows[index].data, "start_at"), importString(rows[index].data, "end_at"),
			importString(rows[index].data, "consultant_employee_no"), importString(rows[index].data, "department_code"),
			importString(rows[index].data, "notes"), importString(rows[index].data, "status"),
		}, "\x00")
		value := groups[key]
		if value == nil {
			value = &group{fields: fingerprint, types: make(map[string]bool), codes: make(map[string]bool)}
			groups[key] = value
		}
		value.indexes = append(value.indexes, index)
		if value.fields != fingerprint {
			for _, affected := range value.indexes {
				setImportIssue(&rows[affected], "INVALID", "APPOINTMENT_HEADER_MISMATCH", "rows for the same appointment_no must have identical appointment fields")
			}
		}
		resourceType := importString(rows[index].data, "resource_type")
		resourceCode := importString(rows[index].data, "resource_code")
		if value.codes[resourceCode] {
			setImportIssue(&rows[index], "INVALID", "DUPLICATE_APPOINTMENT_RESOURCE", "resource_code is duplicated for the appointment")
		}
		value.codes[resourceCode] = true
		value.types[resourceType] = true
	}
	for _, value := range groups {
		for _, resourceType := range []string{"STAFF", "ROOM", "EQUIPMENT"} {
			if !value.types[resourceType] {
				for _, index := range value.indexes {
					setImportIssue(&rows[index], "INVALID", "APPOINTMENT_RESOURCE_SET_INCOMPLETE", "each appointment requires STAFF, ROOM and EQUIPMENT resources")
				}
			}
		}
	}
}

func validateFinanceBatch(importType string, rows []importValidatedRow) {
	transactions := make(map[string]int)
	type paymentFact struct {
		order  string
		amount int64
	}
	payments := make(map[string]paymentFact)
	refunded := make(map[string]int64)
	type orderFacts struct {
		indexes []int
		items   int
		total   int64
		paid    int64
		refund  int64
	}
	orders := make(map[string]*orderFacts)
	for index := range rows {
		if rows[index].issue != nil {
			continue
		}
		transaction := importString(rows[index].data, "transaction_no")
		if previous, exists := transactions[transaction]; exists {
			setImportIssue(&rows[index], "INVALID", "DUPLICATE_TRANSACTION", "transaction_no must be unique within the import")
			setImportIssue(&rows[previous], "INVALID", "DUPLICATE_TRANSACTION", "transaction_no must be unique within the import")
		} else {
			transactions[transaction] = index
		}
		orderNo := importString(rows[index].data, "order_no")
		facts := orders[orderNo]
		if facts == nil {
			facts = &orderFacts{}
			orders[orderNo] = facts
		}
		facts.indexes = append(facts.indexes, index)
		event := importString(rows[index].data, "event_type")
		amount, _ := importMoneyMinor(rows[index].data, "amount_cny")
		switch event {
		case "ORDER_ITEM":
			facts.items++
			facts.total += amount
		case "PAYMENT":
			facts.paid += amount
			payments[transaction] = paymentFact{order: orderNo, amount: amount}
		case "REFUND":
			facts.refund += amount
			refunded[importString(rows[index].data, "original_transaction_no")] += amount
		}
	}
	if importType == "ORDERS" {
		for _, facts := range orders {
			if facts.items == 0 {
				for _, index := range facts.indexes {
					setImportIssue(&rows[index], "INVALID", "ORDER_ITEMS_REQUIRED", "ORDERS imports require at least one ORDER_ITEM row per order")
				}
			}
			if facts.paid > facts.total || facts.refund > facts.paid {
				for _, index := range facts.indexes {
					setImportIssue(&rows[index], "INVALID", "ORDER_BALANCE_INVALID", "payments cannot exceed order total and refunds cannot exceed payments")
				}
			}
		}
	}
	for original, amount := range refunded {
		if payment, exists := payments[original]; exists && amount > payment.amount {
			for index := range rows {
				if importString(rows[index].data, "original_transaction_no") == original {
					setImportIssue(&rows[index], "INVALID", "REFUND_EXCEEDS_PAYMENT", "refund total exceeds the referenced payment")
				}
			}
		}
	}
}

func setImportIssue(row *importValidatedRow, status, code, message string) {
	if row.issue == nil {
		row.issue = &importRowIssue{status: status, code: code, message: message}
	}
}

func importValue(data map[string]any, key string) (any, bool) {
	value, ok := data[key]
	if ok {
		return value, true
	}
	parts := strings.Split(key, "_")
	for index := 1; index < len(parts); index++ {
		if parts[index] != "" {
			parts[index] = strings.ToUpper(parts[index][:1]) + parts[index][1:]
		}
	}
	value, ok = data[strings.Join(parts, "")]
	return value, ok
}

func importText(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(typed)
	case json.Number:
		return typed.String()
	case float64:
		if math.IsNaN(typed) || math.IsInf(typed, 0) {
			return ""
		}
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(typed), 'f', -1, 32)
	case int:
		return strconv.Itoa(typed)
	case int64:
		return strconv.FormatInt(typed, 10)
	case int32:
		return strconv.FormatInt(int64(typed), 10)
	case uint64:
		return strconv.FormatUint(typed, 10)
	case uint:
		return strconv.FormatUint(uint64(typed), 10)
	default:
		return strings.TrimSpace(fmt.Sprint(value))
	}
}

func importString(data map[string]any, key string) string {
	value, _ := importValue(data, key)
	return importText(value)
}

func defaultImportString(data map[string]any, key, fallback string) string {
	value := importString(data, key)
	if value == "" {
		return fallback
	}
	return value
}

func requireImportString(row *importValidatedRow, key string, maxLength int) string {
	value := importString(row.data, key)
	if value == "" {
		setImportIssue(row, "INVALID", "REQUIRED_FIELD", key+" is required")
	} else if len([]rune(value)) > maxLength {
		setImportIssue(row, "INVALID", "FIELD_TOO_LONG", fmt.Sprintf("%s exceeds %d characters", key, maxLength))
	}
	return value
}

func optionalImportString(row *importValidatedRow, key string, maxLength int) string {
	value := importString(row.data, key)
	if len([]rune(value)) > maxLength {
		setImportIssue(row, "INVALID", "FIELD_TOO_LONG", fmt.Sprintf("%s exceeds %d characters", key, maxLength))
	}
	return value
}

func requireImportEnum(row *importValidatedRow, key string, allowed ...string) string {
	value := importString(row.data, key)
	if value == "" {
		setImportIssue(row, "INVALID", "REQUIRED_FIELD", key+" is required")
		return value
	}
	for _, candidate := range allowed {
		if value == candidate {
			return value
		}
	}
	setImportIssue(row, "INVALID", "ENUM_INVALID", fmt.Sprintf("%s must be one of %s", key, strings.Join(allowed, ", ")))
	return value
}

func optionalImportEnum(row *importValidatedRow, key string, allowed ...string) string {
	value := importString(row.data, key)
	if value == "" {
		return value
	}
	for _, candidate := range allowed {
		if value == candidate {
			return value
		}
	}
	setImportIssue(row, "INVALID", "ENUM_INVALID", fmt.Sprintf("%s must be one of %s", key, strings.Join(allowed, ", ")))
	return value
}

func parseImportTime(value any, dateOnly bool) (time.Time, bool) {
	if typed, ok := value.(time.Time); ok {
		return typed, !typed.IsZero()
	}
	text := importText(value)
	if text == "" {
		return time.Time{}, false
	}
	location, err := time.LoadLocation(importTimezone)
	if err != nil {
		return time.Time{}, false
	}
	formats := []string{time.RFC3339Nano, "2006-01-02 15:04:05", "2006-01-02 15:04", time.DateOnly}
	if dateOnly {
		formats = []string{time.DateOnly, time.RFC3339Nano}
	}
	for _, format := range formats {
		var parsed time.Time
		if strings.Contains(format, "Z07") {
			parsed, err = time.Parse(format, text)
		} else {
			parsed, err = time.ParseInLocation(format, text, location)
		}
		if err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

func requireImportTime(row *importValidatedRow, key string) (time.Time, bool) {
	value, exists := importValue(row.data, key)
	parsed, ok := parseImportTime(value, false)
	if !exists || !ok {
		setImportIssue(row, "INVALID", "DATETIME_INVALID", key+" must be a valid Asia/Shanghai date-time or RFC3339 timestamp")
	}
	return parsed, ok
}

func optionalImportTime(row *importValidatedRow, key string) (time.Time, bool) {
	value, exists := importValue(row.data, key)
	if !exists || importText(value) == "" {
		return time.Time{}, false
	}
	parsed, ok := parseImportTime(value, false)
	if !ok {
		setImportIssue(row, "INVALID", "DATETIME_INVALID", key+" must be a valid Asia/Shanghai date-time or RFC3339 timestamp")
	}
	return parsed, ok
}

func requireImportDate(row *importValidatedRow, key string) (time.Time, bool) {
	value, exists := importValue(row.data, key)
	parsed, ok := parseImportTime(value, true)
	if !exists || !ok {
		setImportIssue(row, "INVALID", "DATE_INVALID", key+" must be a valid date")
	}
	return parsed, ok
}

func optionalImportDate(row *importValidatedRow, key string) (time.Time, bool) {
	value, exists := importValue(row.data, key)
	if !exists || importText(value) == "" {
		return time.Time{}, false
	}
	parsed, ok := parseImportTime(value, true)
	if !ok {
		setImportIssue(row, "INVALID", "DATE_INVALID", key+" must be a valid date")
	}
	return parsed, ok
}

func importInt64(data map[string]any, key string) (int64, bool) {
	value, exists := importValue(data, key)
	if !exists {
		return 0, false
	}
	text := importText(value)
	parsed, err := strconv.ParseInt(text, 10, 64)
	return parsed, err == nil
}

func importPositiveInt64(data map[string]any, key string) (int64, bool) {
	value, ok := importInt64(data, key)
	return value, ok && value > 0
}

func normalizeFixed2(value any) (string, int64, bool) {
	text := importText(value)
	if text == "" || strings.HasPrefix(text, "-") {
		return "", 0, false
	}
	parts := strings.Split(text, ".")
	if len(parts) > 2 || parts[0] == "" {
		return "", 0, false
	}
	fraction := "00"
	if len(parts) == 2 {
		if len(parts[1]) > 2 {
			return "", 0, false
		}
		fraction = parts[1] + strings.Repeat("0", 2-len(parts[1]))
	}
	canonical := parts[0] + "." + fraction
	minor, err := aesthetic.ParseMoney(aesthetic.Money(canonical))
	if err != nil {
		return "", 0, false
	}
	return canonical, minor, true
}

func requireImportMoney(row *importValidatedRow, key string, positive bool) (int64, bool) {
	value, exists := importValue(row.data, key)
	_, minor, ok := normalizeFixed2(value)
	if !exists || !ok || (positive && minor <= 0) {
		constraint := "a non-negative CNY amount with at most two decimals"
		if positive {
			constraint = "a positive CNY amount with at most two decimals"
		}
		setImportIssue(row, "INVALID", "MONEY_INVALID", key+" must be "+constraint)
		return 0, false
	}
	return minor, true
}

func importMoneyMinor(data map[string]any, key string) (int64, bool) {
	value, exists := importValue(data, key)
	_, minor, ok := normalizeFixed2(value)
	return minor, exists && ok
}

func fixed2Text(data map[string]any, key string) string {
	value, _ := importValue(data, key)
	canonical, _, _ := normalizeFixed2(value)
	return canonical
}

func requireImportQuantity(row *importValidatedRow, key string, positive bool) (int64, bool) {
	value, exists := importValue(row.data, key)
	canonical, hundredths, ok := normalizeFixed2(value)
	if !exists || !ok || (positive && hundredths <= 0) || len(strings.Split(canonical, ".")[0]) > 10 {
		setImportIssue(row, "INVALID", "QUANTITY_INVALID", key+" must be a positive decimal with at most two decimals")
		return 0, false
	}
	return hundredths, true
}

func multiplyMoneyByQuantity(moneyMinor, quantityHundredths int64) (int64, bool) {
	if moneyMinor < 0 || quantityHundredths < 0 || moneyMinor > math.MaxInt64/maxInt64(quantityHundredths, 1) {
		return 0, false
	}
	product := moneyMinor * quantityHundredths
	if product%100 != 0 {
		return 0, false
	}
	return product / 100, true
}

func maxInt64(left, right int64) int64 {
	if left > right {
		return left
	}
	return right
}
