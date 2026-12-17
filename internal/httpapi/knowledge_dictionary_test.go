// Package httpapi（HTTP 接口层）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：knowledge_dictionary_test.go
// 功能说明：验证手术字典和疾病字典 JSON 接口的权限、校验、分页和导入导出行为。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-11-16 23:59:14 +0800
package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/identity"
	"emis-unified-go/internal/knowledgebaseexcel"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/store"
)

type dictionaryTestVerifier struct {
	user model.User
	err  error
}

func (v dictionaryTestVerifier) Verify(context.Context, string) (identity.Principal, error) {
	return model.PrincipalFromUser(v.user), v.err
}

type dictionaryAPIStub struct {
	nextID    int64
	libraries map[dictionaryKey]dictionaryLibrary
	lastQuery model.KnowledgeDictionaryQuery
}

type dictionaryKey struct {
	ProjectID int64
	BaseCode  string
	NodeCode  string
}

type dictionaryLibrary struct {
	Library model.KnowledgeBase
	Node    model.KnowledgeBaseNode
	Entries []model.KnowledgeDictionaryEntry
}

func newDictionaryAPIStub() *dictionaryAPIStub {
	stub := &dictionaryAPIStub{nextID: 100, libraries: map[dictionaryKey]dictionaryLibrary{}}
	stub.seed(12, "SURGERY_DICTIONARY", "SURGERY_DICTIONARY_ITEMS", 21, 31, []model.KnowledgeDictionaryEntry{
		{ID: 1, ProjectID: 12, KnowledgeBaseID: 21, NodeID: 31, Code: "47.01", Name: "阑尾切除术", PinyinCode: "LWQCS", Status: "0", Version: 1, OrderNum: 1},
		{ID: 2, ProjectID: 12, KnowledgeBaseID: 21, NodeID: 31, Code: "54.21", Name: "腹腔镜检查", PinyinCode: "FQJJC", Status: "1", Version: 1, OrderNum: 2},
		{ID: 3, ProjectID: 12, KnowledgeBaseID: 21, NodeID: 31, Code: "38.86Z", Name: "脐部动脉的结扎", Status: "0", Version: 2, OrderNum: 3},
	})
	stub.seed(12, "DISEASE_DICTIONARY", "DISEASE_DICTIONARY_ITEMS", 22, 32, []model.KnowledgeDictionaryEntry{
		{ID: 11, ProjectID: 12, KnowledgeBaseID: 22, NodeID: 32, Code: "A00.001", Name: "霍乱", PinyinCode: "HL", Status: "0", Version: 1, OrderNum: 1},
		{ID: 12, ProjectID: 12, KnowledgeBaseID: 22, NodeID: 32, Code: "S86.902", Name: "小腿开放性外伤累及肌腱", Status: "1", Version: 1, OrderNum: 2},
	})
	return stub
}

func (stub *dictionaryAPIStub) seed(projectID int64, baseCode, nodeCode string, libraryID, nodeID int64, entries []model.KnowledgeDictionaryEntry) {
	stub.libraries[dictionaryKey{ProjectID: projectID, BaseCode: baseCode, NodeCode: nodeCode}] = dictionaryLibrary{
		Library: model.KnowledgeBase{ID: libraryID, ProjectID: projectID, Code: baseCode, Name: baseCode},
		Node:    model.KnowledgeBaseNode{ID: nodeID, ProjectID: projectID, KnowledgeBaseID: libraryID, Code: nodeCode, Name: nodeCode},
		Entries: append([]model.KnowledgeDictionaryEntry(nil), entries...),
	}
}

func (stub *dictionaryAPIStub) library(projectID int64, baseCode, nodeCode string) (dictionaryLibrary, error) {
	library, ok := stub.libraries[dictionaryKey{ProjectID: projectID, BaseCode: baseCode, NodeCode: nodeCode}]
	if !ok {
		return dictionaryLibrary{}, store.ErrNotFound
	}
	return library, nil
}

func (stub *dictionaryAPIStub) EnsureKnowledgeDictionary(_ context.Context, projectID int64, baseCode, nodeCode string) (model.KnowledgeBase, model.KnowledgeBaseNode, error) {
	if library, err := stub.library(projectID, baseCode, nodeCode); err == nil {
		return library.Library, library.Node, nil
	}
	libraryID := projectID*100 + 1
	nodeID := projectID*100 + 2
	stub.seed(projectID, baseCode, nodeCode, libraryID, nodeID, nil)
	return stub.ResolveKnowledgeDictionary(context.Background(), projectID, baseCode, nodeCode)
}

func (stub *dictionaryAPIStub) ResolveKnowledgeDictionary(_ context.Context, projectID int64, baseCode, nodeCode string) (model.KnowledgeBase, model.KnowledgeBaseNode, error) {
	library, err := stub.library(projectID, baseCode, nodeCode)
	if err != nil {
		return model.KnowledgeBase{}, model.KnowledgeBaseNode{}, err
	}
	return library.Library, library.Node, nil
}

func (stub *dictionaryAPIStub) ListKnowledgeDictionaryEntries(_ context.Context, projectID int64, baseCode, nodeCode string, query model.KnowledgeDictionaryQuery) (model.KnowledgeDictionaryPage, error) {
	library, err := stub.library(projectID, baseCode, nodeCode)
	if err != nil {
		return model.KnowledgeDictionaryPage{}, err
	}
	query = normalizeKnowledgeDictionaryQueryForTest(query)
	stub.lastQuery = query
	filtered := make([]model.KnowledgeDictionaryEntry, 0)
	var active, inactive int64
	for _, entry := range library.Entries {
		if entry.Status == "0" {
			active++
		} else if entry.Status == "1" {
			inactive++
		}
		if query.Status != "" && entry.Status != query.Status {
			continue
		}
		if query.Keyword != "" {
			haystack := strings.ToLower(entry.Code + " " + entry.Name + " " + entry.PinyinCode + " " + entry.WubiCode)
			if !strings.Contains(haystack, strings.ToLower(query.Keyword)) {
				continue
			}
		}
		filtered = append(filtered, entry)
	}
	total := int64(len(filtered))
	totalPages := knowledgeDictionaryTotalPages(total, query.PageSize)
	if query.Page > totalPages {
		query.Page = totalPages
	}
	start := (query.Page - 1) * query.PageSize
	if start > len(filtered) {
		start = len(filtered)
	}
	end := start + query.PageSize
	if end > len(filtered) {
		end = len(filtered)
	}
	return model.KnowledgeDictionaryPage{
		Entries: append([]model.KnowledgeDictionaryEntry(nil), filtered[start:end]...),
		Page:    query.Page, PageSize: query.PageSize, Total: total, ActiveCount: active, InactiveCount: inactive,
	}, nil
}

func (stub *dictionaryAPIStub) GetKnowledgeDictionaryEntry(_ context.Context, projectID int64, baseCode, nodeCode string, entryID int64) (model.KnowledgeDictionaryEntry, error) {
	library, err := stub.library(projectID, baseCode, nodeCode)
	if err != nil {
		return model.KnowledgeDictionaryEntry{}, err
	}
	for _, entry := range library.Entries {
		if entry.ID == entryID {
			return entry, nil
		}
	}
	return model.KnowledgeDictionaryEntry{}, store.ErrNotFound
}

func (stub *dictionaryAPIStub) CreateKnowledgeDictionaryEntry(_ context.Context, projectID int64, baseCode, nodeCode string, input model.KnowledgeDictionaryMutation) (model.KnowledgeDictionaryEntry, error) {
	if err := validateDictionaryMutationForTest(input, false); err != nil {
		return model.KnowledgeDictionaryEntry{}, err
	}
	library, err := stub.library(projectID, baseCode, nodeCode)
	if err != nil {
		return model.KnowledgeDictionaryEntry{}, err
	}
	stub.nextID++
	entry := model.KnowledgeDictionaryEntry{
		ID: stub.nextID, ProjectID: projectID, KnowledgeBaseID: library.Library.ID, NodeID: library.Node.ID,
		Code: input.Code, Name: input.Name, PinyinCode: input.PinyinCode, WubiCode: input.WubiCode,
		Comment: input.Comment, OrderNum: input.OrderNum, Status: input.Status, Version: 1,
	}
	if entry.Status == "" {
		entry.Status = "0"
	}
	library.Entries = append(library.Entries, entry)
	stub.libraries[dictionaryKey{ProjectID: projectID, BaseCode: baseCode, NodeCode: nodeCode}] = library
	return entry, nil
}

func (stub *dictionaryAPIStub) UpdateKnowledgeDictionaryEntry(_ context.Context, projectID int64, baseCode, nodeCode string, entryID int64, input model.KnowledgeDictionaryMutation) (model.KnowledgeDictionaryEntry, error) {
	if err := validateDictionaryMutationForTest(input, true); err != nil {
		return model.KnowledgeDictionaryEntry{}, err
	}
	library, err := stub.library(projectID, baseCode, nodeCode)
	if err != nil {
		return model.KnowledgeDictionaryEntry{}, err
	}
	for index, entry := range library.Entries {
		if entry.ID != entryID {
			continue
		}
		if entry.Version != input.Version {
			return model.KnowledgeDictionaryEntry{}, store.ErrConflict
		}
		entry.Code, entry.Name = input.Code, input.Name
		entry.PinyinCode, entry.WubiCode, entry.Comment = input.PinyinCode, input.WubiCode, input.Comment
		entry.OrderNum, entry.Status, entry.Version = input.OrderNum, input.Status, entry.Version+1
		library.Entries[index] = entry
		stub.libraries[dictionaryKey{ProjectID: projectID, BaseCode: baseCode, NodeCode: nodeCode}] = library
		return entry, nil
	}
	return model.KnowledgeDictionaryEntry{}, store.ErrNotFound
}

func (stub *dictionaryAPIStub) DeleteKnowledgeDictionaryEntry(_ context.Context, projectID int64, baseCode, nodeCode string, entryID int64) error {
	library, err := stub.library(projectID, baseCode, nodeCode)
	if err != nil {
		return err
	}
	for index, entry := range library.Entries {
		if entry.ID != entryID {
			continue
		}
		library.Entries = append(library.Entries[:index], library.Entries[index+1:]...)
		stub.libraries[dictionaryKey{ProjectID: projectID, BaseCode: baseCode, NodeCode: nodeCode}] = library
		return nil
	}
	return store.ErrNotFound
}

func (stub *dictionaryAPIStub) ImportKnowledgeBaseOptions(_ context.Context, projectID, knowledgeBaseID, nodeID, _ int64, _, _ string, options []model.KnowledgeBaseNodeOption) (model.KnowledgeBaseImportResult, error) {
	for key, library := range stub.libraries {
		if key.ProjectID != projectID || library.Library.ID != knowledgeBaseID || library.Node.ID != nodeID {
			continue
		}
		library.Entries = library.Entries[:0]
		for _, option := range options {
			stub.nextID++
			library.Entries = append(library.Entries, model.KnowledgeDictionaryEntry{
				ID: stub.nextID, ProjectID: projectID, KnowledgeBaseID: knowledgeBaseID, NodeID: nodeID,
				Code: option.Value, Name: option.Text, PinyinCode: option.PinyinCode, WubiCode: option.WubiCode,
				Comment: option.Comment, OrderNum: option.OrderNum, Status: option.Status, Version: 1,
			})
		}
		stub.libraries[key] = library
		return model.KnowledgeBaseImportResult{KnowledgeBaseID: knowledgeBaseID, NodeID: nodeID, OptionCount: len(options)}, nil
	}
	return model.KnowledgeBaseImportResult{}, store.ErrNotFound
}

func (stub *dictionaryAPIStub) ListKnowledgeBaseNodeOptions(_ context.Context, projectID, knowledgeBaseID, nodeID int64, _ bool, _ int) ([]model.KnowledgeBaseNodeOption, error) {
	for key, library := range stub.libraries {
		if key.ProjectID != projectID || library.Library.ID != knowledgeBaseID || library.Node.ID != nodeID {
			continue
		}
		options := make([]model.KnowledgeBaseNodeOption, 0, len(library.Entries))
		for _, entry := range library.Entries {
			options = append(options, model.KnowledgeBaseNodeOption{
				ID: entry.ID, Text: entry.Name, Value: entry.Code, PinyinCode: entry.PinyinCode,
				WubiCode: entry.WubiCode, Comment: entry.Comment, OrderNum: entry.OrderNum, Status: entry.Status, Version: entry.Version,
			})
		}
		return options, nil
	}
	return nil, store.ErrNotFound
}

func normalizeKnowledgeDictionaryQueryForTest(query model.KnowledgeDictionaryQuery) model.KnowledgeDictionaryQuery {
	query.Keyword = strings.TrimSpace(query.Keyword)
	query.Status = strings.TrimSpace(query.Status)
	if query.Status != "0" && query.Status != "1" {
		query.Status = ""
	}
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PageSize != 20 && query.PageSize != 50 && query.PageSize != 100 {
		query.PageSize = 50
	}
	return query
}

func validateDictionaryMutationForTest(input model.KnowledgeDictionaryMutation, requireVersion bool) error {
	if strings.TrimSpace(input.Code) == "" || strings.TrimSpace(input.Name) == "" || (requireVersion && input.Version <= 0) {
		return store.ErrInvalidKnowledgeBase
	}
	return nil
}

func newKnowledgeDictionaryTestHandler(dataStore knowledgeDictionaryStore, user model.User) http.Handler {
	server := &Server{knowledgeDictionaryAPI: dataStore, identityVerifier: dictionaryTestVerifier{user: user}}
	router := chi.NewRouter()
	router.Route("/api/v1/projects/{projectId}", server.registerKnowledgeDictionaryRoutes)
	return router
}

func dictionaryAdminUser() model.User {
	return model.User{
		ID: 1, Username: "admin",
		Permissions:   []string{"system:knowledge-base:*"},
		ProjectAdmins: map[int64]bool{0: true},
	}
}

func dictionaryDeniedUser() model.User {
	return model.User{ID: 2, Username: "nurse", ProjectRoles: map[int64][]string{12: {"nurse"}}}
}

func authorizedDictionaryRequest(method, path, body string) *http.Request {
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	request := httptest.NewRequest(method, path, reader)
	request.Header.Set("Authorization", "Bearer test-token")
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	return request
}

func decodeDictionaryJSON(t *testing.T, response *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var payload map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("invalid json %s: %v", response.Body.String(), err)
	}
	return payload
}

func TestKnowledgeDictionaryJSONRoutesRequireAuthentication(t *testing.T) {
	handler := newKnowledgeDictionaryTestHandler(newDictionaryAPIStub(), dictionaryAdminUser())
	for _, target := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/projects/12/surgery-dictionary"},
		{http.MethodPost, "/api/v1/projects/12/surgery-dictionary"},
		{http.MethodGet, "/api/v1/projects/12/surgery-dictionary/1"},
		{http.MethodPut, "/api/v1/projects/12/surgery-dictionary/1"},
		{http.MethodDelete, "/api/v1/projects/12/surgery-dictionary/1"},
		{http.MethodPost, "/api/v1/projects/12/surgery-dictionary/import"},
		{http.MethodGet, "/api/v1/projects/12/surgery-dictionary/export"},
		{http.MethodGet, "/api/v1/projects/12/disease-dictionary"},
		{http.MethodPost, "/api/v1/projects/12/disease-dictionary"},
		{http.MethodPut, "/api/v1/projects/12/disease-dictionary/11"},
		{http.MethodDelete, "/api/v1/projects/12/disease-dictionary/11"},
		{http.MethodPost, "/api/v1/projects/12/disease-dictionary/import"},
		{http.MethodGet, "/api/v1/projects/12/disease-dictionary/export"},
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(target.method, target.path, nil))
		if response.Code != http.StatusUnauthorized || !strings.Contains(response.Body.String(), "AUTHENTICATION_REQUIRED") {
			t.Fatalf("%s %s: expected authentication error, status=%d body=%s", target.method, target.path, response.Code, response.Body.String())
		}
	}
}

func TestKnowledgeDictionaryJSONRoutesRejectUnauthorizedActions(t *testing.T) {
	handler := newKnowledgeDictionaryTestHandler(newDictionaryAPIStub(), dictionaryDeniedUser())
	for _, target := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/projects/12/surgery-dictionary"},
		{http.MethodPost, "/api/v1/projects/12/surgery-dictionary"},
		{http.MethodGet, "/api/v1/projects/12/surgery-dictionary/1"},
		{http.MethodPut, "/api/v1/projects/12/surgery-dictionary/1"},
		{http.MethodDelete, "/api/v1/projects/12/surgery-dictionary/1"},
		{http.MethodPost, "/api/v1/projects/12/surgery-dictionary/import"},
		{http.MethodGet, "/api/v1/projects/12/surgery-dictionary/export"},
		{http.MethodGet, "/api/v1/projects/12/disease-dictionary"},
		{http.MethodPost, "/api/v1/projects/12/disease-dictionary/import"},
		{http.MethodGet, "/api/v1/projects/12/disease-dictionary/export"},
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, authorizedDictionaryRequest(target.method, target.path, "{}"))
		if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), "PERMISSION_DENIED") {
			t.Fatalf("%s %s: expected permission error, status=%d body=%s", target.method, target.path, response.Code, response.Body.String())
		}
	}
}

func TestKnowledgeDictionaryJSONListFiltersAndPaginatesBothRoutes(t *testing.T) {
	dataStore := newDictionaryAPIStub()
	handler := newKnowledgeDictionaryTestHandler(dataStore, dictionaryAdminUser())

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, authorizedDictionaryRequest(http.MethodGet, "/api/v1/projects/12/surgery-dictionary?q=阑尾&status=0&page=1&pageSize=20", ""))
	if response.Code != http.StatusOK {
		t.Fatalf("surgery list failed: status=%d body=%s", response.Code, response.Body.String())
	}
	payload := decodeDictionaryJSON(t, response)
	data := payload["data"].(map[string]any)
	entries := data["entries"].([]any)
	if len(entries) != 1 || data["total"] != float64(1) || data["pageSize"] != float64(20) || data["activeCount"] != float64(2) || data["inactiveCount"] != float64(1) {
		t.Fatalf("unexpected surgery filter result: %#v", data)
	}
	if dataStore.lastQuery.Keyword != "阑尾" || dataStore.lastQuery.Status != "0" || dataStore.lastQuery.PageSize != 20 {
		t.Fatalf("query aliases were not parsed: %#v", dataStore.lastQuery)
	}

	response = httptest.NewRecorder()
	handler.ServeHTTP(response, authorizedDictionaryRequest(http.MethodGet, "/api/v1/projects/12/disease-dictionary?keyword=霍乱&page=1&page_size=20", ""))
	if response.Code != http.StatusOK {
		t.Fatalf("disease list failed: status=%d body=%s", response.Code, response.Body.String())
	}
	payload = decodeDictionaryJSON(t, response)
	data = payload["data"].(map[string]any)
	entries = data["entries"].([]any)
	if len(entries) != 1 || entries[0].(map[string]any)["code"] != "A00.001" || data["pageSize"] != float64(20) {
		t.Fatalf("unexpected disease filter result: %#v", data)
	}

	for index := 4; index <= 21; index++ {
		code := "P" + strconv.Itoa(index)
		if _, err := dataStore.CreateKnowledgeDictionaryEntry(context.Background(), 12, "SURGERY_DICTIONARY", "SURGERY_DICTIONARY_ITEMS", model.KnowledgeDictionaryMutation{Code: code, Name: "分页条目" + code, Status: "0"}); err != nil {
			t.Fatal(err)
		}
	}
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, authorizedDictionaryRequest(http.MethodGet, "/api/v1/projects/12/surgery-dictionary?page=2&pageSize=20", ""))
	payload = decodeDictionaryJSON(t, response)
	data = payload["data"].(map[string]any)
	entries = data["entries"].([]any)
	if data["page"] != float64(2) || data["total"] != float64(21) || data["pageSize"] != float64(20) || data["totalPages"] != float64(2) || len(entries) != 1 {
		t.Fatalf("unexpected surgery pagination: %#v", data)
	}

	response = httptest.NewRecorder()
	handler.ServeHTTP(response, authorizedDictionaryRequest(http.MethodGet, "/api/v1/projects/99/surgery-dictionary", ""))
	if response.Code != http.StatusOK {
		t.Fatalf("uninitialized dictionary should be created on list: status=%d body=%s", response.Code, response.Body.String())
	}
	payload = decodeDictionaryJSON(t, response)
	data = payload["data"].(map[string]any)
	if data["total"] != float64(0) {
		t.Fatalf("expected empty initialized surgery dictionary, got %#v", data)
	}
}

func TestKnowledgeDictionaryJSONCRUDAndValidation(t *testing.T) {
	dataStore := newDictionaryAPIStub()
	handler := newKnowledgeDictionaryTestHandler(dataStore, dictionaryAdminUser())

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, authorizedDictionaryRequest(http.MethodPost, "/api/v1/projects/12/surgery-dictionary", `{"code":"33.22","name":"纤维支气管镜检查","pinyinCode":"XWZQJJC","orderNum":4,"status":"0"}`))
	if response.Code != http.StatusCreated {
		t.Fatalf("create surgery entry failed: status=%d body=%s", response.Code, response.Body.String())
	}
	created := decodeDictionaryJSON(t, response)["data"].(map[string]any)
	if created["code"] != "33.22" || created["name"] != "纤维支气管镜检查" || created["version"] != float64(1) {
		t.Fatalf("unexpected created surgery entry: %#v", created)
	}
	entryID := int64(created["entryId"].(float64))

	response = httptest.NewRecorder()
	handler.ServeHTTP(response, authorizedDictionaryRequest(http.MethodGet, "/api/v1/projects/12/surgery-dictionary/"+strconv.FormatInt(entryID, 10), ""))
	if response.Code != http.StatusOK {
		t.Fatalf("get surgery entry failed: status=%d body=%s", response.Code, response.Body.String())
	}
	fetched := decodeDictionaryJSON(t, response)["data"].(map[string]any)
	if fetched["code"] != "33.22" || fetched["name"] != "纤维支气管镜检查" {
		t.Fatalf("unexpected fetched surgery entry: %#v", fetched)
	}

	response = httptest.NewRecorder()
	handler.ServeHTTP(response, authorizedDictionaryRequest(http.MethodPost, "/api/v1/projects/12/surgery-dictionary", `{"code":"","name":"无效"}`))
	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "编码、名称或其他字段格式无效") {
		t.Fatalf("invalid create should be rejected: status=%d body=%s", response.Code, response.Body.String())
	}

	response = httptest.NewRecorder()
	handler.ServeHTTP(response, authorizedDictionaryRequest(http.MethodPut, "/api/v1/projects/12/surgery-dictionary/"+strconv.FormatInt(entryID, 10), `{"code":"33.22","name":"纤维支气管镜检查（修订）","version":0}`))
	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "更新必须携带有效 version") {
		t.Fatalf("missing version should be rejected: status=%d body=%s", response.Code, response.Body.String())
	}

	response = httptest.NewRecorder()
	handler.ServeHTTP(response, authorizedDictionaryRequest(http.MethodPut, "/api/v1/projects/12/surgery-dictionary/"+strconv.FormatInt(entryID, 10), `{"code":"33.22","name":"纤维支气管镜检查（修订）","pinyinCode":"XWZQJJC","version":1,"status":"0"}`))
	if response.Code != http.StatusOK {
		t.Fatalf("update surgery entry failed: status=%d body=%s", response.Code, response.Body.String())
	}
	updated := decodeDictionaryJSON(t, response)["data"].(map[string]any)
	if updated["name"] != "纤维支气管镜检查（修订）" || updated["version"] != float64(2) {
		t.Fatalf("unexpected updated surgery entry: %#v", updated)
	}

	response = httptest.NewRecorder()
	handler.ServeHTTP(response, authorizedDictionaryRequest(http.MethodPut, "/api/v1/projects/12/surgery-dictionary/"+strconv.FormatInt(entryID, 10), `{"code":"33.22","name":"冲突","version":1,"status":"0"}`))
	if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), "数据已被其他用户修改") {
		t.Fatalf("stale version should conflict: status=%d body=%s", response.Code, response.Body.String())
	}

	response = httptest.NewRecorder()
	handler.ServeHTTP(response, authorizedDictionaryRequest(http.MethodDelete, "/api/v1/projects/12/surgery-dictionary/"+strconv.FormatInt(entryID, 10), ""))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "删除成功") {
		t.Fatalf("delete surgery entry failed: status=%d body=%s", response.Code, response.Body.String())
	}

	response = httptest.NewRecorder()
	handler.ServeHTTP(response, authorizedDictionaryRequest(http.MethodDelete, "/api/v1/projects/12/surgery-dictionary/"+strconv.FormatInt(entryID, 10), ""))
	if response.Code != http.StatusNotFound || !strings.Contains(response.Body.String(), "字典条目不存在或已被删除") {
		t.Fatalf("missing entry should 404: status=%d body=%s", response.Code, response.Body.String())
	}

	response = httptest.NewRecorder()
	handler.ServeHTTP(response, authorizedDictionaryRequest(http.MethodPost, "/api/v1/projects/12/disease-dictionary", `{"code":"J18.900","name":"肺炎","status":"0"}`))
	if response.Code != http.StatusCreated {
		t.Fatalf("create disease entry failed: status=%d body=%s", response.Code, response.Body.String())
	}
	disease := decodeDictionaryJSON(t, response)["data"].(map[string]any)
	diseaseID := int64(disease["entryId"].(float64))
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, authorizedDictionaryRequest(http.MethodPut, "/api/v1/projects/12/disease-dictionary/"+strconv.FormatInt(diseaseID, 10), `{"code":"J18.900","name":"肺炎（未特指）","version":1,"status":"1"}`))
	if response.Code != http.StatusOK {
		t.Fatalf("update disease entry failed: status=%d body=%s", response.Code, response.Body.String())
	}
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, authorizedDictionaryRequest(http.MethodDelete, "/api/v1/projects/12/disease-dictionary/"+strconv.FormatInt(diseaseID, 10), ""))
	if response.Code != http.StatusOK {
		t.Fatalf("delete disease entry failed: status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestKnowledgeDictionaryJSONImportExport(t *testing.T) {
	dataStore := newDictionaryAPIStub()
	handler := newKnowledgeDictionaryTestHandler(dataStore, dictionaryAdminUser())

	optionsBuffer := new(bytes.Buffer)
	if err := knowledgebaseexcel.ExportOptions(optionsBuffer, "手术字典", []model.KnowledgeBaseNodeOption{
		{Value: "47.09", Text: "其他阑尾切除术", PinyinCode: "QTLWQCS", Status: "0", OrderNum: 1},
	}); err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, multipartDictionaryRequest(http.MethodPost, "/api/v1/projects/12/surgery-dictionary/import", "surgery.xlsx", optionsBuffer.Bytes()))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "Excel 导入成功：1 条记录") {
		t.Fatalf("surgery import failed: status=%d body=%s", response.Code, response.Body.String())
	}

	libraryBuffer := new(bytes.Buffer)
	if err := knowledgebaseexcel.ExportLibrary(libraryBuffer, model.KnowledgeBase{Code: "SURGERY_DICTIONARY", Name: "手术字典"}, []model.KnowledgeBaseNode{
		{Code: "SURGERY_DICTIONARY_ITEMS", Name: "手术编码", ValueType: "single", Options: []model.KnowledgeBaseNodeOption{{Value: "47.01", Text: "阑尾切除术"}}},
	}); err != nil {
		t.Fatal(err)
	}
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, multipartDictionaryRequest(http.MethodPost, "/api/v1/projects/12/surgery-dictionary/import", "library.xlsx", libraryBuffer.Bytes()))
	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "请使用当前字典页面导出的单表 Excel 格式") {
		t.Fatalf("non-options import should be rejected: status=%d body=%s", response.Code, response.Body.String())
	}

	diseaseBuffer := new(bytes.Buffer)
	if err := knowledgebaseexcel.ExportOptions(diseaseBuffer, "疾病字典", []model.KnowledgeBaseNodeOption{
		{Value: "A00.001", Text: "霍乱", Status: "0", OrderNum: 1},
	}); err != nil {
		t.Fatal(err)
	}
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, multipartDictionaryRequest(http.MethodPost, "/api/v1/projects/12/disease-dictionary/import", "disease.xlsx", diseaseBuffer.Bytes()))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "Excel 导入成功：1 条记录") {
		t.Fatalf("disease import failed: status=%d body=%s", response.Code, response.Body.String())
	}

	response = httptest.NewRecorder()
	handler.ServeHTTP(response, authorizedDictionaryRequest(http.MethodGet, "/api/v1/projects/12/surgery-dictionary/export", ""))
	if response.Code != http.StatusOK || !strings.Contains(response.Header().Get("Content-Type"), "spreadsheetml") {
		t.Fatalf("surgery export failed: status=%d type=%s", response.Code, response.Header().Get("Content-Type"))
	}
	parsed, err := knowledgebaseexcel.Parse(bytes.NewReader(response.Body.Bytes()), "surgery-export.xlsx")
	if err != nil || parsed.Kind != knowledgebaseexcel.KindOptions || len(parsed.Options) != 1 || parsed.Options[0].Value != "47.09" {
		t.Fatalf("surgery export workbook invalid: kind=%s options=%#v err=%v", parsed.Kind, parsed.Options, err)
	}

	response = httptest.NewRecorder()
	handler.ServeHTTP(response, authorizedDictionaryRequest(http.MethodGet, "/api/v1/projects/12/disease-dictionary/export", ""))
	if response.Code != http.StatusOK || !strings.Contains(response.Header().Get("Content-Type"), "spreadsheetml") {
		t.Fatalf("disease export failed: status=%d type=%s", response.Code, response.Header().Get("Content-Type"))
	}
	parsed, err = knowledgebaseexcel.Parse(bytes.NewReader(response.Body.Bytes()), "disease-export.xlsx")
	if err != nil || parsed.Kind != knowledgebaseexcel.KindOptions || len(parsed.Options) != 1 || parsed.Options[0].Value != "A00.001" {
		t.Fatalf("disease export workbook invalid: kind=%s options=%#v err=%v", parsed.Kind, parsed.Options, err)
	}
}

func multipartDictionaryRequest(method, path, filename string, data []byte) *http.Request {
	body := new(bytes.Buffer)
	writer := multipart.NewWriter(body)
	part, _ := writer.CreateFormFile("file", filename)
	_, _ = part.Write(data)
	_ = writer.Close()
	request := httptest.NewRequest(method, path, body)
	request.Header.Set("Authorization", "Bearer test-token")
	request.Header.Set("Content-Type", writer.FormDataContentType())
	return request
}

func TestKnowledgeDictionaryJSONInitializesMissingProjectLibrary(t *testing.T) {
	dataStore := newDictionaryAPIStub()
	handler := newKnowledgeDictionaryTestHandler(dataStore, dictionaryAdminUser())

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, authorizedDictionaryRequest(http.MethodGet, "/api/v1/projects/99/surgery-dictionary", ""))
	if response.Code != http.StatusOK {
		t.Fatalf("uninitialized surgery dictionary should be created on list: status=%d body=%s", response.Code, response.Body.String())
	}
	data := decodeDictionaryJSON(t, response)["data"].(map[string]any)
	if data["total"] != float64(0) {
		t.Fatalf("expected empty initialized surgery dictionary, got %#v", data)
	}

	response = httptest.NewRecorder()
	handler.ServeHTTP(response, authorizedDictionaryRequest(http.MethodPost, "/api/v1/projects/99/surgery-dictionary", `{"code":"47.01","name":"阑尾切除术","status":"0"}`))
	if response.Code != http.StatusCreated {
		t.Fatalf("create on newly initialized surgery dictionary failed: status=%d body=%s", response.Code, response.Body.String())
	}

	response = httptest.NewRecorder()
	handler.ServeHTTP(response, authorizedDictionaryRequest(http.MethodGet, "/api/v1/projects/99/disease-dictionary", ""))
	if response.Code != http.StatusOK {
		t.Fatalf("uninitialized disease dictionary should be created on list: status=%d body=%s", response.Code, response.Body.String())
	}
}
