package aestheticstore

import (
	"emis-unified-go/internal/aesthetic"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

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
	return validateImportEnum(row, key, true, allowed)
}

func optionalImportEnum(row *importValidatedRow, key string, allowed ...string) string {
	return validateImportEnum(row, key, false, allowed)
}

func validateImportEnum(row *importValidatedRow, key string, required bool, allowed []string) string {
	value := importString(row.data, key)
	if value == "" {
		if required {
			setImportIssue(row, "INVALID", "REQUIRED_FIELD", key+" is required")
		}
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
