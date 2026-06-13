package main

import "testing"

func TestScriptName(t *testing.T) {
	for _, tt := range []struct {
		path string
		want string
	}{
		{"/var/folders/ab/xyz/T/sl_script_MyScript_1a2b3c4d.lsl", "MyScript"},
		{"/tmp/sl_script_My_Script_deadbeef.lsl", "My_Script"},
		{"/tmp/sl_script_Greeter_DEADBEEF.lsl", "Greeter"},
		{"/tmp/sl_script_Foo.lsl", "Foo"},
		{"/tmp/sl_script_Foo_bar.lsl", "Foo_bar"}, // "bar" is not hex
		{"/tmp/notascript.lsl", ""},               // missing prefix
		{"/tmp/sl_script_.lsl", ""},               // empty name
	} {
		if got := scriptName(tt.path); got != tt.want {
			t.Errorf("scriptName(%q) = %q, want %q", tt.path, got, tt.want)
		}
	}
}

func TestIsHex(t *testing.T) {
	for _, tt := range []struct {
		s    string
		want bool
	}{
		{"deadbeef", true},
		{"DEADBEEF", true},
		{"1a2b3c", true},
		{"", false},
		{"bar", false},
		{"12g4", false},
	} {
		if got := isHex(tt.s); got != tt.want {
			t.Errorf("isHex(%q) = %v, want %v", tt.s, got, tt.want)
		}
	}
}
