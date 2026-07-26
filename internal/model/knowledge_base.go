package model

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
	ID              int64                     `json:"nodeId"`
	ProjectID       int64                     `json:"projectId"`
	KnowledgeBaseID int64                     `json:"knowledgeBaseId"`
	ParentID        int64                     `json:"parentId"`
	Identifier      string                    `json:"identifier,omitempty"`
	Code            string                    `json:"code"`
	Name            string                    `json:"name"`
	BusinessDomain  string                    `json:"businessDomain,omitempty"`
	MaxLength       int                       `json:"maxLength"`
	ValueType       string                    `json:"valueType"`
	DictionaryType  string                    `json:"dictionaryType,omitempty"`
	OrderNum        int                       `json:"orderNum"`
	Status          string                    `json:"status"`
	Version         int64                     `json:"version"`
	OptionCount     int                       `json:"optionCount"`
	Options         []KnowledgeBaseNodeOption `json:"options,omitempty"`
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
	Code       string
	Name       string
	PinyinCode string
	WubiCode   string
	Comment    string
	OrderNum   int
	Status     string
	Version    int64
}

type KnowledgeDictionaryQuery struct {
	Keyword  string
	Status   string
	Page     int
	PageSize int
}

type KnowledgeDictionaryPage struct {
	Entries       []KnowledgeDictionaryEntry
	Page          int
	PageSize      int
	Total         int64
	ActiveCount   int64
	InactiveCount int64
}

type KnowledgeBaseNodeMutation struct {
	ParentID        int64
	Identifier      string
	Code            string
	Name            string
	BusinessDomain  string
	MaxLength       int
	ValueType       string
	DictionaryType  string
	OrderNum        int
	Status          string
	Version         int64
	OptionsProvided bool
	Options         []KnowledgeBaseNodeOption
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
	KnowledgeBaseID int64
	NodeID          int64
	NodeCount       int
	OptionCount     int
}
