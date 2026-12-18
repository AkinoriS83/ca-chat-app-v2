package domain

import (
	"strings"
	"testing"
)

func TestParseUserID(t *testing.T) {
	valid := NewUserID([16]byte{0x01, 0x23, 0x45, 0x67, 0x89, 0xab, 0xcd, 0xef, 0xfe, 0xdc, 0xba, 0x98, 0x76, 0x54, 0x32, 0x10})
	if got, ok := ParseUserID(string(valid)); !ok || got != valid {
		t.Errorf("作ったIDを、読み取れない: %q %v", got, ok)
	}
	for _, raw := range []string{
		"",
		strings.Repeat("a", 31),
		strings.Repeat("a", 33),
		strings.ToUpper(string(valid)),
		strings.Repeat("a", 31) + "g",
		strings.Repeat("a", 31) + "-",
		strings.Repeat("a", 30) + "é",
		strings.Repeat("a", 31) + "'",
	} {
		if got, ok := ParseUserID(raw); ok || got != "" {
			t.Errorf("形でない値を、読み取った: %q -> %q", raw, got)
		}
	}
}
