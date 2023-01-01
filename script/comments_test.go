package script

import "testing"

func TestIsEnhanced(t *testing.T) {
	for _, s := range []string{
		"//@ pre: something",
		"// //@ pre: something",
	} {
		if !IsEnhanced([]byte(s)) {
			t.Errorf("not marked as enhanced:\n%s\n", s)
		}
	}
	for _, s := range []string{
		"",
		"///@ pre: something",
		" // //@ pre: something",
	} {
		if IsEnhanced([]byte(s)) {
			t.Errorf("marked as enhanced:\n%s", s)
		}
	}
}
