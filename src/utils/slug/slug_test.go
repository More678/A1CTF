package slug

import (
	"strings"
	"testing"
)

func TestGenerate(t *testing.T) {
	cases := map[string]string{
		"SQL Injection":       "sql-injection",
		"  --Hello__World!! ": "hello-world",
		"签到题":                 "",
		"pwn 签到 2":            "pwn-2",
	}
	for in, want := range cases {
		if got := Generate(in); got != want {
			t.Errorf("Generate(%q) = %q, want %q", in, got, want)
		}
	}
	long := Generate(strings.Repeat("ab-", 40))
	if len(long) > MaxLen || !Valid(long) {
		t.Fatalf("long slug %q", long)
	}
	if got := Fallback("MISC", 12); got != "misc-12" {
		t.Fatalf("Fallback = %q", got)
	}
}

func TestValid(t *testing.T) {
	for _, s := range []string{"a", "a-b", "a1-2b", strings.Repeat("a", 64)} {
		if !Valid(s) {
			t.Errorf("%q should be valid", s)
		}
	}
	for _, s := range []string{"", "-a", "a-", "a--b", "A", "a_b", "a/b", strings.Repeat("a", 65)} {
		if Valid(s) {
			t.Errorf("%q should be invalid", s)
		}
	}
}

// 重名时依次加 -2、-3 后缀，超长时截断前半部分
func TestUnique(t *testing.T) {
	taken := map[string]bool{"web": true, "web-2": true}
	got, err := Unique("web", func(s string) (bool, error) { return taken[s], nil })
	if err != nil || got != "web-3" {
		t.Fatalf("Unique = %q %v", got, err)
	}
	base := strings.Repeat("a", 64)
	got, _ = Unique(base, func(s string) (bool, error) { return s == base, nil })
	if got != strings.Repeat("a", 62)+"-2" || !Valid(got) {
		t.Fatalf("Unique long = %q", got)
	}
}
