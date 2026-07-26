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
		if got := scriptName(tt.path, ""); got != tt.want {
			t.Errorf("scriptName(%q) = %q, want %q", tt.path, got, tt.want)
		}
	}
}

func TestScriptNameRegex(t *testing.T) {
	pat := `^.*/sl_script_(.*)_[^_]*\.lsl$`
	for _, tt := range []struct {
		path string
		want string
	}{
		{"/tmp/sl_script_MyScript_1a2b3c4d.lsl", "MyScript"},
		{"/tmp/sl_script_My_Script_deadbeef.lsl", "My_Script"}, // greedy group keeps underscores
		{"/tmp/other_file.lsl", ""},                            // no match
	} {
		if got := scriptName(tt.path, pat); got != tt.want {
			t.Errorf("scriptName(%q, regex) = %q, want %q", tt.path, got, tt.want)
		}
	}
}

func TestDeclaredName(t *testing.T) {
	for _, tt := range []struct {
		src, magic, want string
	}{
		{"//@ path: project/main.lsl\ndefault{}", "//@", "project/main.lsl"},
		{"//@ lib: util/Math\ndefault{}", "//@", "util/Math"}, // lib names too
		{"//@ lib:\ndefault{}", "//@", ""},                    // lib, no name
		{"//@ lib\ndefault{}", "//@", ""},                     // bare lib, no name
		{"//@ pre:\n//@ path: Greeter\ndefault{}", "//@", "Greeter"},
		{"//@ path: \"my script.lsl\"\n", "//@", "my script.lsl"}, // quoted, spaces
		{"  //@ path: Indented\n", "//@", "Indented"},             // leading whitespace
		{"//@path:Tight\n", "//@", "Tight"},                       // no spaces
		{"//# path: Custom\n", "//#", "Custom"},                   // custom marker
		{"//@ pre:\ndefault{}", "//@", ""},                        // no path directive
		{"default{}", "//@", ""},                                  // no magic at all
	} {
		if got := declaredName([]byte(tt.src), tt.magic); got != tt.want {
			t.Errorf("declaredName(%q, %q) = %q, want %q", tt.src, tt.magic, got, tt.want)
		}
	}
}

func TestResolveNamePrecedence(t *testing.T) {
	// A declared path wins over the filename, and is reported as declared.
	src := []byte("//@ path: Declared\ndefault{}")
	if got, declared := resolveName(src, "/tmp/sl_script_FromFile_deadbeef.lsl", "//@", "", ""); got != "Declared" || !declared {
		t.Errorf("resolveName = %q, %v, want %q, true (declared wins)", got, declared, "Declared")
	}
	// With no directive, fall back to the filename (not declared).
	src = []byte("default{}")
	if got, declared := resolveName(src, "/tmp/sl_script_FromFile_deadbeef.lsl", "//@", "", ""); got != "FromFile" || declared {
		t.Errorf("resolveName = %q, %v, want %q, false (filename fallback)", got, declared, "FromFile")
	}
}

func TestResolveNamePathSep(t *testing.T) {
	// pathSep splits the filename-derived name into directories.
	src := []byte("default{}")
	path := "/tmp/sl_script_project ; Greeter_deadbeef.lsl"
	if got, _ := resolveName(src, path, "//@", "", ";"); got != "project/Greeter" {
		t.Errorf("resolveName = %q, want %q", got, "project/Greeter")
	}
	// Without --path-sep, the raw name (with the literal separator) is kept.
	if got, _ := resolveName(src, path, "//@", "", ""); got != "project ; Greeter" {
		t.Errorf("resolveName = %q, want %q", got, "project ; Greeter")
	}
	// A declared "//@ path:" name already may contain "/" and is left alone,
	// even if pathSep is set.
	src = []byte("//@ path: a ; b\ndefault{}")
	if got, _ := resolveName(src, path, "//@", "", ";"); got != "a ; b" {
		t.Errorf("resolveName = %q, want %q (declared name untouched)", got, "a ; b")
	}
}

func TestApplyPathSep(t *testing.T) {
	for _, tt := range []struct {
		name, sep, want string
	}{
		{"a ; file", ";", "a/file"},
		{"a;file", ";", "a/file"},
		{"a ; b ; c", ";", "a/b/c"},
		{"NoSeparator", ";", "NoSeparator"},
		{"a ; file", "", "a ; file"}, // empty sep disables the feature
	} {
		if got := applyPathSep(tt.name, tt.sep); got != tt.want {
			t.Errorf("applyPathSep(%q, %q) = %q, want %q", tt.name, tt.sep, got, tt.want)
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
