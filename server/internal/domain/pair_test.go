package domain

import (
	"errors"
	"testing"
)

func TestNewPair_OrderIndependent(t *testing.T) {
	ab, err := NewPair("alice", "bob")
	if err != nil {
		t.Fatal(err)
	}
	ba, err := NewPair("bob", "alice")
	if err != nil {
		t.Fatal(err)
	}
	if ab != ba {
		t.Errorf("渡す順で、値が変わった: %v, %v", ab, ba)
	}
	if ab.Low() != "alice" || ab.High() != "bob" {
		t.Errorf("並べ直した順が違う: low=%q high=%q", ab.Low(), ab.High())
	}
}

func TestNewPair_Self(t *testing.T) {
	if _, err := NewPair("alice", "alice"); !errors.Is(err, ErrSelfPair) {
		t.Errorf("got %v, want ErrSelfPair", err)
	}
}

func TestPair_HasAndOther(t *testing.T) {
	p, err := NewPair("bob", "alice")
	if err != nil {
		t.Fatal(err)
	}
	if !p.Has("alice") || !p.Has("bob") || p.Has("carol") {
		t.Error("Has の結果が違う")
	}
	if o, ok := p.Other("alice"); !ok || o != "bob" {
		t.Errorf("Other(alice) = %q, %v", o, ok)
	}
	if o, ok := p.Other("bob"); !ok || o != "alice" {
		t.Errorf("Other(bob) = %q, %v", o, ok)
	}
	if _, ok := p.Other("carol"); ok {
		t.Error("2人のどちらでもない利用者に、相手を返した")
	}
}
