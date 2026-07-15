// Package dictionary implements project-scoped business reference data.
package dictionary

import (
	"context"
	"errors"
	"regexp"
	"sort"
	"strings"
)

const maxTypeCodes = 100

var (
	typeCodePattern = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,100}$`)
	// ErrInvalidTypeCodes indicates a missing, malformed, or oversized type-code query.
	ErrInvalidTypeCodes = errors.New("字典类型编码无效")
)

// Item is a project dictionary option. Its JSON names preserve the business
// fields consumed by the Vue 2 controls while ownership fields remain private.
type Item struct {
	ID         int64  `json:"id"`
	ProjectID  int64  `json:"projectId"`
	TypeCode   string `json:"typecode"`
	InfoCode   string `json:"infocode"`
	Info       string `json:"info"`
	Remark     string `json:"remark"`
	ParentCode string `json:"parentcode"`
	OrderNum   int    `json:"orderNum"`
	Status     string `json:"status"`
	Version    int64  `json:"version"`
}

// Result groups items by requested type code so one request can populate
// several form controls without losing explicit empty groups.
type Result struct {
	TypeCodes   []string          `json:"typeCodes"`
	ItemsByType map[string][]Item `json:"itemsByType"`
}

// Repository is the persistence contract required by Service. Implementations
// must enforce project isolation in the database query.
type Repository interface {
	ListDictionaryItems(ctx context.Context, projectID int64, typeCodes []string) ([]Item, error)
}

// Service validates dictionary queries and groups repository rows. Reads have
// no transaction or external-system side effects.
type Service struct {
	repository Repository
}

// NewService creates a project dictionary service using the supplied MySQL
// repository implementation.
func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

// List validates the project and requested types, queries the repository, and
// returns every requested code even when no active item exists for that code.
func (s *Service) List(ctx context.Context, projectID int64, rawTypeCodes string) (Result, error) {
	if projectID <= 0 || s == nil || s.repository == nil {
		return Result{}, ErrInvalidTypeCodes
	}
	typeCodes, err := NormalizeTypeCodes(rawTypeCodes)
	if err != nil {
		return Result{}, err
	}
	items, err := s.repository.ListDictionaryItems(ctx, projectID, typeCodes)
	if err != nil {
		return Result{}, err
	}
	result := Result{
		TypeCodes:   typeCodes,
		ItemsByType: make(map[string][]Item, len(typeCodes)),
	}
	for _, typeCode := range typeCodes {
		result.ItemsByType[typeCode] = []Item{}
	}
	for _, item := range items {
		if _, requested := result.ItemsByType[item.TypeCode]; requested {
			result.ItemsByType[item.TypeCode] = append(result.ItemsByType[item.TypeCode], item)
		}
	}
	return result, nil
}

// NormalizeTypeCodes accepts a comma-separated query, removes duplicates, and
// sorts the result to make repository queries and cache keys deterministic.
func NormalizeTypeCodes(raw string) ([]string, error) {
	seen := make(map[string]struct{})
	for part := range strings.SplitSeq(raw, ",") {
		code := strings.TrimSpace(part)
		if code == "" {
			continue
		}
		if !typeCodePattern.MatchString(code) {
			return nil, ErrInvalidTypeCodes
		}
		seen[code] = struct{}{}
		if len(seen) > maxTypeCodes {
			return nil, ErrInvalidTypeCodes
		}
	}
	if len(seen) == 0 {
		return nil, ErrInvalidTypeCodes
	}
	typeCodes := make([]string, 0, len(seen))
	for code := range seen {
		typeCodes = append(typeCodes, code)
	}
	sort.Strings(typeCodes)
	return typeCodes, nil
}
