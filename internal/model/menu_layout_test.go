package model

import "testing"

func TestNormalizeMenuLayout(t *testing.T) {
	for input, want := range map[string]string{
		"":            MenuLayoutStandard,
		"standard":    MenuLayoutStandard,
		" fullscreen": MenuLayoutFullscreen,
		"BIGSCREEN":   MenuLayoutBigscreen,
	} {
		got, ok := NormalizeMenuLayout(input)
		if !ok || got != want {
			t.Fatalf("NormalizeMenuLayout(%q) = %q,%v want %q,true", input, got, ok, want)
		}
	}
	if _, ok := NormalizeMenuLayout("wide"); ok {
		t.Fatal("invalid layout must be rejected")
	}
}
