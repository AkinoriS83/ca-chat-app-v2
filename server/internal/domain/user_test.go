package domain

import (
	"strings"
	"testing"
	"time"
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

// PF-D1、PF-06: 変えた項目は、揃えた後の値で比べる。どの項目も変えない場合は、更新の日時も、進めない。
func TestUserEdit(t *testing.T) {
	before := time.Date(2026, 12, 25, 1, 0, 0, 0, time.UTC)
	at := before.Add(time.Hour)
	alice := User{ID: "id-alice", Handle: RestoreHandle("alice_01"), DisplayName: RestoreDisplayName("アリス"), UpdatedAt: before}
	for name, tc := range map[string]struct {
		handle, displayName string
		at                  time.Time
		want                ProfileChange
	}{
		"両方":          {"alice_02", "ありす", at, ProfileChange{Handle: true, DisplayName: true}},
		"識別名だけ":       {"alice_02", "アリス", at, ProfileChange{Handle: true}},
		"表示名だけ":       {"alice_01", "ありす", at, ProfileChange{DisplayName: true}},
		"時刻が、今の値より前":  {"alice_01", "ありす", before.Add(-time.Hour), ProfileChange{DisplayName: true}},
		"同じ値":         {"alice_01", "アリス", at, ProfileChange{}},
		"揃えると、同じ値になる": {"ALICE_01", " \u3000アリス ", at, ProfileChange{}},
	} {
		handle, err := NewHandle(tc.handle)
		if err != nil {
			t.Fatal(err)
		}
		displayName, err := NewDisplayName(tc.displayName)
		if err != nil {
			t.Fatal(err)
		}
		want := alice
		if tc.want != (ProfileChange{}) {
			want = User{ID: alice.ID, Handle: handle, DisplayName: displayName, UpdatedAt: tc.at}
		}
		got, change := alice.Edit(handle, displayName, tc.at)
		if got != want || change != tc.want || change.Any() != (tc.want != ProfileChange{}) {
			t.Errorf("%s: 結果が違う: %+v %+v", name, got, change)
		}
	}
}
