package lslconfig

import (
	"reflect"
	"testing"
)

func TestParseSave(t *testing.T) {
	for _, tt := range []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"none", nil},
		{"elsl", []string{"elsl"}},
		{"lsl, elsl", []string{"lsl", "elsl"}},
		{"both", []string{"elsl", "lsl"}},
		{"elsl elsl", []string{"elsl"}}, // dedup
	} {
		if got := ParseSave(tt.in); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("ParseSave(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

func TestSplitFlags(t *testing.T) {
	got := SplitFlags("--norc, -D NAME=1")
	want := []string{"--norc", "-D", "NAME=1"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("SplitFlags = %v, want %v", got, want)
	}
}
