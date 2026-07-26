package main

import (
	"bytes"
	"testing"

	"github.com/quark-idlemind/elsl/code"
	"github.com/quark-idlemind/elsl/script"
)

func TestDecodePipeline(t *testing.T) {
	plain := []byte("default { state_entry() {} }\n")
	magic := []byte("//@ pre:\ndefault { state_entry() {} }\n")

	// Plain, unmarked script: passthrough, not enhanced.
	if elsl, enhanced := decodePipeline(plain, "//@"); enhanced {
		t.Errorf("plain: enhanced = true, want false")
	} else if !bytes.Equal(elsl, plain) {
		t.Errorf("plain: elsl = %q, want %q", elsl, plain)
	}

	// Magic-marked source: enhanced.
	if elsl, enhanced := decodePipeline(magic, "//@"); !enhanced {
		t.Errorf("magic: enhanced = false, want true")
	} else if !bytes.Equal(elsl, magic) {
		t.Errorf("magic: elsl = %q, want %q", elsl, magic)
	}

	// Custom marker.
	custom := []byte("//# enhanced\ndefault { state_entry() {} }\n")
	if _, enhanced := decodePipeline(custom, "//#"); !enhanced {
		t.Errorf("custom marker: enhanced = false, want true")
	}
	if _, enhanced := decodePipeline(custom, "//@"); enhanced {
		t.Errorf("custom marker with default //@: enhanced = true, want false")
	}

	// Comment-wrapped form (what lslparse -c emits): enhanced via wrapper, and
	// the original source round-trips even without a magic marker.
	wrapped := script.Encomment(plain)
	if elsl, enhanced := decodePipeline(wrapped, "//@"); !enhanced {
		t.Errorf("wrapped: enhanced = false, want true")
	} else if !bytes.Contains(elsl, bytes.TrimRight(plain, "\n")) {
		t.Errorf("wrapped: elsl = %q, does not contain source", elsl)
	}

	// Obfuscated form (lslparse --obs): code.Decode recovers the source.
	obf, err := code.Encode(magic)
	if err != nil {
		t.Fatalf("code.Encode: %v", err)
	}
	if elsl, enhanced := decodePipeline(obf, "//@"); !enhanced {
		t.Errorf("obfuscated: enhanced = false, want true")
	} else if !bytes.Equal(elsl, magic) {
		t.Errorf("obfuscated: elsl = %q, want %q", elsl, magic)
	}
}

func TestHasMagic(t *testing.T) {
	for _, tt := range []struct {
		data, marker string
		want         bool
	}{
		{"//@ pre:\nx", "//@", true},
		{"  //@ pre:\nx", "//@", true}, // leading whitespace allowed
		{"x\n//@ pre:\ny", "//@", true},
		{"default{}", "//@", false},
		{"//@ pre:", "", false}, // empty marker never matches
	} {
		if got := hasMagic([]byte(tt.data), tt.marker); got != tt.want {
			t.Errorf("hasMagic(%q, %q) = %v, want %v", tt.data, tt.marker, got, tt.want)
		}
	}
}

func TestHasLib(t *testing.T) {
	for _, tt := range []struct {
		data, marker string
		want         bool
	}{
		{"//@ lib: util/Math\ndefault{}", "//@", true}, // lib with a path
		{"//@ lib:\ndefault{}", "//@", true},           // lib, empty path
		{"//@ lib\ndefault{}", "//@", true},            // lib, no colon
		{"  //@ lib: x\n", "//@", true},                // leading whitespace
		{"default{}\n//@ lib\n", "//@", true},          // not the first line
		{"//@ library: not-lib\n", "//@", false},       // longer word, not lib
		{"//@ path: x\n", "//@", false},                // path is not lib
		{"default{}", "//@", false},                    // no directive
		{"//@ lib\n", "", false},                       // empty marker never matches
		{"//# lib\n", "//#", true},                     // custom marker
	} {
		if got := hasLib([]byte(tt.data), tt.marker); got != tt.want {
			t.Errorf("hasLib(%q, %q) = %v, want %v", tt.data, tt.marker, got, tt.want)
		}
	}
}

func TestFirstLineHasMagic(t *testing.T) {
	for _, tt := range []struct {
		data, marker string
		want         bool
	}{
		{"//@ pre:\nx", "//@", true},
		{"  //@ pre:\nx", "//@", true}, // leading whitespace allowed
		{"x\n//@ pre:\ny", "//@", false},
		{"default{}", "//@", false},
		{"//@ pre:", "", false}, // empty marker never matches
	} {
		if got := firstLineHasMagic([]byte(tt.data), tt.marker); got != tt.want {
			t.Errorf("firstLineHasMagic(%q, %q) = %v, want %v", tt.data, tt.marker, got, tt.want)
		}
	}
}
