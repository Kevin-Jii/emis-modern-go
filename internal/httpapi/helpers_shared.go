package httpapi

import (
	"fmt"
	"net/http"
	"strconv"

	"errors"
)

func equipmentPageQuery(r *http.Request, defaultSize int) (int, int, error) {
	pageNum, err := positiveIntWithDefault(r.URL.Query().Get("pageNum"), 1)
	if err != nil {
		return 0, 0, fmt.Errorf("pageNum 无效")
	}
	pageSize, err := positiveIntWithDefault(r.URL.Query().Get("pageSize"), defaultSize)
	if err != nil {
		return 0, 0, fmt.Errorf("pageSize 无效")
	}
	return pageNum, pageSize, nil
}
func requiredVersion(r *http.Request) (int64, error) {
	return positivePathID(r.URL.Query().Get("version"))
}
func positivePathID(raw string) (int64, error) {
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value <= 0 {
		return 0, errors.New("invalid positive ID")
	}
	return value, nil
}
