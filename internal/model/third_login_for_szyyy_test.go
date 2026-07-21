package model

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestThirdLoginForSzyyyEntryHasNoClientControlledFields(t *testing.T) {
	entryType := reflect.TypeOf(ThirdLoginForSzyyyEntry{})
	if entryType.NumField() != 0 {
		t.Fatalf("entry request must remain empty, got %d fields", entryType.NumField())
	}
	encoded, err := json.Marshal(ThirdLoginForSzyyyEntry{})
	if err != nil {
		t.Fatal(err)
	}
	if string(encoded) != "{}" {
		t.Fatalf("unexpected empty command encoding: %s", encoded)
	}
}
