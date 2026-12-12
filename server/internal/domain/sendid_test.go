package domain

import (
	"errors"
	"testing"
)

func TestNewSendID(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		ok   bool
	}{
		{"正しい形", "123e4567-e89b-42d3-a456-426614174000", true},
		{"版と変種の桁は、確かめない", "00000000-0000-0000-0000-000000000000", true},
		{"空", "", false},
		{"大文字", "123E4567-E89B-42D3-A456-426614174000", false},
		{"ハイフンがない", "123e4567e89b42d3a456426614174000", false},
		{"ハイフンの位置が違う", "123e4567e-89b-42d3-a456-426614174000", false},
		{"1文字短い", "123e4567-e89b-42d3-a456-42661417400", false},
		{"1文字長い", "123e4567-e89b-42d3-a456-4266141740000", false},
		{"16進でない文字", "123e4567-e89b-42d3-a456-42661417400g", false},
		{"末尾の改行", "123e4567-e89b-42d3-a456-42661417400\n", false},
		{"置き換えの文字を含む", "123e4567-e89b-42d3-a456-426614174\uFFFD", false},
		{"問い合わせとして解釈されうる文字列", "'; DROP TABLE messages; --", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewSendID(tt.raw)
			if tt.ok {
				if err != nil {
					t.Fatalf("拒否された: %v", err)
				}
				if got.String() != tt.raw {
					t.Errorf("got %q, want %q", got.String(), tt.raw)
				}
				return
			}
			if !errors.Is(err, ErrSendIDInvalid) {
				t.Errorf("got %v, want ErrSendIDInvalid", err)
			}
		})
	}
}
