package aestheticstore

import (
	"strings"
)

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
