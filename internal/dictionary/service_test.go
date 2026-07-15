package dictionary

import (
	"context"
	"reflect"
	"testing"
)

type repositoryStub struct {
	projectID int64
	typeCodes []string
	items     []Item
}

func (r *repositoryStub) ListDictionaryItems(_ context.Context, projectID int64, typeCodes []string) ([]Item, error) {
	r.projectID = projectID
	r.typeCodes = append([]string(nil), typeCodes...)
	return r.items, nil
}

func TestNormalizeTypeCodesDeduplicatesAndSorts(t *testing.T) {
	typeCodes, err := NormalizeTypeCodes("CST_SEX_COD, CST_AGE_COD,CST_SEX_COD")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"CST_AGE_COD", "CST_SEX_COD"}
	if !reflect.DeepEqual(typeCodes, want) {
		t.Fatalf("unexpected type codes: %#v", typeCodes)
	}
}

func TestServiceListKeepsEmptyRequestedGroups(t *testing.T) {
	repository := &repositoryStub{items: []Item{{ProjectID: 12, TypeCode: "CST_SEX_COD", InfoCode: "1", Info: "女"}}}
	result, err := NewService(repository).List(context.Background(), 12, "CST_SEX_COD,CST_AGE_COD")
	if err != nil {
		t.Fatal(err)
	}
	if repository.projectID != 12 || len(result.ItemsByType["CST_SEX_COD"]) != 1 {
		t.Fatalf("repository scope or grouped items are wrong: %#v", result)
	}
	if items, exists := result.ItemsByType["CST_AGE_COD"]; !exists || items == nil || len(items) != 0 {
		t.Fatalf("empty requested group must be explicit: %#v", result.ItemsByType)
	}
}

func TestNormalizeTypeCodesRejectsDynamicSQLCharacters(t *testing.T) {
	if _, err := NormalizeTypeCodes("CST_SEX_COD') OR 1=1"); err == nil {
		t.Fatal("malformed dictionary type code must be rejected")
	}
}
