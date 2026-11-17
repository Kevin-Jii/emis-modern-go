// Package model（业务模块）提供的能力包括：业务数据模型、请求对象与响应对象定义。
//
// 文件名称：knowledge_base.go
// 功能说明：定义知识库相关的领域模型、输入结构和输出结构。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package model

import "encoding/json"

type KnowledgeBase struct {
	ID          int64  `json:"knowledgeBaseId"`
	ProjectID   int64  `json:"projectId"`
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
	OrderNum    int    `json:"orderNum"`
	Status      string `json:"status"`
	Version     int64  `json:"version"`
}

type KnowledgeBaseNode struct {
	ID               int64                     `json:"nodeId"`
	ProjectID        int64                     `json:"projectId"`
	KnowledgeBaseID  int64                     `json:"knowledgeBaseId"`
	ParentID         int64                     `json:"parentId"`
	Identifier       string                    `json:"identifier,omitempty"`
	Code             string                    `json:"code"`
	Name             string                    `json:"name"`
	BusinessDomain   string                    `json:"businessDomain,omitempty"`
	MaxLength        int                       `json:"maxLength"`
	ValueType        string                    `json:"valueType"`
	DictionaryType   string                    `json:"dictionaryType,omitempty"`
	OrderNum         int                       `json:"orderNum"`
	Status           string                    `json:"status"`
	Version          int64                     `json:"version"`
	OptionCount      int                       `json:"optionCount"`
	OptionsTruncated bool                      `json:"optionsTruncated,omitempty"`
	Options          []KnowledgeBaseNodeOption `json:"options,omitempty"`
}

type KnowledgeBaseNodeOption struct {
	ID         int64  `json:"optionId"`
	Text       string `json:"text"`
	Value      string `json:"value"`
	PinyinCode string `json:"pinyinCode,omitempty"`
	WubiCode   string `json:"wubiCode,omitempty"`
	Comment    string `json:"comment,omitempty"`
	OrderNum   int    `json:"orderNum"`
	Status     string `json:"status"`
	Version    int64  `json:"version,omitempty"`
}

type KnowledgeDictionaryEntry struct {
	ID              int64  `json:"entryId"`
	ProjectID       int64  `json:"projectId"`
	KnowledgeBaseID int64  `json:"knowledgeBaseId"`
	NodeID          int64  `json:"nodeId"`
	Code            string `json:"code"`
	Name            string `json:"name"`
	PinyinCode      string `json:"pinyinCode,omitempty"`
	WubiCode        string `json:"wubiCode,omitempty"`
	Comment         string `json:"comment,omitempty"`
	OrderNum        int    `json:"orderNum"`
	Status          string `json:"status"`
	Version         int64  `json:"version"`
}

type KnowledgeDictionaryMutation struct {
	Code       string `json:"code"`
	Name       string `json:"name"`
	PinyinCode string `json:"pinyinCode"`
	WubiCode   string `json:"wubiCode"`
	Comment    string `json:"comment"`
	OrderNum   int    `json:"orderNum"`
	Status     string `json:"status"`
	Version    int64  `json:"version"`
}

type KnowledgeDictionaryQuery struct {
	Keyword  string `json:"keyword,omitempty"`
	Status   string `json:"status,omitempty"`
	Page     int    `json:"page,omitempty"`
	PageSize int    `json:"pageSize,omitempty"`
}

type KnowledgeDictionaryPage struct {
	Entries       []KnowledgeDictionaryEntry `json:"entries"`
	Page          int                        `json:"page"`
	PageSize      int                        `json:"pageSize"`
	Total         int64                      `json:"total"`
	ActiveCount   int64                      `json:"activeCount"`
	InactiveCount int64                      `json:"inactiveCount"`
	TotalPages    int                        `json:"totalPages,omitempty"`
}

type KnowledgeBaseNodeMutation struct {
	ParentID        int64                     `json:"parentId"`
	Identifier      string                    `json:"identifier"`
	Code            string                    `json:"code"`
	Name            string                    `json:"name"`
	BusinessDomain  string                    `json:"businessDomain"`
	MaxLength       int                       `json:"maxLength"`
	ValueType       string                    `json:"valueType"`
	DictionaryType  string                    `json:"dictionaryType"`
	OrderNum        int                       `json:"orderNum"`
	Status          string                    `json:"status"`
	Version         int64                     `json:"version"`
	OptionsProvided bool                      `json:"optionsProvided"`
	Options         []KnowledgeBaseNodeOption `json:"options,omitempty"`
}

// UnmarshalJSON 解码节点变更请求，并在请求包含 options 字段时标记 OptionsProvided。
func (input *KnowledgeBaseNodeMutation) UnmarshalJSON(data []byte) error {
	type mutationAlias KnowledgeBaseNodeMutation
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	var alias mutationAlias
	if err := json.Unmarshal(data, &alias); err != nil {
		return err
	}
	*input = KnowledgeBaseNodeMutation(alias)
	if _, ok := raw["options"]; ok {
		input.OptionsProvided = true
	}
	return nil
}

type KnowledgeBaseImportNode struct {
	ParentCode string
	Node       KnowledgeBaseNodeMutation
}

type KnowledgeBaseImportPackage struct {
	Library KnowledgeBase
	Nodes   []KnowledgeBaseImportNode
}

type KnowledgeBaseImportResult struct {
	KnowledgeBaseID int64 `json:"knowledgeBaseId"`
	NodeID          int64 `json:"nodeId"`
	NodeCount       int   `json:"nodeCount"`
	OptionCount     int   `json:"optionCount"`
}
