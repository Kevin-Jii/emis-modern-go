// Package dictionary（字典）提供项目字典编码校验、批量查询和按类型聚合能力。
//
// 文件名称：service.go
// 功能说明：实现服务相关的核心逻辑与边界处理。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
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
	// ErrInvalidTypeCodes 定义相关使用的固定值或共享状态。
	ErrInvalidTypeCodes = errors.New("字典类型编码无效")
)

// Item 定义相关使用的数据结构。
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

// Result 定义相关使用的数据结构。
type Result struct {
	TypeCodes   []string          `json:"typeCodes"`
	ItemsByType map[string][]Item `json:"itemsByType"`
}

// Repository 定义相关使用的接口契约。
type Repository interface {
	ListDictionaryItems(ctx context.Context, projectID int64, typeCodes []string) ([]Item, error)
}

// Service 定义服务使用的数据结构。
type Service struct {
	repository Repository
}

// NewService 创建服务，并保持调用方约定的输入、输出和错误边界。
func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

// List 规范化请求的字典类型编码，查询项目字典项，并保证每个请求类型都在结果中拥有独立列表。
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

// NormalizeTypeCodes 归一化编码，并保持调用方约定的输入、输出和错误边界。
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
