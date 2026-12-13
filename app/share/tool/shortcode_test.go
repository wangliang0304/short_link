package tool

import "testing"

func TestCustomCodeValidation(t *testing.T) {
	for _, code := range []string{"Launch_2026", "launch-2026", "abc", "AbC"} {
		if !ValidCustomCode(code) {
			t.Errorf("rejected %q", code)
		}
	}
	for _, code := range []string{"", "ab", "cacheDetail", "CACHEDETAIL", "admin", "a/b", "a b", "中文短码", "abcdefghijklmnopqrstuvwxyz1234567"} {
		if ValidCustomCode(code) {
			t.Errorf("accepted %q", code)
		}
	}
}
func TestFullShortURL(t *testing.T) {
	t.Setenv("SHORT_BASE_URL", "https://s.example.com/")
	if got := FullShortURL("Abc_123"); got != "https://s.example.com/Abc_123" {
		t.Fatal(got)
	}
}
func TestTargetURL(t *testing.T) {
	for _, target := range []string{"https://example.com/?a=1", "http://example.com/path"} {
		if !ValidTargetURL(target) {
			t.Fatal(target)
		}
	}
	for _, target := range []string{"javascript:alert(1)", "https://", "https://user:pass@example.com"} {
		if ValidTargetURL(target) {
			t.Fatal(target)
		}
	}
}
