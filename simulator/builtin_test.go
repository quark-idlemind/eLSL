package simulator_test

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/script"
	"github.com/quark-idlemind/elsl/simulator"
)

func lslParse(path string, data []byte) script.Result {
	return script.New(nil).Parse(os.Stdout, "test", data)
}

// mustParse parses an LSL script and fails the test on error.
func mustParse(t *testing.T, src string) *script.Script {
	t.Helper()
	result := lslParse("test", []byte(src))
	if result.Fatal || result.Script == nil || result.Script.Failed {
		for _, e := range result.Errors {
			t.Logf("parse error: %s:%d: %s", e.File, e.Line, e.Message)
		}
		t.Fatal("parse failed")
	}
	return result.Script
}

// worldSim holds two prims wired into a shared world for inter-prim tests.
type worldSim struct {
	simA, simB *simulator.Sim
	bufA, bufB *bytes.Buffer
	primA      simulator.Prim
}

// buildWorldSim creates a two-script world. Both prims start at the origin.
// Call primA.Base().Pos / primB.Base().Pos before Drain calls to override positions.
func buildWorldSim(t *testing.T, srcA, srcB string) *worldSim {
	t.Helper()
	primA := simulator.DefaultObject()
	primB := simulator.DefaultObject()

	world := simulator.NewWorld(primA.Base().Object, primB.Base().Object)

	bufA := &bytes.Buffer{}
	simA := simulator.New(mustParse(t, srcA), primA, bufA)
	simA.World = world
	primA.Base().Scripts = []*simulator.Sim{simA}

	bufB := &bytes.Buffer{}
	simB := simulator.New(mustParse(t, srcB), primB, bufB)
	simB.World = world
	primB.Base().Scripts = []*simulator.Sim{simB}

	return &worldSim{simA: simA, simB: simB, bufA: bufA, bufB: bufB, primA: primA}
}

// -- Math builtins ----------------------------------------------------------

func TestMathBuiltins(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{
			"llAbs_positive",
			`default { state_entry() { llOwnerSay((string)llAbs(7)); } }`,
			"7",
		},
		{
			"llAbs_negative",
			`default { state_entry() { llOwnerSay((string)llAbs(-5)); } }`,
			"5",
		},
		{
			// Store in variable to force runtime formatting (not compile-time folding).
			"llFabs_negative",
			`default { state_entry() { float r = llFabs(-3.5); llOwnerSay((string)r); } }`,
			"3.500000",
		},
		{
			// Use a variable argument to prevent compile-time constant folding.
			"llSqrt",
			`default { state_entry() { float x = 4.0; float r = llSqrt(x); llOwnerSay((string)r); } }`,
			"2.000000",
		},
		{
			"llPow",
			`default { state_entry() { float b = 2.0; float r = llPow(b, 3.0); llOwnerSay((string)r); } }`,
			"8.000000",
		},
		{
			"llFloor_positive",
			`default { state_entry() { llOwnerSay((string)llFloor(2.9)); } }`,
			"2",
		},
		{
			"llFloor_negative",
			`default { state_entry() { llOwnerSay((string)llFloor(-1.1)); } }`,
			"-2",
		},
		{
			"llCeil_positive",
			`default { state_entry() { llOwnerSay((string)llCeil(2.1)); } }`,
			"3",
		},
		{
			"llCeil_negative",
			`default { state_entry() { llOwnerSay((string)llCeil(-2.9)); } }`,
			"-2",
		},
		{
			"llRound_down",
			`default { state_entry() { llOwnerSay((string)llRound(2.4)); } }`,
			"2",
		},
		{
			"llRound_up",
			`default { state_entry() { llOwnerSay((string)llRound(2.5)); } }`,
			"3",
		},
		{
			"llLog_one",
			`default { state_entry() { float x = 1.0; float r = llLog(x); llOwnerSay((string)r); } }`,
			"0.000000",
		},
		{
			"llModPow",
			`default { state_entry() { llOwnerSay((string)llModPow(2, 10, 1000)); } }`,
			"24",
		},
		{
			"llModPow_zero_mod",
			`default { state_entry() { llOwnerSay((string)llModPow(2, 10, 0)); } }`,
			"0",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := runScript(t, tc.src)
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestTrigBuiltins(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{
			"llSin_zero",
			`default { state_entry() { float x = 0.0; float r = llSin(x); llOwnerSay((string)r); } }`,
			"0.000000",
		},
		{
			"llCos_zero",
			`default { state_entry() { float x = 0.0; float r = llCos(x); llOwnerSay((string)r); } }`,
			"1.000000",
		},
		{
			"llTan_zero",
			`default { state_entry() { float x = 0.0; float r = llTan(x); llOwnerSay((string)r); } }`,
			"0.000000",
		},
		{
			"llAsin_zero",
			`default { state_entry() { float x = 0.0; float r = llAsin(x); llOwnerSay((string)r); } }`,
			"0.000000",
		},
		{
			"llAcos_one",
			`default { state_entry() { float x = 1.0; float r = llAcos(x); llOwnerSay((string)r); } }`,
			"0.000000",
		},
		{
			"llAtan2_zero",
			`default { state_entry() { float x = 0.0; float y = 1.0; float r = llAtan2(x, y); llOwnerSay((string)r); } }`,
			"0.000000",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := runScript(t, tc.src)
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// -- String builtins --------------------------------------------------------

func TestStringBuiltins(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{
			"llStringLength_ascii",
			`default { state_entry() { llOwnerSay((string)llStringLength("hello")); } }`,
			"5",
		},
		{
			"llStringLength_empty",
			`default { state_entry() { llOwnerSay((string)llStringLength("")); } }`,
			"0",
		},
		{
			"llGetSubString_middle",
			`default { state_entry() { llOwnerSay(llGetSubString("hello", 1, 3)); } }`,
			"ell",
		},
		{
			"llGetSubString_full",
			`default { state_entry() { llOwnerSay(llGetSubString("hello", 0, 4)); } }`,
			"hello",
		},
		{
			"llDeleteSubString_middle",
			`default { state_entry() { llOwnerSay(llDeleteSubString("hello", 1, 3)); } }`,
			"ho",
		},
		{
			"llInsertString_middle",
			`default { state_entry() { llOwnerSay(llInsertString("helo", 3, "l")); } }`,
			"hello",
		},
		{
			"llInsertString_start",
			`default { state_entry() { llOwnerSay(llInsertString("world", 0, "hello ")); } }`,
			"hello world",
		},
		{
			"llSubStringIndex_found",
			`default { state_entry() { llOwnerSay((string)llSubStringIndex("hello world", "world")); } }`,
			"6",
		},
		{
			"llSubStringIndex_not_found",
			`default { state_entry() { llOwnerSay((string)llSubStringIndex("hello", "xyz")); } }`,
			"-1",
		},
		{
			"llToUpper",
			`default { state_entry() { llOwnerSay(llToUpper("hello")); } }`,
			"HELLO",
		},
		{
			"llToLower",
			`default { state_entry() { llOwnerSay(llToLower("HELLO")); } }`,
			"hello",
		},
		{
			"llStringTrim_both",
			`default { state_entry() { llOwnerSay(llStringTrim("  hi  ", 3)); } }`,
			"hi",
		},
		{
			// Wrap in "|" so runScript's TrimSpace does not strip the trailing spaces.
			"llStringTrim_head",
			`default { state_entry() { llOwnerSay("|" + llStringTrim("  hi  ", 1) + "|"); } }`,
			"|hi  |",
		},
		{
			"llStringTrim_tail",
			`default { state_entry() { llOwnerSay("|" + llStringTrim("  hi  ", 2) + "|"); } }`,
			"|  hi|",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := runScript(t, tc.src)
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestBase64RoundTrip(t *testing.T) {
	src := `default { state_entry() {
		string enc = llStringToBase64("hello");
		string dec = llBase64ToString(enc);
		llOwnerSay(enc);
		llOwnerSay(dec);
	} }`
	got := runScript(t, src)
	lines := strings.Split(got, "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d: %q", len(lines), got)
	}
	if lines[0] != "aGVsbG8=" {
		t.Errorf("base64 encode: got %q, want %q", lines[0], "aGVsbG8=")
	}
	if lines[1] != "hello" {
		t.Errorf("base64 decode: got %q, want %q", lines[1], "hello")
	}
}

// -- List builtins ----------------------------------------------------------

func TestListAccess(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{
			"List2String",
			`default { state_entry() { list l = ["a", "b", "c"]; llOwnerSay(llList2String(l, 1)); } }`,
			"b",
		},
		{
			"List2Integer",
			`default { state_entry() { list l = [10, 20, 30]; llOwnerSay((string)llList2Integer(l, 2)); } }`,
			"30",
		},
		{
			"List2Float",
			`default { state_entry() { list l = [1.5, 2.5]; llOwnerSay((string)llList2Float(l, 0)); } }`,
			"1.500000",
		},
		{
			"List2Key",
			`default { state_entry() {
				list l = ["00000000-0000-0000-0000-000000000001"];
				key k = llList2Key(l, 0);
				llOwnerSay((string)k);
			} }`,
			"00000000-0000-0000-0000-000000000001",
		},
		{
			"List2String_negative_index",
			`default { state_entry() { list l = ["x", "y", "z"]; llOwnerSay(llList2String(l, -1)); } }`,
			"z",
		},
		{
			"List2String_oob",
			`default { state_entry() { list l = ["a"]; llOwnerSay("|" + llList2String(l, _new_integer(5)) + "|"); } }`,
			"||",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := runScript(t, tc.src)
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestListOperations(t *testing.T) {
	t.Run("llList2List", func(t *testing.T) {
		src := `default { state_entry() {
			list l = [10, 20, 30, 40];
			list s = llList2List(l, 1, 2);
			llOwnerSay(llDumpList2String(s, ","));
		} }`
		got := runScript(t, src)
		if got != "20,30" {
			t.Errorf("got %q, want %q", got, "20,30")
		}
	})

	t.Run("llDeleteSubList", func(t *testing.T) {
		src := `default { state_entry() {
			list l = [1, 2, 3, 4, 5];
			list r = llDeleteSubList(l, 1, 3);
			llOwnerSay(llDumpList2String(r, ","));
		} }`
		got := runScript(t, src)
		if got != "1,5" {
			t.Errorf("got %q, want %q", got, "1,5")
		}
	})

	t.Run("llListReplaceList", func(t *testing.T) {
		src := `default { state_entry() {
			list l = [1, 2, 3, 4];
			list r = llListReplaceList(l, [9, 9], 1, 2);
			llOwnerSay(llDumpList2String(r, ","));
		} }`
		got := runScript(t, src)
		if got != "1,9,9,4" {
			t.Errorf("got %q, want %q", got, "1,9,9,4")
		}
	})

	t.Run("llListInsertList", func(t *testing.T) {
		src := `default { state_entry() {
			list l = [1, 2, 3];
			list r = llListInsertList(l, [9, 9], 1);
			llOwnerSay(llDumpList2String(r, ","));
		} }`
		got := runScript(t, src)
		if got != "1,9,9,2,3" {
			t.Errorf("got %q, want %q", got, "1,9,9,2,3")
		}
	})

	t.Run("llListFindList_found", func(t *testing.T) {
		src := `default { state_entry() {
			list l = [1, 2, 3, 4];
			llOwnerSay((string)llListFindList(l, [2, 3]));
		} }`
		got := runScript(t, src)
		if got != "1" {
			t.Errorf("got %q, want %q", got, "1")
		}
	})

	t.Run("llListFindList_not_found", func(t *testing.T) {
		src := `default { state_entry() {
			list l = [1, 2, 3];
			llOwnerSay((string)llListFindList(l, [5]));
		} }`
		got := runScript(t, src)
		if got != "-1" {
			t.Errorf("got %q, want %q", got, "-1")
		}
	})

	t.Run("llListFindStrided", func(t *testing.T) {
		// Mirrors sl_bench/verify-find-semantics.lsl and verify-find-edges.lsl
		// (probed in-world 2026-06-11); src is a stride-3 list:
		//   0:10 1:11 12   3:20 4:21 5:22   6:30 7:31 8:32
		src := `default { state_entry() {
			list src = [10, 11, 12, 20, 21, 22, 30, 31, 32];
			llOwnerSay((string)llListFindStrided(src, [20], 0, -1, 3));
			llOwnerSay((string)llListFindStrided(src, [30], 0, -1, 3));
			llOwnerSay((string)llListFindStrided(src, [21], 1, -1, 3));
			llOwnerSay((string)llListFindStrided(src, [21], 0, -1, 3));
			llOwnerSay((string)llListFindStrided(src, [32], 2, -1, 3));
			llOwnerSay((string)llListFindStrided(src, [999], 0, -1, 3));
			llOwnerSay((string)llListFindStrided(src, [30], 0, 5, 3));
			llOwnerSay((string)llListFindStrided(src, [20, 21], 0, -1, 3));
			llOwnerSay((string)llListFindStrided(src, [21], 1, 4, 3));
			llOwnerSay((string)llListFindStrided(src, [21], 1, 3, 3));
			llOwnerSay((string)llListFindStrided(src, [30], 0, -3, 3));
			llOwnerSay((string)llListFindStrided(src, [30], 0, -1, 100));
			llOwnerSay((string)llListFindStrided(src, [10], 5, 2, 3));
			llOwnerSay((string)llListFindStrided(src, [], 0, -1, 3));
			list ks = [(key)"abc", 0, (key)"def", 0];
			llOwnerSay((string)llListFindStrided(ks, [(key)"def"], 0, -1, 2));
			llOwnerSay((string)llListFindStrided(ks, ["def"], 0, -1, 2));
		} }`
		want := []string{"3", "6", "4", "-1", "8", "-1", "-1", "3", "4", "-1", "6", "-1", "-1", "0", "2", "-1"}
		got := strings.Split(runScript(t, src), "\n")
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("got %q, want %q", got, want)
		}
	})

	t.Run("llListFindListNext", func(t *testing.T) {
		// Mirrors sl_bench/verify-find-semantics.lsl and verify-find-edges.lsl
		// (probed in-world 2026-06-11); dup = [5, 7, 5, 7, 5].
		src := `default { state_entry() {
			list dup = [5, 7, 5, 7, 5];
			llOwnerSay((string)llListFindListNext(dup, [5], 0));
			llOwnerSay((string)llListFindListNext(dup, [5], 1));
			llOwnerSay((string)llListFindListNext(dup, [5], 2));
			llOwnerSay((string)llListFindListNext(dup, [5], -1));
			llOwnerSay((string)llListFindListNext(dup, [5], -2));
			llOwnerSay((string)llListFindListNext(dup, [5], 3));
			llOwnerSay((string)llListFindListNext(dup, [7, 5], 0));
			llOwnerSay((string)llListFindListNext(dup, [7, 5], 1));
			llOwnerSay((string)llListFindListNext(dup, [5], 4));
			llOwnerSay((string)llListFindListNext(dup, [5], -3));
			llOwnerSay((string)llListFindListNext(dup, [5], -4));
			llOwnerSay((string)llListFindListNext(dup, [99], 0));
			llOwnerSay((string)llListFindListNext(dup, [99], -1));
			llOwnerSay((string)llListFindListNext(dup, [], 0));
		} }`
		want := []string{"0", "2", "4", "4", "2", "5", "1", "3", "5", "0", "5", "-1", "-1", "0"}
		got := strings.Split(runScript(t, src), "\n")
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("got %q, want %q", got, want)
		}
	})

	t.Run("llDumpList2String", func(t *testing.T) {
		src := `default { state_entry() {
			list l = [1, 2, 3];
			llOwnerSay(llDumpList2String(l, "|"));
		} }`
		got := runScript(t, src)
		if got != "1|2|3" {
			t.Errorf("got %q, want %q", got, "1|2|3")
		}
	})

	t.Run("llList2CSV", func(t *testing.T) {
		src := `default { state_entry() {
			list l = [1, 2, 3];
			llOwnerSay(llList2CSV(l));
		} }`
		got := runScript(t, src)
		if got != "1, 2, 3" {
			t.Errorf("got %q, want %q", got, "1, 2, 3")
		}
	})

	t.Run("llCSV2List", func(t *testing.T) {
		src := `default { state_entry() {
			list l = llCSV2List("a, b, c");
			llOwnerSay((string)llGetListLength(l));
			llOwnerSay(llList2String(l, 1));
		} }`
		got := runScript(t, src)
		lines := strings.Split(got, "\n")
		if len(lines) != 2 || lines[0] != "3" || lines[1] != "b" {
			t.Errorf("got %q, want \"3\\nb\"", got)
		}
	})

	t.Run("llParseString2List", func(t *testing.T) {
		src := `default { state_entry() {
			list l = llParseString2List("a:b:c", [":"], []);
			llOwnerSay((string)llGetListLength(l));
			llOwnerSay(llList2String(l, 2));
		} }`
		got := runScript(t, src)
		lines := strings.Split(got, "\n")
		if len(lines) != 2 || lines[0] != "3" || lines[1] != "c" {
			t.Errorf("got %q, want \"3\\nc\"", got)
		}
	})
}

func TestListSort(t *testing.T) {
	t.Run("ascending", func(t *testing.T) {
		src := `default { state_entry() {
			list l = [3, 1, 2];
			list s = llListSort(l, 1, TRUE);
			llOwnerSay(llDumpList2String(s, ","));
		} }`
		got := runScript(t, src)
		if got != "1,2,3" {
			t.Errorf("got %q, want %q", got, "1,2,3")
		}
	})

	t.Run("descending", func(t *testing.T) {
		src := `default { state_entry() {
			list l = [3, 1, 2];
			list s = llListSort(l, 1, FALSE);
			llOwnerSay(llDumpList2String(s, ","));
		} }`
		got := runScript(t, src)
		if got != "3,2,1" {
			t.Errorf("got %q, want %q", got, "3,2,1")
		}
	})

	t.Run("stride_2", func(t *testing.T) {
		// Pairs sorted by first element ascending
		src := `default { state_entry() {
			list l = [3, "three", 1, "one", 2, "two"];
			list s = llListSort(l, 2, TRUE);
			llOwnerSay(llDumpList2String(s, ","));
		} }`
		got := runScript(t, src)
		if got != "1,one,2,two,3,three" {
			t.Errorf("got %q, want %q", got, "1,one,2,two,3,three")
		}
	})
}

func TestGetListEntryType(t *testing.T) {
	src := `default { state_entry() {
		list l = [1, 2.5, "hi", <1,2,3>, <0,0,0,1>];
		llOwnerSay((string)llGetListEntryType(l, 0));
		llOwnerSay((string)llGetListEntryType(l, 1));
		llOwnerSay((string)llGetListEntryType(l, 2));
		llOwnerSay((string)llGetListEntryType(l, 3));
		llOwnerSay((string)llGetListEntryType(l, 4));
		llOwnerSay((string)llGetListEntryType(l, 9));
	} }`
	got := runScript(t, src)
	lines := strings.Split(got, "\n")
	if len(lines) != 6 {
		t.Fatalf("expected 6 lines, got %d: %q", len(lines), got)
	}
	want := []string{"1", "2", "3", "5", "6", "0"} // int, float, string, vector, rotation, invalid
	for i, w := range want {
		if lines[i] != w {
			t.Errorf("line %d: got %q, want %q", i, lines[i], w)
		}
	}
}

// -- Object property builtins -----------------------------------------------

func TestObjectProperties(t *testing.T) {
	t.Run("name_and_desc", func(t *testing.T) {
		src := `default { state_entry() {
			llSetObjectName("TestPrim");
			llSetObjectDesc("A prim");
			llOwnerSay(llGetObjectName());
			llOwnerSay(llGetObjectDesc());
		} }`
		got := runScript(t, src)
		lines := strings.Split(got, "\n")
		if len(lines) != 2 || lines[0] != "TestPrim" || lines[1] != "A prim" {
			t.Errorf("got %q", got)
		}
	})

	t.Run("number_of_prims_single", func(t *testing.T) {
		src := `default { state_entry() { llOwnerSay((string)llGetNumberOfPrims()); } }`
		got := runScript(t, src)
		if got != "1" {
			t.Errorf("got %q, want %q", got, "1")
		}
	})

	t.Run("pos_and_rot", func(t *testing.T) {
		src := `default { state_entry() {
			llSetPos(<1.0, 2.0, 3.0>);
			vector p = llGetPos();
			llOwnerSay((string)p.x);
			llOwnerSay((string)p.y);
			llOwnerSay((string)p.z);
		} }`
		got := runScript(t, src)
		lines := strings.Split(got, "\n")
		if len(lines) != 3 || lines[0] != "1.000000" || lines[1] != "2.000000" || lines[2] != "3.000000" {
			t.Errorf("got %q", got)
		}
	})

	t.Run("scale", func(t *testing.T) {
		src := `default { state_entry() {
			llSetScale(<2.0, 3.0, 4.0>);
			vector s = llGetScale();
			llOwnerSay((string)s.x);
		} }`
		got := runScript(t, src)
		if got != "2.000000" {
			t.Errorf("got %q, want %q", got, "2.000000")
		}
	})

	t.Run("owner_is_uuid", func(t *testing.T) {
		// Owner UUID should be non-empty and contain dashes (UUID format).
		src := `default { state_entry() {
			key o = llGetOwner();
			integer idx = llSubStringIndex((string)o, "-");
			if (idx >= 0) { llOwnerSay("1"); } else { llOwnerSay("0"); }
		} }`
		got := runScript(t, src)
		if got != "1" {
			t.Errorf("got %q, want %q", got, "1")
		}
	})

	t.Run("number_of_prims_multi", func(t *testing.T) {
		// Build a two-prim object and check llGetNumberOfPrims returns 2
		root := &simulator.Box{PrimBase: &simulator.PrimBase{
			UUID:  simulator.NewUUID(),
			Owner: simulator.NullKey,
			Name:  "Root",
		}}
		child := &simulator.Box{PrimBase: &simulator.PrimBase{
			UUID:  simulator.NewUUID(),
			Owner: simulator.NullKey,
			Name:  "Child",
		}}
		obj := &simulator.Object{Prims: []simulator.Prim{root, child}}
		root.Object = obj
		child.Object = obj

		result := lslParse("test", []byte(`default { state_entry() {
			llOwnerSay((string)llGetNumberOfPrims());
		} }`))
		if result.Fatal || result.Script == nil || result.Script.Failed {
			t.Fatal("parse failed")
		}
		var buf bytes.Buffer
		sim := simulator.New(result.Script, root, &buf)
		sim.Drain("default")
		got := strings.TrimSpace(buf.String())
		if got != "2" {
			t.Errorf("got %q, want %q", got, "2")
		}
	})
}

// -- Channel output ---------------------------------------------------------

func TestSayChannel0Stdout(t *testing.T) {
	// llSay on channel 0 prints to the output buffer.
	src := `default { state_entry() { llSay(0, "public"); } }`
	got := runScript(t, src)
	if got != "public" {
		t.Errorf("got %q, want %q", got, "public")
	}
}

func TestSayChannelNonzeroNoStdout(t *testing.T) {
	// llSay on a non-zero channel does NOT print to the output buffer.
	src := `default { state_entry() { llSay(7, "private"); } }`
	got := runScript(t, src)
	if got != "" {
		t.Errorf("expected empty output for non-zero channel, got %q", got)
	}
}

func TestWhisperChannel0Stdout(t *testing.T) {
	src := `default { state_entry() { llWhisper(0, "whisper"); } }`
	got := runScript(t, src)
	if got != "whisper" {
		t.Errorf("got %q, want %q", got, "whisper")
	}
}

func TestShoutChannel0Stdout(t *testing.T) {
	src := `default { state_entry() { llShout(0, "shout"); } }`
	got := runScript(t, src)
	if got != "shout" {
		t.Errorf("got %q, want %q", got, "shout")
	}
}

// -- Listen system ----------------------------------------------------------

const listenRecvSrc = `default {
	state_entry() { llListen(1, "", "", ""); }
	listen(integer ch, string name, key id, string msg) {
		llOwnerSay("recv:" + msg);
	}
}`

func TestListenBasic(t *testing.T) {
	// Script B says on channel 1, Script A's listener fires.
	srcB := `default { state_entry() { llSay(1, "hello"); } }`
	w := buildWorldSim(t, listenRecvSrc, srcB)
	w.simA.Drain("default") // registers listener
	w.simB.Drain("default") // says "hello" -> enqueues listen in A
	w.simA.DrainPending()   // processes listen event

	got := strings.TrimSpace(w.bufA.String())
	if got != "recv:hello" {
		t.Errorf("got %q, want %q", got, "recv:hello")
	}
}

func TestListenChannelFilter(t *testing.T) {
	// Script B says on channel 2, but A listens on channel 1 -- no delivery.
	srcB := `default { state_entry() { llSay(2, "hello"); } }`
	w := buildWorldSim(t, listenRecvSrc, srcB)
	w.simA.Drain("default")
	w.simB.Drain("default")
	w.simA.DrainPending()

	got := strings.TrimSpace(w.bufA.String())
	if got != "" {
		t.Errorf("expected no delivery for wrong channel, got %q", got)
	}
}

func TestListenMsgFilter(t *testing.T) {
	// Listener registers with a specific message filter.
	srcA := `default {
		state_entry() { llListen(1, "", "", "match"); }
		listen(integer ch, string name, key id, string msg) {
			llOwnerSay("recv:" + msg);
		}
	}`
	srcBMatch := `default { state_entry() { llSay(1, "match"); } }`
	srcBNoMatch := `default { state_entry() { llSay(1, "other"); } }`

	t.Run("matching_message", func(t *testing.T) {
		w := buildWorldSim(t, srcA, srcBMatch)
		w.simA.Drain("default")
		w.simB.Drain("default")
		w.simA.DrainPending()

		if !strings.Contains(w.bufA.String(), "recv:match") {
			t.Errorf("expected recv:match, got %q", w.bufA.String())
		}
	})

	t.Run("non_matching_message", func(t *testing.T) {
		w := buildWorldSim(t, srcA, srcBNoMatch)
		w.simA.Drain("default")
		w.simB.Drain("default")
		w.simA.DrainPending()

		if strings.Contains(w.bufA.String(), "recv:") {
			t.Errorf("expected no delivery for non-matching message, got %q", w.bufA.String())
		}
	})
}

func TestListenRemove(t *testing.T) {
	// Script A registers and immediately removes the listener -- no delivery.
	srcA := `integer h; default {
		state_entry() {
			h = llListen(1, "", "", "");
			llListenRemove(h);
		}
		listen(integer ch, string name, key id, string msg) {
			llOwnerSay("recv:" + msg);
		}
	}`
	srcB := `default { state_entry() { llSay(1, "hello"); } }`

	w := buildWorldSim(t, srcA, srcB)
	w.simA.Drain("default") // registers then removes listener
	w.simB.Drain("default") // sends say -- should not deliver
	w.simA.DrainPending()

	got := strings.TrimSpace(w.bufA.String())
	if got != "" {
		t.Errorf("expected no delivery after llListenRemove, got %q", got)
	}
}

func TestListenControl(t *testing.T) {
	t.Run("disable_prevents_delivery", func(t *testing.T) {
		// Register and then disable -- should not receive.
		srcA := `integer h; default {
			state_entry() {
				h = llListen(1, "", "", "");
				llListenControl(h, FALSE);
			}
			listen(integer ch, string name, key id, string msg) {
				llOwnerSay("recv:" + msg);
			}
		}`
		srcB := `default { state_entry() { llSay(1, "hello"); } }`

		w := buildWorldSim(t, srcA, srcB)
		w.simA.Drain("default")
		w.simB.Drain("default")
		w.simA.DrainPending()

		if strings.Contains(w.bufA.String(), "recv:") {
			t.Errorf("expected no delivery when listener disabled, got %q", w.bufA.String())
		}
	})

	t.Run("reenable_restores_delivery", func(t *testing.T) {
		// Disable then re-enable -- should receive.
		srcA := `integer h; default {
			state_entry() {
				h = llListen(1, "", "", "");
				llListenControl(h, FALSE);
				llListenControl(h, TRUE);
			}
			listen(integer ch, string name, key id, string msg) {
				llOwnerSay("recv:" + msg);
			}
		}`
		srcB := `default { state_entry() { llSay(1, "hello"); } }`

		w := buildWorldSim(t, srcA, srcB)
		w.simA.Drain("default")
		w.simB.Drain("default")
		w.simA.DrainPending()

		if !strings.Contains(w.bufA.String(), "recv:hello") {
			t.Errorf("expected delivery after re-enable, got %q", w.bufA.String())
		}
	})
}

func TestListenLimit(t *testing.T) {
	// The 66th llListen call (when 65 are already registered) triggers
	// "Too Many Listeners" and stops the script.
	src := `default { state_entry() {
		integer i;
		for (i = 0; i <= 65; i++) { llListen(i, "", "", ""); }
		llOwnerSay("should_not_reach");
	} }`
	got := runScript(t, src)
	if !strings.Contains(got, "Too Many Listeners") {
		t.Errorf("expected 'Too Many Listeners' in output, got %q", got)
	}
	if strings.Contains(got, "should_not_reach") {
		t.Error("script should have stopped before the final llOwnerSay")
	}
}

func TestListenControlNoFreeSlot(t *testing.T) {
	// llListenControl does not free a slot; 65 listeners registered then one
	// disabled still occupies a slot, so the 66th llListen should fail.
	src := `default { state_entry() {
		integer h = llListen(0, "", "", "");
		integer i;
		for (i = 1; i < 65; i++) { llListen(i, "", "", ""); }
		llListenControl(h, FALSE);
		llListen(100, "", "", "");
		llOwnerSay("should_not_reach");
	} }`
	got := runScript(t, src)
	if !strings.Contains(got, "Too Many Listeners") {
		t.Errorf("expected 'Too Many Listeners', got %q", got)
	}
}

// -- Broadcast range --------------------------------------------------------

func TestBroadcastRange(t *testing.T) {
	// Script A listens on channel 0; positions control whether it hears B.
	srcA := `default {
		state_entry() { llListen(0, "", "", ""); }
		listen(integer ch, string name, key id, string msg) {
			llOwnerSay("recv");
		}
	}`

	t.Run("llSay_within_20m", func(t *testing.T) {
		// 15 m away -- within llSay range of 20 m.
		srcB := `default { state_entry() { llSay(0, "hi"); } }`
		w := buildWorldSim(t, srcA, srcB)
		// B is 15 m from A (which is at origin).
		w.simB.Prim.Pos = simulator.Vector{15, 0, 0}
		w.simA.Drain("default")
		w.simB.Drain("default")
		w.simA.DrainPending()

		if !strings.Contains(w.bufA.String(), "recv") {
			t.Errorf("expected delivery within llSay range, got %q", w.bufA.String())
		}
	})

	t.Run("llSay_outside_20m", func(t *testing.T) {
		// 25 m away -- outside llSay range.
		srcB := `default { state_entry() { llSay(0, "hi"); } }`
		w := buildWorldSim(t, srcA, srcB)
		w.simB.Prim.Pos = simulator.Vector{25, 0, 0}
		w.simA.Drain("default")
		w.simB.Drain("default")
		w.simA.DrainPending()

		if strings.Contains(w.bufA.String(), "recv") {
			t.Errorf("expected no delivery outside llSay range, got %q", w.bufA.String())
		}
	})

	t.Run("llWhisper_within_10m", func(t *testing.T) {
		// 8 m away -- within llWhisper range of 10 m.
		srcB := `default { state_entry() { llWhisper(0, "quiet"); } }`
		w := buildWorldSim(t, srcA, srcB)
		w.simB.Prim.Pos = simulator.Vector{8, 0, 0}
		w.simA.Drain("default")
		w.simB.Drain("default")
		w.simA.DrainPending()

		if !strings.Contains(w.bufA.String(), "recv") {
			t.Errorf("expected delivery within llWhisper range, got %q", w.bufA.String())
		}
	})

	t.Run("llWhisper_outside_10m", func(t *testing.T) {
		// 15 m away -- outside llWhisper range.
		srcB := `default { state_entry() { llWhisper(0, "quiet"); } }`
		w := buildWorldSim(t, srcA, srcB)
		w.simB.Prim.Pos = simulator.Vector{15, 0, 0}
		w.simA.Drain("default")
		w.simB.Drain("default")
		w.simA.DrainPending()

		if strings.Contains(w.bufA.String(), "recv") {
			t.Errorf("expected no delivery outside llWhisper range, got %q", w.bufA.String())
		}
	})

	t.Run("llShout_within_100m", func(t *testing.T) {
		// 80 m away -- outside llSay range but within llShout range of 100 m.
		srcB := `default { state_entry() { llShout(0, "loud"); } }`
		w := buildWorldSim(t, srcA, srcB)
		w.simB.Prim.Pos = simulator.Vector{80, 0, 0}
		w.simA.Drain("default")
		w.simB.Drain("default")
		w.simA.DrainPending()

		if !strings.Contains(w.bufA.String(), "recv") {
			t.Errorf("expected delivery within llShout range, got %q", w.bufA.String())
		}
	})

	t.Run("llShout_outside_100m", func(t *testing.T) {
		// 110 m away -- outside llShout range.
		srcB := `default { state_entry() { llShout(0, "loud"); } }`
		w := buildWorldSim(t, srcA, srcB)
		w.simB.Prim.Pos = simulator.Vector{110, 0, 0}
		w.simA.Drain("default")
		w.simB.Drain("default")
		w.simA.DrainPending()

		if strings.Contains(w.bufA.String(), "recv") {
			t.Errorf("expected no delivery outside llShout range, got %q", w.bufA.String())
		}
	})
}

func TestRegionSayUnlimited(t *testing.T) {
	// llRegionSay delivers regardless of distance.
	srcA := `default {
		state_entry() { llListen(0, "", "", ""); }
		listen(integer ch, string name, key id, string msg) {
			llOwnerSay("recv");
		}
	}`
	srcB := `default { state_entry() { llRegionSay(0, "region"); } }`

	w := buildWorldSim(t, srcA, srcB)
	// Place B far away -- 500 m -- well outside llShout range.
	w.simB.Prim.Pos = simulator.Vector{500, 0, 0}
	w.simA.Drain("default")
	w.simB.Drain("default")
	w.simA.DrainPending()

	if !strings.Contains(w.bufA.String(), "recv") {
		t.Errorf("llRegionSay should deliver at any distance, got %q", w.bufA.String())
	}
}

func TestRegionSayTo(t *testing.T) {
	// llRegionSayTo delivers only to the prim with the matching UUID.
	srcReceiver := `default {
		state_entry() { llListen(1, "", "", ""); }
		listen(integer ch, string name, key id, string msg) {
			llOwnerSay("recv:" + msg);
		}
	}`
	srcBystander := `default {
		state_entry() { llListen(1, "", "", ""); }
		listen(integer ch, string name, key id, string msg) {
			llOwnerSay("bystander_recv");
		}
	}`

	primReceiver := simulator.DefaultObject()
	primBystander := simulator.DefaultObject()

	// Place all at origin -- SayTo should still be UUID-targeted only.
	world := simulator.NewWorld(primReceiver.Base().Object, primBystander.Base().Object)

	bufReceiver := &bytes.Buffer{}
	simReceiver := simulator.New(mustParse(t, srcReceiver), primReceiver, bufReceiver)
	simReceiver.World = world
	primReceiver.Base().Scripts = []*simulator.Sim{simReceiver}

	bufBystander := &bytes.Buffer{}
	simBystander := simulator.New(mustParse(t, srcBystander), primBystander, bufBystander)
	simBystander.World = world
	primBystander.Base().Scripts = []*simulator.Sim{simBystander}

	// Build sender script targeting the receiver by UUID.
	targetUUID := primReceiver.Base().UUID
	srcSender := `default { state_entry() { llRegionSayTo("` + targetUUID + `", 1, "direct"); } }`

	bufSender := &bytes.Buffer{}
	simSender := simulator.New(mustParse(t, srcSender), simulator.DefaultObject(), bufSender)
	simSender.World = world

	simReceiver.Drain("default")
	simBystander.Drain("default")
	simSender.Drain("default")
	simReceiver.DrainPending()
	simBystander.DrainPending()

	if !strings.Contains(bufReceiver.String(), "recv:direct") {
		t.Errorf("targeted prim should receive message, got %q", bufReceiver.String())
	}
	if strings.Contains(bufBystander.String(), "bystander_recv") {
		t.Errorf("non-targeted prim should not receive message, got %q", bufBystander.String())
	}
}

func TestSenderExcluded(t *testing.T) {
	// A prim calling llSay should not receive its own message.
	srcA := `default {
		state_entry() {
			llListen(0, "", "", "");
			llSay(0, "echo");
		}
		listen(integer ch, string name, key id, string msg) {
			llOwnerSay("self_recv");
		}
	}`
	// Use a single-prim world -- no other prims to receive.
	result := lslParse("test", []byte(srcA))
	if result.Fatal || result.Script == nil || result.Script.Failed {
		t.Fatal("parse failed")
	}
	prim := simulator.DefaultObject()
	var buf bytes.Buffer
	sim := simulator.New(result.Script, prim, &buf)
	prim.Base().Scripts = []*simulator.Sim{sim}
	sim.World = simulator.NewWorld(prim.Base().Object)
	sim.Drain("default")
	sim.DrainPending()

	if strings.Contains(buf.String(), "self_recv") {
		t.Errorf("prim should not receive its own llSay, got %q", buf.String())
	}
}

// -- llMessageLinked ----------------------------------------------------------

// linkedPair holds a 2-prim object (root=link1, child=link2) each with a script.
type linkedPair struct {
	rootSim, childSim *simulator.Sim
	rootBuf, childBuf *bytes.Buffer
}

// buildLinkedPair creates a 2-prim object where root runs rootSrc and child
// runs childSrc.  Both scripts are primed (state_entry has run) before the
// function returns.
func buildLinkedPair(t *testing.T, rootSrc, childSrc string) *linkedPair {
	t.Helper()
	root := &simulator.Box{PrimBase: &simulator.PrimBase{UUID: simulator.NewUUID(), Name: "Root"}}
	child := &simulator.Box{PrimBase: &simulator.PrimBase{UUID: simulator.NewUUID(), Name: "Child"}}
	obj := &simulator.Object{Prims: []simulator.Prim{root, child}}
	root.Object = obj
	child.Object = obj

	rootBuf := &bytes.Buffer{}
	rootSim := simulator.New(mustParse(t, rootSrc), root, rootBuf)
	root.Scripts = []*simulator.Sim{rootSim}

	childBuf := &bytes.Buffer{}
	childSim := simulator.New(mustParse(t, childSrc), child, childBuf)
	child.Scripts = []*simulator.Sim{childSim}

	// Prime both sims: run state_entry so s.state is set and handlers registered.
	rootSim.Drain("default")
	childSim.Drain("default")

	return &linkedPair{rootSim: rootSim, childSim: childSim, rootBuf: rootBuf, childBuf: childBuf}
}

// triggerLinked calls llMessageLinked via a fresh state_entry event on root,
// then drains pending events on both sims.
func triggerLinked(w *linkedPair) {
	w.rootSim.EnqueueEvent("state_entry")
	w.rootSim.DrainPending()
	w.childSim.DrainPending()
}

const (
	// senderSrc is the root prim's script.  The LINKCONST placeholder is
	// replaced per test with the actual constant.
	senderWithHandler = `default {
		state_entry() { llMessageLinked(%s, 0, "msg", ""); }
		link_message(integer sn, integer n, string s, key id) { llOwnerSay("root_got"); }
	}`

	receiverSrc = `default {
		state_entry() {}
		link_message(integer sn, integer n, string s, key id) { llOwnerSay("child_got"); }
	}`

	noHandlerSrc = `default { state_entry() {} }`
)

func TestMessageLinked_routing(t *testing.T) {
	tests := []struct {
		name      string
		linkConst string
		rootGets  bool
		childGets bool
	}{
		{"LINK_THIS", "LINK_THIS", true, false},
		{"LINK_SET", "LINK_SET", true, true},
		{"LINK_ALL_CHILDREN", "LINK_ALL_CHILDREN", false, true},
		{"LINK_ALL_OTHERS", "LINK_ALL_OTHERS", false, true}, // root is sender
		{"specific_child", "2", false, true},
		{"specific_root", "1", true, false},
		{"invalid_link", "99", false, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rootSrc := "default {\n\t\t\tstate_entry() { llMessageLinked(" + tc.linkConst + `, 0, "msg", ""); }
			link_message(integer sn, integer n, string s, key id) { llOwnerSay("root_got"); }
		}`
			w := buildLinkedPair(t, rootSrc, receiverSrc)
			triggerLinked(w)

			rootGot := strings.Contains(w.rootBuf.String(), "root_got")
			childGot := strings.Contains(w.childBuf.String(), "child_got")

			if rootGot != tc.rootGets {
				t.Errorf("root: got=%v, want=%v (output: %q)", rootGot, tc.rootGets, w.rootBuf.String())
			}
			if childGot != tc.childGets {
				t.Errorf("child: got=%v, want=%v (output: %q)", childGot, tc.childGets, w.childBuf.String())
			}
		})
	}
}

// TestMessageLinked_senderNum verifies the sender_num argument in the
// link_message event is the sender's link number (root = 1, child = 2).
func TestMessageLinked_senderNum(t *testing.T) {
	// Root (link 1) sends to child (link 2).  Child records the sender_num.
	rootSrc := `default {
		state_entry() { llMessageLinked(2, 0, "", ""); }
	}`
	childSrc := `default {
		state_entry() {}
		link_message(integer sn, integer n, string s, key id) { llOwnerSay((string)sn); }
	}`
	w := buildLinkedPair(t, rootSrc, childSrc)
	triggerLinked(w)

	if !strings.Contains(w.childBuf.String(), "1") {
		t.Errorf("sender_num should be 1 (root); child output: %q", w.childBuf.String())
	}
}

// TestMessageLinked_noHandler verifies that a prim without a link_message
// handler does not receive the event.
func TestMessageLinked_noHandler(t *testing.T) {
	rootSrc := `default {
		state_entry() { llMessageLinked(LINK_SET, 0, "msg", ""); }
	}`
	w := buildLinkedPair(t, rootSrc, noHandlerSrc)
	triggerLinked(w)

	// Neither prim has a link_message handler, so nothing should be enqueued.
	if w.childBuf.Len() != 0 {
		t.Errorf("child without handler should produce no output; got %q", w.childBuf.String())
	}
}

// -- LinksetData builtins ---------------------------------------------------

func TestLinksetDataWriteRead(t *testing.T) {
	src := `default { state_entry() {
		llLinksetDataWrite("key1", "val1");
		llOwnerSay(llLinksetDataRead("key1"));
	} }`
	got := runScript(t, src)
	if got != "val1" {
		t.Errorf("got %q, want %q", got, "val1")
	}
}

func TestLinksetDataReadMissing(t *testing.T) {
	src := `default { state_entry() {
		string v = llLinksetDataRead("nokey");
		llOwnerSay("'" + v + "'");
	} }`
	got := runScript(t, src)
	if got != "''" {
		t.Errorf("got %q, want empty string", got)
	}
}

func TestLinksetDataWriteEmptyDeletes(t *testing.T) {
	src := `default { state_entry() {
		llLinksetDataWrite("k", "v");
		llLinksetDataWrite("k", "");
		string v = llLinksetDataRead("k");
		llOwnerSay((string)llLinksetDataCountKeys() + ":" + v);
	} }`
	got := runScript(t, src)
	if got != "0:" {
		t.Errorf("got %q, want %q", got, "0:")
	}
}

func TestLinksetDataWriteProtectedRead(t *testing.T) {
	src := `default { state_entry() {
		llLinksetDataWriteProtected("pk", "secret", "pass123");
		string good = llLinksetDataReadProtected("pk", "pass123");
		string bad  = llLinksetDataRead("pk");
		llOwnerSay(good + ":" + bad);
	} }`
	got := runScript(t, src)
	if got != "secret:" {
		t.Errorf("got %q, want %q", got, "secret:")
	}
}

func TestLinksetDataReadProtectedWrongPass(t *testing.T) {
	src := `default { state_entry() {
		llLinksetDataWriteProtected("pk", "secret", "pass123");
		string v = llLinksetDataReadProtected("pk", "wrong");
		llOwnerSay("'" + v + "'");
	} }`
	got := runScript(t, src)
	if got != "''" {
		t.Errorf("got %q, want empty string on wrong pass", got)
	}
}

func TestLinksetDataWriteProtectedError(t *testing.T) {
	// Writing an unprotected value over a protected key should fail.
	src := `default { state_entry() {
		llLinksetDataWriteProtected("k", "v", "secret");
		integer rc = llLinksetDataWrite("k", "new");
		llOwnerSay((string)rc);
	} }`
	got := runScript(t, src)
	if got != "3" { // LINKSETDATA_EPROTECTED
		t.Errorf("got %q, want \"3\" (LINKSETDATA_EPROTECTED)", got)
	}
}

func TestLinksetDataDelete(t *testing.T) {
	src := `default { state_entry() {
		llLinksetDataWrite("k", "v");
		llLinksetDataDelete("k");
		llOwnerSay((string)llLinksetDataCountKeys());
	} }`
	got := runScript(t, src)
	if got != "0" {
		t.Errorf("got %q, want %q", got, "0")
	}
}

func TestLinksetDataDeleteProtected(t *testing.T) {
	src := `default { state_entry() {
		llLinksetDataWriteProtected("k", "v", "pw");
		llLinksetDataDeleteProtected("k", "pw");
		llOwnerSay((string)llLinksetDataCountKeys());
	} }`
	got := runScript(t, src)
	if got != "0" {
		t.Errorf("got %q, want %q", got, "0")
	}
}

func TestLinksetDataDeleteProtectedWrongPass(t *testing.T) {
	// Delete with wrong pass should leave the key intact.
	src := `default { state_entry() {
		llLinksetDataWriteProtected("k", "v", "pw");
		llLinksetDataDeleteProtected("k", "wrong");
		llOwnerSay((string)llLinksetDataCountKeys());
	} }`
	got := runScript(t, src)
	if got != "1" {
		t.Errorf("got %q, want %q", got, "1")
	}
}

func TestLinksetDataReset(t *testing.T) {
	src := `default { state_entry() {
		llLinksetDataWrite("a", "1");
		llLinksetDataWrite("b", "2");
		llLinksetDataReset();
		llOwnerSay((string)llLinksetDataCountKeys());
	} }`
	got := runScript(t, src)
	if got != "0" {
		t.Errorf("got %q, want %q", got, "0")
	}
}

func TestLinksetDataCountKeys(t *testing.T) {
	src := `default { state_entry() {
		llLinksetDataWrite("a", "1");
		llLinksetDataWrite("b", "2");
		llLinksetDataWrite("c", "3");
		llOwnerSay((string)llLinksetDataCountKeys());
	} }`
	got := runScript(t, src)
	if got != "3" {
		t.Errorf("got %q, want %q", got, "3")
	}
}

func TestLinksetDataAvailable(t *testing.T) {
	src := `default { state_entry() {
		integer n = llLinksetDataAvailable();
		llOwnerSay((string)(n > 0));
	} }`
	got := runScript(t, src)
	if got != "1" {
		t.Errorf("llLinksetDataAvailable should return positive value, got %q", got)
	}
}

func TestLinksetDataListKeys(t *testing.T) {
	src := `default { state_entry() {
		llLinksetDataWrite("apple", "1");
		llLinksetDataWrite("banana", "2");
		llLinksetDataWrite("cherry", "3");
		list keys = llLinksetDataListKeys(0, 0);
		llOwnerSay(llList2String(keys, 0) + "," + llList2String(keys, 1) + "," + llList2String(keys, 2));
	} }`
	got := runScript(t, src)
	if got != "apple,banana,cherry" {
		t.Errorf("got %q, want %q", got, "apple,banana,cherry")
	}
}

func TestLinksetDataListKeysPaginated(t *testing.T) {
	src := `default { state_entry() {
		llLinksetDataWrite("a", "1");
		llLinksetDataWrite("b", "2");
		llLinksetDataWrite("c", "3");
		list keys = llLinksetDataListKeys(1, 2);
		llOwnerSay((string)llGetListLength(keys) + ":" + llList2String(keys, 0));
	} }`
	got := runScript(t, src)
	if got != "2:b" {
		t.Errorf("got %q, want %q", got, "2:b")
	}
}

func TestLinksetDataCountFound(t *testing.T) {
	src := `default { state_entry() {
		llLinksetDataWrite("foo_a", "1");
		llLinksetDataWrite("foo_b", "2");
		llLinksetDataWrite("bar_c", "3");
		llOwnerSay((string)llLinksetDataCountFound("^foo_"));
	} }`
	got := runScript(t, src)
	if got != "2" {
		t.Errorf("got %q, want %q", got, "2")
	}
}

func TestLinksetDataFindKeys(t *testing.T) {
	src := `default { state_entry() {
		llLinksetDataWrite("foo_a", "1");
		llLinksetDataWrite("foo_b", "2");
		llLinksetDataWrite("bar_c", "3");
		list keys = llLinksetDataFindKeys("^foo_", 0, 0);
		llOwnerSay(llList2String(keys, 0) + "," + llList2String(keys, 1));
	} }`
	got := runScript(t, src)
	if got != "foo_a,foo_b" {
		t.Errorf("got %q, want %q", got, "foo_a,foo_b")
	}
}

func TestLinksetDataDeleteFound(t *testing.T) {
	src := `default { state_entry() {
		llLinksetDataWrite("foo_a", "1");
		llLinksetDataWrite("foo_b", "2");
		llLinksetDataWrite("bar_c", "3");
		list result = llLinksetDataDeleteFound("^foo_", "");
		llOwnerSay((string)llList2Integer(result, 0) + ":" + (string)llLinksetDataCountKeys());
	} }`
	got := runScript(t, src)
	if got != "2:1" {
		t.Errorf("got %q, want %q", got, "2:1")
	}
}

func TestLinksetDataDeleteFoundSkipsProtected(t *testing.T) {
	src := `default { state_entry() {
		llLinksetDataWriteProtected("foo_a", "1", "pw");
		llLinksetDataWrite("foo_b", "2");
		list result = llLinksetDataDeleteFound("^foo_", "");
		integer deleted = llList2Integer(result, 0);
		integer skipped = llList2Integer(result, 1);
		llOwnerSay((string)deleted + ":" + (string)skipped);
	} }`
	got := runScript(t, src)
	if got != "1:1" {
		t.Errorf("got %q, want %q", got, "1:1")
	}
}

// TestLinksetDataEvent verifies that linkset_data events are delivered to
// all scripts in the linkset when the datastore is modified.
func TestLinksetDataEvent(t *testing.T) {
	// Script in the root prim writes data; the linkset_data handler in the
	// same script should receive the event.
	src := `default {
		state_entry() { llLinksetDataWrite("k", "v"); }
		linkset_data(integer action, string name, string value) {
			llOwnerSay((string)action + ":" + name + ":" + value);
		}
	}`
	got := runScript(t, src)
	if got != "1:k:v" { // LINKSETDATA_UPDATE
		t.Errorf("got %q, want %q", got, "1:k:v")
	}
}

func TestLinksetDataEventDelete(t *testing.T) {
	src := `default {
		state_entry() {
			llLinksetDataWrite("k", "v");
			llLinksetDataDelete("k");
		}
		linkset_data(integer action, string name, string value) {
			if (action == LINKSETDATA_DELETE)
				llOwnerSay("del:" + name);
		}
	}`
	got := runScript(t, src)
	if got != "del:k" {
		t.Errorf("got %q, want %q", got, "del:k")
	}
}

func TestLinksetDataEventReset(t *testing.T) {
	src := `default {
		state_entry() { llLinksetDataReset(); }
		linkset_data(integer action, string name, string value) {
			if (action == LINKSETDATA_RESET)
				llOwnerSay("reset");
		}
	}`
	got := runScript(t, src)
	if got != "reset" {
		t.Errorf("got %q, want %q", got, "reset")
	}
}

// TestLinksetDataEventMultiPrim verifies that linkset_data events reach scripts
// in all prims of the same object.
func TestLinksetDataEventMultiPrim(t *testing.T) {
	rootSrc := `default {
		state_entry() { llLinksetDataWrite("k", "hello"); }
	}`
	childSrc := `default {
		state_entry() {}
		linkset_data(integer action, string name, string value) {
			llOwnerSay("got:" + value);
		}
	}`
	root := &simulator.Box{PrimBase: &simulator.PrimBase{UUID: simulator.NewUUID(), Name: "Root"}}
	child := &simulator.Box{PrimBase: &simulator.PrimBase{UUID: simulator.NewUUID(), Name: "Child"}}
	obj := &simulator.Object{Prims: []simulator.Prim{root, child}}
	root.Object = obj
	child.Object = obj

	rootBuf := &bytes.Buffer{}
	rootSim := simulator.New(mustParse(t, rootSrc), root, rootBuf)
	root.Scripts = []*simulator.Sim{rootSim}

	childBuf := &bytes.Buffer{}
	childSim := simulator.New(mustParse(t, childSrc), child, childBuf)
	child.Scripts = []*simulator.Sim{childSim}

	childSim.Drain("default") // register handlers in child
	rootSim.Drain("default")  // writes linkset data -> enqueues event in child
	childSim.DrainPending()   // process the event

	got := strings.TrimSpace(childBuf.String())
	if got != "got:hello" {
		t.Errorf("child did not receive linkset_data event; got %q", got)
	}
}

// -- LinksetData runtime-empty-string paths ---------------------------------
//
// The optimizer replaces llLinksetDataWrite(k, "") with llLinksetDataDelete(k)
// at compile time when the second argument is a string literal.  To exercise
// the runtime value == "" branch we must use a variable so the optimizer
// cannot determine the value at compile time.

// emptyVar is a helper that returns a runtime empty string via a variable.
// Using llList2String([], 0) forces a runtime call so the optimizer does not
// replace the Write call with Delete.
const emptyVarSrc = `string runtimeEmpty() { list l = []; return llList2String(l, _new_integer(0)); }`

func TestLinksetDataWriteRuntimeEmptyNoKey(t *testing.T) {
	// Write with runtime empty value on a non-existing key: a no-op that
	// returns NOTFOUND (4), as a delete of a missing key does (D73).
	src := emptyVarSrc + `
default { state_entry() {
	string e = runtimeEmpty();
	integer rc = llLinksetDataWrite("missing", e);
	llOwnerSay((string)rc + ":" + (string)llLinksetDataCountKeys());
} }`
	got := runScript(t, src)
	if got != "4:0" {
		t.Errorf("got %q, want %q", got, "4:0")
	}
}

func TestLinksetDataWriteRuntimeEmptyDeletesKey(t *testing.T) {
	// Write with runtime empty value on an existing unprotected key deletes it.
	src := emptyVarSrc + `
default { state_entry() {
	llLinksetDataWrite("k", "v");
	string e = runtimeEmpty();
	integer rc = llLinksetDataWrite("k", e);
	llOwnerSay((string)rc + ":" + (string)llLinksetDataCountKeys());
} }`
	got := runScript(t, src)
	if got != "0:0" {
		t.Errorf("got %q, want %q", got, "0:0")
	}
}

func TestLinksetDataWriteRuntimeEmptyProtectedKey(t *testing.T) {
	// Write with runtime empty value on a protected key returns EPROTECTED.
	src := emptyVarSrc + `
default { state_entry() {
	llLinksetDataWriteProtected("k", "v", "pw");
	string e = runtimeEmpty();
	integer rc = llLinksetDataWrite("k", e);
	llOwnerSay((string)rc + ":" + (string)llLinksetDataCountKeys());
} }`
	got := runScript(t, src)
	if got != "3:1" { // LINKSETDATA_EPROTECTED, key still present
		t.Errorf("got %q, want %q", got, "3:1")
	}
}

func TestLinksetDataWriteProtectedRuntimeEmptyCorrectPass(t *testing.T) {
	// WriteProtected with runtime empty value and correct pass deletes the key.
	src := emptyVarSrc + `
default { state_entry() {
	llLinksetDataWriteProtected("k", "v", "pw");
	string e = runtimeEmpty();
	integer rc = llLinksetDataWriteProtected("k", e, "pw");
	llOwnerSay((string)rc + ":" + (string)llLinksetDataCountKeys());
} }`
	got := runScript(t, src)
	if got != "0:0" {
		t.Errorf("got %q, want %q", got, "0:0")
	}
}

func TestLinksetDataWriteProtectedRuntimeEmptyWrongPass(t *testing.T) {
	// WriteProtected with runtime empty value and wrong pass returns EPROTECTED.
	src := emptyVarSrc + `
default { state_entry() {
	llLinksetDataWriteProtected("k", "v", "pw");
	string e = runtimeEmpty();
	integer rc = llLinksetDataWriteProtected("k", e, "wrong");
	llOwnerSay((string)rc + ":" + (string)llLinksetDataCountKeys());
} }`
	got := runScript(t, src)
	if got != "3:1" { // LINKSETDATA_EPROTECTED, key still present
		t.Errorf("got %q, want %q", got, "3:1")
	}
}

func TestLinksetDataWriteProtectedWrongPassNonEmpty(t *testing.T) {
	// WriteProtected with non-empty value and wrong pass returns EPROTECTED.
	src := `default { state_entry() {
	llLinksetDataWriteProtected("k", "v", "pw");
	integer rc = llLinksetDataWriteProtected("k", "newval", "wrong");
	llOwnerSay((string)rc);
} }`
	got := runScript(t, src)
	if got != "3" { // LINKSETDATA_EPROTECTED
		t.Errorf("got %q, want %q", got, "3")
	}
}

func TestLinksetDataDeleteProtectedKeyIgnored(t *testing.T) {
	// llLinksetDataDelete on a protected key silently does nothing.
	src := `default { state_entry() {
	llLinksetDataWriteProtected("k", "v", "pw");
	llLinksetDataDelete("k");
	llOwnerSay((string)llLinksetDataCountKeys());
} }`
	got := runScript(t, src)
	if got != "1" {
		t.Errorf("got %q, want %q (protected key must survive unprotected delete)", got, "1")
	}
}

func TestLinksetDataDeleteReturnStatus(t *testing.T) {
	// llLinksetDataDelete / llLinksetDataDeleteProtected return an integer
	// status (they were previously void in the simulator).  Values verified
	// in-world (raw source) 2026-07-27: deleting an existing unprotected key is
	// LINKSETDATA_OK (0); a MISSING key is LINKSETDATA_NOTFOUND (4) -- NOT a
	// silent OK; a plain Delete of a protected key, or DeleteProtected with the
	// wrong pass, is LINKSETDATA_EPROTECTED (3); DeleteProtected with the right
	// pass is OK.
	src := `default { state_entry() {
	llLinksetDataWrite("k", "v");
	string out = (string)llLinksetDataDelete("k");            // 0 (deleted)
	out += ":" + (string)llLinksetDataDelete("missing");      // 4 (NOTFOUND)
	llLinksetDataWriteProtected("p", "v", "pw");
	out += ":" + (string)llLinksetDataDelete("p");            // 3 (protected)
	out += ":" + (string)llLinksetDataDeleteProtected("p", "bad");  // 3 (wrong pass)
	out += ":" + (string)llLinksetDataDeleteProtected("p", "pw");   // 0 (right pass)
	out += ":" + (string)llLinksetDataCountKeys();            // 0 (all gone)
	llOwnerSay(out);
} }`
	got := runScript(t, src)
	if got != "0:4:3:3:0:0" {
		t.Errorf("got %q, want %q", got, "0:4:3:3:0:0")
	}
}

func TestLinksetDataDeleteFoundBadRegex(t *testing.T) {
	// llLinksetDataDeleteFound with an invalid regex returns [0, 0].
	src := `default { state_entry() {
	list r = llLinksetDataDeleteFound("[invalid", "");
	llOwnerSay((string)llList2Integer(r, 0) + ":" + (string)llList2Integer(r, 1));
} }`
	got := runScript(t, src)
	if got != "0:0" {
		t.Errorf("got %q, want %q", got, "0:0")
	}
}

func TestLinksetDataCountFoundBadRegex(t *testing.T) {
	// llLinksetDataCountFound with an invalid regex returns 0.
	src := `default { state_entry() {
	llLinksetDataWrite("k", "v");
	llOwnerSay((string)llLinksetDataCountFound("[invalid"));
} }`
	got := runScript(t, src)
	if got != "0" {
		t.Errorf("got %q, want %q", got, "0")
	}
}

func TestLinksetDataListKeysFirstPastEnd(t *testing.T) {
	// first index beyond the number of keys returns an empty list.
	src := `default { state_entry() {
	llLinksetDataWrite("a", "1");
	list keys = llLinksetDataListKeys(5, 0);
	llOwnerSay((string)llGetListLength(keys));
} }`
	got := runScript(t, src)
	if got != "0" {
		t.Errorf("got %q, want %q", got, "0")
	}
}

func TestLinksetDataListKeysCountTruncates(t *testing.T) {
	// count smaller than remaining keys truncates the result.
	src := `default { state_entry() {
	llLinksetDataWrite("a", "1");
	llLinksetDataWrite("b", "2");
	llLinksetDataWrite("c", "3");
	list keys = llLinksetDataListKeys(0, 2);
	llOwnerSay((string)llGetListLength(keys) + ":" + llList2String(keys, 0));
} }`
	got := runScript(t, src)
	if got != "2:a" {
		t.Errorf("got %q, want %q", got, "2:a")
	}
}

func TestLinksetDataFindKeysBadRegex(t *testing.T) {
	// llLinksetDataFindKeys with an invalid regex returns an empty list.
	src := `default { state_entry() {
	llLinksetDataWrite("k", "v");
	list keys = llLinksetDataFindKeys("[invalid", 0, 0);
	llOwnerSay((string)llGetListLength(keys));
} }`
	got := runScript(t, src)
	if got != "0" {
		t.Errorf("got %q, want %q", got, "0")
	}
}

func TestLinksetDataFindKeysFirstPastEnd(t *testing.T) {
	// first index beyond matching keys returns an empty list.
	src := `default { state_entry() {
	llLinksetDataWrite("a", "1");
	list keys = llLinksetDataFindKeys(".*", 5, 0);
	llOwnerSay((string)llGetListLength(keys));
} }`
	got := runScript(t, src)
	if got != "0" {
		t.Errorf("got %q, want %q", got, "0")
	}
}

func TestLinksetDataFindKeysCountTruncates(t *testing.T) {
	// count smaller than matching keys truncates the result.
	src := `default { state_entry() {
	llLinksetDataWrite("a", "1");
	llLinksetDataWrite("b", "2");
	llLinksetDataWrite("c", "3");
	list keys = llLinksetDataFindKeys(".*", 0, 2);
	llOwnerSay((string)llGetListLength(keys) + ":" + llList2String(keys, 0));
} }`
	got := runScript(t, src)
	if got != "2:a" {
		t.Errorf("got %q, want %q", got, "2:a")
	}
}

// findKeysResult seeds a keyset (seed is a block of llLinksetDataWrite calls)
// and returns the comma-joined FindKeys result for pattern. pattern is a raw
// regex; its backslashes are doubled for the LSL string literal.
func findKeysResult(t *testing.T, seed, pattern string) string {
	t.Helper()
	lslPat := strings.ReplaceAll(pattern, `\`, `\\`)
	src := "default { state_entry() {\n" + seed +
		"list k = llLinksetDataFindKeys(\"" + lslPat + "\", 0, 0);\n" +
		"llOwnerSay(llDumpList2String(k, \",\"));\n} }"
	return runScript(t, src)
}

// TestLinksetDataFindKeysBoostSemantics locks in the Boost.Regex POSIX-Extended,
// BYTE-oriented matching that live SL uses -- probed on Agni 2026-07-15
// (sl_bench/verify-lsdre*.lsl; see the reference_lsd_regex_engine memory). Every
// want value is the live-SL result. Go RE2 alone diverges here on the Boost
// escapes (\l \u \e \< \>) and on byte-vs-rune for multi-byte keys; lsdCompile
// bridges both. These cases previously produced empty or rune-oriented results.
func TestLinksetDataFindKeysBoostSemantics(t *testing.T) {
	const asciiSeed = `llLinksetDataWrite("banana", "v");
llLinksetDataWrite("apple", "v");
llLinksetDataWrite("a1b2", "v");
llLinksetDataWrite("APPLE", "v");
llLinksetDataWrite("foo_bar", "v");
llLinksetDataWrite("aaa", "v");
llLinksetDataWrite("abc123", "v");
llLinksetDataWrite("hello world", "v");
`
	const uniSeed = `llLinksetDataWrite("e", "v");
llLinksetDataWrite("é", "v");
llLinksetDataWrite("Ω", "v");
llLinksetDataWrite("ω", "v");
llLinksetDataWrite("日", "v");
llLinksetDataWrite("😀", "v");
llLinksetDataWrite("café", "v");
`
	cases := []struct {
		name, seed, pattern, want string
	}{
		// Boost escape classes and word boundaries (RE2 rejects these).
		{"lower_class", asciiSeed, `\l+`, "a1b2,aaa,abc123,apple,banana,foo_bar,hello world"},
		{"upper_class", asciiSeed, `\u+`, "APPLE"},
		{"word_bounds", asciiSeed, `\<apple\>`, "apple"},
		{"word_start", asciiSeed, `\<b`, "banana"},
		{"word_end", asciiSeed, `e\>`, "apple"},
		{"esc_char", asciiSeed, `\e?apple`, "apple"},
		// Shared with SL: \d supported, backref/lookahead rejected, (?i) ASCII.
		{"digit_class", asciiSeed, `\d`, "a1b2,abc123"},
		{"backref_unsupported", asciiSeed, `(a)\1`, ""},
		{"lookahead_unsupported", asciiSeed, `a(?=1)`, ""},
		{"icase_ascii", asciiSeed, `(?i)apple`, "APPLE,apple"},
		// Byte-oriented: '.' matches one UTF-8 byte, not one codepoint.
		{"byte_one", uniSeed, `^.$`, "e"},
		{"byte_two", uniSeed, `^..$`, "é,Ω,ω"},
		{"byte_four", uniSeed, `^....$`, "😀"},
		{"byte_five", uniSeed, `^.....$`, "café"},
		// ASCII-only case fold and classes over Unicode keys.
		{"icase_no_unicode_fold", uniSeed, `(?i)Ω`, "Ω"},
		{"lower_ascii_only", uniSeed, `^\l+$`, "e"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := findKeysResult(t, c.seed, c.pattern); got != c.want {
				t.Errorf("FindKeys(%q): got %q, want %q", c.pattern, got, c.want)
			}
		})
	}
}

// TestLinksetDataFindKeysBoostGrammar locks in the finer Boost.Regex grammar
// rules found by differential fuzzing against live SL (2026-07-15,
// verify-lsdre{4,5,6}.lsl): match_not_null (a non-empty match is required),
// (?i) only as a whole-pattern prefix, no quantifying a zero-width assertion,
// unrecognized escapes as literals, POSIX literal backslash inside [...], and
// leftmost-longest alternation. RE2 alone diverges on every one of these.
func TestLinksetDataFindKeysBoostGrammar(t *testing.T) {
	w := func(keys ...string) string {
		var b strings.Builder
		for _, k := range keys {
			b.WriteString(`llLinksetDataWrite("` + strings.ReplaceAll(k, `\`, `\\`) + `", "v");` + "\n")
		}
		return b.String()
	}
	cases := []struct{ name, seed, pattern, want string }{
		// A non-empty match is required (match_not_null): `0*` selects "a0" via
		// the '0' at index 1, but not a key with no '0'.
		{"empty_nonempty", w("a0", "007", "abc"), `0*`, "007,a0"},
		{"empty_excluded", w("a0", "007", "abc"), `9*`, ""},
		{"caret_star", w("a", "007", "ba"), `^a*`, "a"},
		// (?i) is valid only as a whole-pattern prefix.
		{"lead_icase", w("ab", "AB", "xy"), `(?i)ab`, "AB,ab"},
		{"nonlead_icase", w("ab", "AB", "xy"), `a(?i)b`, ""},
		// A quantified zero-width assertion is a compile error -> empty.
		{"quant_assertion", w("a", "aa"), `\<{2,}a`, ""},
		// An unrecognized escape is the literal character (outside a class).
		{"unrecognized_escape", w("q", "x"), `^\q$`, "q"},
		// Inside [...], backslash is a literal member, so [\e] = {'\','e'};
		// recognized shorthands like \d stay classes.
		{"inclass_backslash", w("e", "\\", "z"), `^[\e]$`, "\\,e"},
		{"inclass_shorthand", w("5", "d", "z"), `^[\d]$`, "5"},
		// Leftmost-longest: an empty-matching first branch must not hide a
		// non-empty match at the same position.
		{"posix_longest", w("abc"), `x*|abc`, "abc"},
		// POSIX-Extended: escaped parens are literal; unescaped ( ) group.
		{"escaped_paren_literal", w("(a)", "a", "ab"), `\(a\)`, "(a)"},
		{"ere_group", w("(a)", "a", "ab"), `(a)`, "(a),a,ab"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := findKeysResult(t, c.seed, c.pattern); got != c.want {
				t.Errorf("FindKeys(%q): got %q, want %q", c.pattern, got, c.want)
			}
		})
	}
}

// -- LinksetData size limits ------------------------------------------------
//
// These tests set LdMaxBytes to 16 so the limit logic can be exercised without
// writing large amounts of data.  Byte costs with NUL termination:
//   key="k",    value="v"    -> 1+1+1+1 =  4 bytes
//   key="k1",   value="v1"   -> 2+1+2+1 =  6 bytes   (total 10 after both)
//   key="k123", value="v123" -> 4+1+4+1 = 10 bytes

func TestLinksetDataSizeLimits(t *testing.T) {
	old := simulator.LdMaxBytes
	simulator.LdMaxBytes = 16
	t.Cleanup(func() { simulator.LdMaxBytes = old })

	// k=v (4 bytes) and k1=v1 (6 bytes) fit; together they use 10 of 16 bytes.
	// k123=v123 (10 bytes) would require 20 total -> EMEMORY.
	// After deleting k1=v1 (10-6=4 used), k123=v123 fits (4+10=14 <= 16).
	src := `default { state_entry() {
		integer rc1 = llLinksetDataWrite("k",    "v");
		integer rc2 = llLinksetDataWrite("k1",   "v1");
		integer rc3 = llLinksetDataWrite("k123", "v123");
		llLinksetDataDelete("k1");
		integer rc4 = llLinksetDataWrite("k123", "v123");
		llOwnerSay((string)rc1 + ":" + (string)rc2 + ":" + (string)rc3 + ":" + (string)rc4);
	} }`
	got := runScript(t, src)
	if got != "0:0:1:0" {
		t.Errorf("got %q, want %q", got, "0:0:1:0")
	}
}

func TestLinksetDataAvailableAccurate(t *testing.T) {
	// After writing k=v (4 bytes) with LdMaxBytes=16, available = 12.
	old := simulator.LdMaxBytes
	simulator.LdMaxBytes = 16
	t.Cleanup(func() { simulator.LdMaxBytes = old })

	src := `default { state_entry() {
		llLinksetDataWrite("k", "v");
		llOwnerSay((string)llLinksetDataAvailable());
	} }`
	got := runScript(t, src)
	if got != "12" {
		t.Errorf("got %q, want %q", got, "12")
	}
}

func TestLinksetDataWriteProtectedOOM(t *testing.T) {
	// llLinksetDataWriteProtected obeys the same size limit.
	old := simulator.LdMaxBytes
	simulator.LdMaxBytes = 16
	t.Cleanup(func() { simulator.LdMaxBytes = old })

	src := `default { state_entry() {
		llLinksetDataWrite("k",    "v");
		llLinksetDataWrite("k1",   "v1");
		integer rc = llLinksetDataWriteProtected("k123", "v123", "pw");
		llOwnerSay((string)rc);
	} }`
	got := runScript(t, src)
	if got != "1" {
		t.Errorf("got %q, want \"1\" (LINKSETDATA_EMEMORY)", got)
	}
}

func TestLinksetDataAvailableClampedAtZero(t *testing.T) {
	// When used bytes exceed LdMaxBytes, Available returns 0 not negative.
	old := simulator.LdMaxBytes
	simulator.LdMaxBytes = 2
	t.Cleanup(func() { simulator.LdMaxBytes = old })

	prim := simulator.DefaultObject()
	obj := prim.Base().Object
	obj.LinksetData = map[string]simulator.LinksetEntry{
		"k": {Value: "v"}, // 1+1+1+1=4 bytes > LdMaxBytes=2
	}
	var buf bytes.Buffer
	src := `default { state_entry() { llOwnerSay((string)llLinksetDataAvailable()); } }`
	sim := simulator.New(mustParse(t, src), prim, &buf)
	sim.Prim.Scripts = []*simulator.Sim{sim}
	sim.Drain("default")
	got := strings.TrimSpace(buf.String())
	if got != "0" {
		t.Errorf("got %q, want %q", got, "0")
	}
}

func TestLinksetDataUpdateReclaimsSpace(t *testing.T) {
	// Updating an existing key frees the old value bytes before checking space.
	// k=v (4 bytes) fills 4 of 6 bytes; updating k to value "vv" (net +1) fits.
	// Updating k to "vvvv" (net +3, total 7) exceeds 6 -> EMEMORY.
	old := simulator.LdMaxBytes
	simulator.LdMaxBytes = 6
	t.Cleanup(func() { simulator.LdMaxBytes = old })

	src := `default { state_entry() {
		llLinksetDataWrite("k", "v");
		integer rc1 = llLinksetDataWrite("k", "vv");
		integer rc2 = llLinksetDataWrite("k", "vvvv");
		llOwnerSay((string)rc1 + ":" + (string)rc2);
	} }`
	// After k=v: used=4, free=2.
	// Update k to vv: freed 1+1=2, need 2+1=3; used = 4-2+3 = 5 <= 6 -> ok.
	// Update k to vvvv: freed 2+1=3, need 4+1=5; used = 5-3+5 = 7 > 6 -> EMEMORY.
	got := runScript(t, src)
	if got != "0:1" {
		t.Errorf("got %q, want %q", got, "0:1")
	}
}

func TestLinksetDataWriteProtectedUpdateReclaimsSpace(t *testing.T) {
	// llLinksetDataWriteProtected also reclaims old value bytes on update.
	old := simulator.LdMaxBytes
	simulator.LdMaxBytes = 6
	t.Cleanup(func() { simulator.LdMaxBytes = old })

	src := `default { state_entry() {
		llLinksetDataWriteProtected("k", "v", "pw");
		integer rc = llLinksetDataWriteProtected("k", "vv", "pw");
		llOwnerSay((string)rc);
	} }`
	// After k=v: used=4, free=2.
	// Update k to vv: freed 2, need 3; used = 4-2+3 = 5 <= 6 -> ok.
	got := runScript(t, src)
	if got != "0" {
		t.Errorf("got %q, want %q", got, "0")
	}
}

// -- Inventory builtins -------------------------------------------------------

// runScriptWithInventory runs src on a prim pre-loaded with items.
// The sim's ScriptName is set to scriptName so llRemoveInventory self-removal works.
func runScriptWithInventory(t *testing.T, scriptName string, items []simulator.InventoryItem, src string) string {
	t.Helper()
	result := lslParse("test", []byte(src))
	if result.Fatal || result.Script == nil || result.Script.Failed {
		for _, e := range result.Errors {
			t.Logf("parse error: %s:%d: %s", e.File, e.Line, e.Message)
		}
		t.Fatal("parse failed")
	}
	prim := simulator.DefaultObject()
	prim.Base().Inventory = items
	var buf bytes.Buffer
	sim := simulator.New(result.Script, prim, &buf)
	sim.ScriptName = scriptName
	prim.Base().Scripts = []*simulator.Sim{sim}
	sim.Drain("default")
	return strings.TrimSpace(buf.String())
}

// makeScriptItem creates an INVENTORY_SCRIPT item with full permissions.
func makeScriptItem(name string) simulator.InventoryItem {
	return simulator.InventoryItem{
		Name:    name,
		Desc:    "A script",
		Type:    simulator.InventoryScript,
		UUID:    "00000000-0000-0000-0000-000000000042",
		Time:    "2024-01-01T00:00:00Z",
		Creator: "00000000-0000-0000-0000-000000000002",
		Perms: [5]int{
			simulator.MaskBase:     simulator.PermAll,
			simulator.MaskOwner:    simulator.PermAll,
			simulator.MaskGroup:    0,
			simulator.MaskEveryone: 0,
			simulator.MaskNext:     simulator.PermAll,
		},
	}
}

// TestFindNotecardText locks in D12: llFindNotecardTextSync returns stride-3
// [line, charPos, matchLen] triples per OCCURRENCE (case-sensitive, NON-
// overlapping, ordered by line then position); start = occurrence index;
// count 0=all, -1=just 1, >0=at most N; llFindNotecardTextCount = total
// occurrences (async).  Values verified live 2026-06-20 on the exp-88 card
// (explore/exp-d12-verify.lsl).
func TestFindNotecardText(t *testing.T) {
	card := "apple apple banana\ncherry apple pie\nApple APPLE apple\naaaa\nend"
	items := []simulator.InventoryItem{
		{Name: "card", Type: simulator.InventoryNotecard, UUID: simulator.NullKey, Data: card},
	}
	// Sync: all the cases concatenated, joined by " ; ".
	src := `default { state_entry() {
		string nc = "card";
		llOwnerSay(
			  llList2CSV(llFindNotecardTextSync(nc, "apple", 0, 99, [])) + " ; "
			+ llList2CSV(llFindNotecardTextSync(nc, "apple", 1, 2, [])) + " ; "
			+ llList2CSV(llFindNotecardTextSync(nc, "apple", 0, -1, [])) + " ; "
			+ llList2CSV(llFindNotecardTextSync(nc, "apple", 0, 0, [])) + " ; "
			+ llList2CSV(llFindNotecardTextSync(nc, "apple", 99, 99, [])) + " ; "
			+ llList2CSV(llFindNotecardTextSync(nc, "Apple", 0, 99, [])) + " ; "
			+ llList2CSV(llFindNotecardTextSync(nc, "aa", 0, 99, [])) + " ; "
			+ llList2CSV(llFindNotecardTextSync(nc, "zzz", 0, 99, [])));
	} }`
	got := runScriptWithInventory(t, "", items, src)
	want := "0, 0, 5, 0, 6, 5, 1, 7, 5, 2, 12, 5 ; " + // all
		"0, 6, 5, 1, 7, 5 ; " + // start=1 count=2
		"0, 0, 5 ; " + // count=-1 -> 1
		"0, 0, 5, 0, 6, 5, 1, 7, 5, 2, 12, 5 ; " + // count=0 -> all
		" ; " + // start past end -> empty
		"2, 0, 5 ; " + // case-sensitive "Apple"
		"3, 0, 2, 3, 2, 2 ;" // non-overlapping "aa"; trailing empty "zzz" -> TrimSpace
	if got != want {
		t.Errorf("llFindNotecardTextSync:\n got  %q\n want %q", got, want)
	}

	// Count (async via dataserver) = total occurrences.
	srcCount := `key g1; key g2;
		default { state_entry() {
			g1 = llFindNotecardTextCount("card", "apple", []);
			g2 = llFindNotecardTextCount("card", "aa", []);
		}
		dataserver(key id, string data) {
			if (id == g1) llOwnerSay("apple=" + data);
			else if (id == g2) llOwnerSay("aa=" + data);
		} }`
	gotc := runScriptWithInventory(t, "", items, srcCount)
	if !strings.Contains(gotc, "apple=4") || !strings.Contains(gotc, "aa=2") {
		t.Errorf("llFindNotecardTextCount: got %q, want apple=4 and aa=2", gotc)
	}
}

func TestInventoryNumber(t *testing.T) {
	items := []simulator.InventoryItem{
		makeScriptItem("alpha"),
		makeScriptItem("beta"),
		{Name: "card", Type: simulator.InventoryNotecard, UUID: simulator.NullKey},
	}
	src := `default { state_entry() {
		integer total  = llGetInventoryNumber(INVENTORY_ALL);
		integer scripts = llGetInventoryNumber(INVENTORY_SCRIPT);
		integer notes  = llGetInventoryNumber(INVENTORY_NOTECARD);
		integer textures = llGetInventoryNumber(INVENTORY_TEXTURE);
		llOwnerSay((string)total+":"+(string)scripts+":"+(string)notes+":"+(string)textures);
	} }`
	got := runScriptWithInventory(t, "", items, src)
	if got != "3:2:1:0" {
		t.Errorf("got %q, want %q", got, "3:2:1:0")
	}
}

func TestInventoryName(t *testing.T) {
	items := []simulator.InventoryItem{
		makeScriptItem("first"),
		makeScriptItem("second"),
	}
	src := `default { state_entry() {
		string n0 = llGetInventoryName(INVENTORY_SCRIPT, 0);
		string n1 = llGetInventoryName(INVENTORY_SCRIPT, 1);
		string n2 = llGetInventoryName(INVENTORY_SCRIPT, 2);
		llOwnerSay(n0+":"+n1+":"+n2);
	} }`
	got := runScriptWithInventory(t, "", items, src)
	if got != "first:second:" {
		t.Errorf("got %q, want %q", got, "first:second:")
	}
}

func TestInventoryNameAll(t *testing.T) {
	// Stored out of order (s1, nc) but INVENTORY_ALL is returned sorted globally
	// by name (case-sensitive ASCII), NOT in storage order or grouped by type
	// (D14, verified live 2026-06-20): "nc" < "s1".
	items := []simulator.InventoryItem{
		makeScriptItem("s1"),
		{Name: "nc", Type: simulator.InventoryNotecard, UUID: simulator.NullKey},
	}
	src := `default { state_entry() {
		string n0 = llGetInventoryName(INVENTORY_ALL, 0);
		string n1 = llGetInventoryName(INVENTORY_ALL, 1);
		string n2 = llGetInventoryName(INVENTORY_ALL, 2);
		llOwnerSay(n0+":"+n1+":"+n2);
	} }`
	got := runScriptWithInventory(t, "", items, src)
	if got != "nc:s1:" {
		t.Errorf("got %q, want %q", got, "nc:s1:")
	}
}

// TestInventoryNameSorted locks in D14: llGetInventoryName returns names sorted
// case-sensitive ASCII ascending, mixing types in the global (INVENTORY_ALL)
// listing -- mirroring the live order A Notecard, Obj1Script1, Obj1Script2,
// RezObject, XferScript (explore/exp-d14-verify.lsl).
func TestInventoryNameSorted(t *testing.T) {
	// inserted deliberately OUT of alphabetical order, types interleaved.
	items := []simulator.InventoryItem{
		makeScriptItem("XferScript"),
		makeScriptItem("Obj1Script2"),
		{Name: "RezObject", Type: simulator.InventoryObject, UUID: simulator.NullKey},
		makeScriptItem("Obj1Script1"),
		{Name: "A Notecard", Type: simulator.InventoryNotecard, UUID: simulator.NullKey},
	}
	src := `default { state_entry() {
		string all = "";
		integer i; integer n = llGetInventoryNumber(INVENTORY_ALL);
		for (i = 0; i < n; i++) all += llGetInventoryName(INVENTORY_ALL, i) + "|";
		string sc = "";
		integer m = llGetInventoryNumber(INVENTORY_SCRIPT);
		for (i = 0; i < m; i++) sc += llGetInventoryName(INVENTORY_SCRIPT, i) + "|";
		llOwnerSay(all + " ; " + sc);
	} }`
	got := runScriptWithInventory(t, "", items, src)
	want := "A Notecard|Obj1Script1|Obj1Script2|RezObject|XferScript| ; Obj1Script1|Obj1Script2|XferScript|"
	if got != want {
		t.Errorf("got %q,\n want %q", got, want)
	}
}

func TestInventoryType(t *testing.T) {
	items := []simulator.InventoryItem{
		makeScriptItem("myscript"),
	}
	src := `default { state_entry() {
		integer t1 = llGetInventoryType("myscript");
		integer t2 = llGetInventoryType("missing");
		llOwnerSay((string)t1+":"+(string)t2);
	} }`
	got := runScriptWithInventory(t, "", items, src)
	// INVENTORY_SCRIPT=10, INVENTORY_NONE=-1
	if got != "10:-1" {
		t.Errorf("got %q, want %q", got, "10:-1")
	}
}

func TestInventoryAcquireTime(t *testing.T) {
	items := []simulator.InventoryItem{makeScriptItem("s")}
	items[0].Time = "2025-06-15T12:30:00Z"
	src := `default { state_entry() {
		string t = llGetInventoryAcquireTime("s");
		llOwnerSay(t);
	} }`
	got := runScriptWithInventory(t, "", items, src)
	if got != "2025-06-15T12:30:00Z" {
		t.Errorf("got %q, want %q", got, "2025-06-15T12:30:00Z")
	}
}

func TestInventoryAcquireTimeMissing(t *testing.T) {
	src := `default { state_entry() {
		string t = llGetInventoryAcquireTime("no_such");
		llOwnerSay("["+t+"]");
	} }`
	got := runScriptWithInventory(t, "", nil, src)
	// Should print debug line then empty string result.
	if !strings.Contains(got, "[DEBUG]") {
		t.Errorf("expected [DEBUG] line, got %q", got)
	}
	if !strings.Contains(got, "[]") {
		t.Errorf("expected empty-string result [], got %q", got)
	}
}

func TestInventoryCreator(t *testing.T) {
	items := []simulator.InventoryItem{makeScriptItem("s")}
	src := `default { state_entry() {
		key c = llGetInventoryCreator("s");
		llOwnerSay((string)c);
	} }`
	got := runScriptWithInventory(t, "", items, src)
	if got != "00000000-0000-0000-0000-000000000002" {
		t.Errorf("got %q", got)
	}
}

func TestInventoryCreatorMissing(t *testing.T) {
	src := `default { state_entry() {
		key c = llGetInventoryCreator("ghost");
		llOwnerSay((string)c);
	} }`
	got := runScriptWithInventory(t, "", nil, src)
	if !strings.Contains(got, "[DEBUG]") {
		t.Errorf("expected [DEBUG] line, got %q", got)
	}
	if !strings.Contains(got, simulator.NullKey) {
		t.Errorf("expected NULL_KEY, got %q", got)
	}
}

func TestInventoryDesc(t *testing.T) {
	items := []simulator.InventoryItem{makeScriptItem("s")}
	items[0].Desc = "my description"
	src := `default { state_entry() {
		string d = llGetInventoryDesc("s");
		llOwnerSay(d);
	} }`
	got := runScriptWithInventory(t, "", items, src)
	if got != "my description" {
		t.Errorf("got %q, want %q", got, "my description")
	}
}

func TestInventoryDescMissing(t *testing.T) {
	src := `default { state_entry() {
		string d = llGetInventoryDesc("gone");
		llOwnerSay("["+d+"]");
	} }`
	got := runScriptWithInventory(t, "", nil, src)
	if !strings.Contains(got, "[DEBUG]") {
		t.Errorf("expected [DEBUG] line, got %q", got)
	}
	if !strings.Contains(got, "[]") {
		t.Errorf("expected empty result, got %q", got)
	}
}

func TestInventoryKeyFullPerms(t *testing.T) {
	// Item with full permissions should return its UUID.
	items := []simulator.InventoryItem{makeScriptItem("s")}
	src := `default { state_entry() {
		key k = llGetInventoryKey("s");
		llOwnerSay((string)k);
	} }`
	got := runScriptWithInventory(t, "", items, src)
	if got != "00000000-0000-0000-0000-000000000042" {
		t.Errorf("got %q", got)
	}
}

func TestInventoryKeyRestrictedPerms(t *testing.T) {
	// Item missing copy permission should return NULL_KEY.
	item := makeScriptItem("s")
	item.Perms[simulator.MaskOwner] = simulator.PermModify | simulator.PermTransfer // no copy
	src := `default { state_entry() {
		key k = llGetInventoryKey("s");
		llOwnerSay((string)k);
	} }`
	got := runScriptWithInventory(t, "", []simulator.InventoryItem{item}, src)
	if got != simulator.NullKey {
		t.Errorf("got %q, want NULL_KEY", got)
	}
}

func TestInventoryKeyMissing(t *testing.T) {
	// Missing item returns NULL_KEY with no error shout.
	src := `default { state_entry() {
		key k = llGetInventoryKey("absent");
		llOwnerSay((string)k);
	} }`
	got := runScriptWithInventory(t, "", nil, src)
	if strings.Contains(got, "[DEBUG]") {
		t.Errorf("should not shout debug for missing key, got %q", got)
	}
	if got != simulator.NullKey {
		t.Errorf("got %q, want NULL_KEY", got)
	}
}

func TestInventoryPermMask(t *testing.T) {
	items := []simulator.InventoryItem{makeScriptItem("s")}
	src := `default { state_entry() {
		integer base  = llGetInventoryPermMask("s", MASK_BASE);
		integer owner = llGetInventoryPermMask("s", MASK_OWNER);
		integer group = llGetInventoryPermMask("s", MASK_GROUP);
		llOwnerSay((string)base+":"+(string)owner+":"+(string)group);
	} }`
	got := runScriptWithInventory(t, "", items, src)
	want := "2147483647:2147483647:0" // PERM_ALL:PERM_ALL:0
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestInventoryPermMaskMissing(t *testing.T) {
	src := `default { state_entry() {
		integer p = llGetInventoryPermMask("none", MASK_OWNER);
		llOwnerSay((string)p);
	} }`
	got := runScriptWithInventory(t, "", nil, src)
	if !strings.Contains(got, "[DEBUG]") {
		t.Errorf("expected [DEBUG] line, got %q", got)
	}
	if !strings.Contains(got, "0") {
		t.Errorf("expected 0 result, got %q", got)
	}
}

func TestSetInventoryPermMask(t *testing.T) {
	items := []simulator.InventoryItem{makeScriptItem("s")}
	src := `default { state_entry() {
		llSetInventoryPermMask("s", MASK_GROUP, PERM_COPY);
		integer g = llGetInventoryPermMask("s", MASK_GROUP);
		llOwnerSay((string)g);
	} }`
	got := runScriptWithInventory(t, "", items, src)
	want := "32768" // PERM_COPY = 0x8000
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestSetInventoryPermMaskMissing(t *testing.T) {
	// Setting perms on a missing item is a no-op (no crash).
	src := `default { state_entry() {
		llSetInventoryPermMask("ghost", MASK_OWNER, PERM_ALL);
		llOwnerSay("ok");
	} }`
	got := runScriptWithInventory(t, "", nil, src)
	if got != "ok" {
		t.Errorf("got %q, want %q", got, "ok")
	}
}

func TestRemoveInventory(t *testing.T) {
	items := []simulator.InventoryItem{
		makeScriptItem("a"),
		makeScriptItem("b"),
	}
	src := `default { state_entry() {
		llRemoveInventory("a");
		integer n = llGetInventoryNumber(INVENTORY_SCRIPT);
		llOwnerSay((string)n);
	} }`
	got := runScriptWithInventory(t, "runner", items, src)
	if got != "1" {
		t.Errorf("got %q, want %q", got, "1")
	}
}

func TestRemoveInventorySelfScript(t *testing.T) {
	// Removing this script does not stop it on the spot: measured in live SL
	// (D75), the statements after the call run until the script sleeps (see
	// lifecycle_test.go), and it never handles another event.
	items := []simulator.InventoryItem{makeScriptItem("self.lsl")}
	src := `default { state_entry() {
		llRemoveInventory("self.lsl");
		llOwnerSay("still running");
		llSleep(0.1);
		llOwnerSay("should not reach");
	} }`
	got := runScriptWithInventory(t, "self.lsl", items, src)
	if got != "still running" {
		t.Errorf("got %q, want %q (it stops at its next sleep)", got, "still running")
	}
}

func TestAllowInventoryDrop(t *testing.T) {
	// No-op; just ensure it doesn't crash.
	src := `default { state_entry() {
		llAllowInventoryDrop(TRUE);
		llOwnerSay("ok");
	} }`
	got := runScript(t, src)
	if got != "ok" {
		t.Errorf("got %q, want %q", got, "ok")
	}
}

// giveWorld builds a two-object world: a "Source" prim running src (with the
// given inventory) and an empty "Target" prim.  Returns the source sim, target
// prim, and the source's output buffer; the caller drives the sim.
func giveWorld(t *testing.T, src string, items []simulator.InventoryItem) (*simulator.Sim, simulator.Prim, *bytes.Buffer) {
	t.Helper()
	source := simulator.DefaultObject()
	source.Base().Name = "Source"
	source.Base().Inventory = items
	target := simulator.DefaultObject()
	target.Base().Name = "Target"
	world := simulator.NewWorld(source.Base().Object, target.Base().Object)
	var buf bytes.Buffer
	sim := simulator.New(mustParse(t, src), source, &buf)
	sim.World = world
	source.Base().Scripts = []*simulator.Sim{sim}
	return sim, target, &buf
}

func TestGiveInventory(t *testing.T) {
	items := []simulator.InventoryItem{makeScriptItem("gift.lsl")}
	src := `default { state_entry() {
		llGiveInventory("Target", "gift.lsl");
	} }`
	sim, target, _ := giveWorld(t, src, items)
	sim.Drain("default")

	inv := target.Base().Inventory
	if len(inv) != 1 || inv[0].Name != "gift.lsl" {
		t.Fatalf("target inventory = %+v, want a single gift.lsl", inv)
	}
	// Arriving scripts are disabled (do not auto-run).
	if !inv[0].Disabled {
		t.Errorf("given script should be disabled on arrival")
	}
}

// A give into a prim that has an item of the name keeps it and renames the
// newcomer, as SL does.
func TestGiveInventorySameName(t *testing.T) {
	items := []simulator.InventoryItem{makeScriptItem("gift.lsl")}
	src := `default { state_entry() {
		llGiveInventory("Target", "gift.lsl");
		llGiveInventory("Target", "gift.lsl");
		llGiveInventory("Target", "gift.lsl");
	} }`
	sim, target, _ := giveWorld(t, src, items)
	sim.Drain("default")
	var names []string
	for _, it := range target.Base().Inventory {
		names = append(names, it.Name)
	}
	if got := strings.Join(names, ","); got != "gift.lsl,gift.lsl 1,gift.lsl 2" {
		t.Errorf("target inventory = %s, want gift.lsl,gift.lsl 1,gift.lsl 2", got)
	}
}

func TestGiveInventoryMissing(t *testing.T) {
	src := `default { state_entry() {
		llGiveInventory("Target", "nobody");
		llOwnerSay("after");
	} }`
	sim, target, buf := giveWorld(t, src, nil)
	sim.Drain("default")
	got := strings.TrimSpace(buf.String())
	if !strings.Contains(got, "[DEBUG]") {
		t.Errorf("expected [DEBUG] line, got %q", got)
	}
	if !strings.Contains(got, "after") {
		t.Errorf("expected 'after' in output, got %q", got)
	}
	if len(target.Base().Inventory) != 0 {
		t.Errorf("target should have received nothing, got %+v", target.Base().Inventory)
	}
}

// agentGiveSim builds a world with a prim running src (holding items) plus one
// registered agent (the give target), runs state_entry, and returns the agent
// and output buffer.
func agentGiveSim(t *testing.T, src string, items []simulator.InventoryItem) (*simulator.Agent, *bytes.Buffer) {
	t.Helper()
	prim := simulator.DefaultObject()
	prim.Base().Name = "Giver"
	prim.Base().Inventory = items
	agent := simulator.NewAgent("00000000-0000-0000-0000-000000000007", "Recipient", simulator.Vector{})
	world := simulator.NewWorld(prim.Base().Object)
	world.AddAgent(agent)
	var buf bytes.Buffer
	sim := simulator.New(mustParse(t, src), prim, &buf)
	sim.World = world
	prim.Base().Scripts = []*simulator.Sim{sim}
	sim.Drain("default")
	return agent, &buf
}

func TestGiveAgentInventory(t *testing.T) {
	items := []simulator.InventoryItem{makeScriptItem("prize.lsl")}
	src := `default { state_entry() {
		llGiveAgentInventory("00000000-0000-0000-0000-000000000007", "MyFolder", ["prize.lsl"], []);
	} }`
	agent, _ := agentGiveSim(t, src, items)
	inv := agent.Inventory
	if len(inv) != 1 || inv[0].Name != "prize.lsl" {
		t.Fatalf("agent inventory = %+v, want a single prize.lsl", inv)
	}
	if !inv[0].Disabled {
		t.Errorf("given script should arrive disabled")
	}
}

func TestGiveAgentInventoryMissing(t *testing.T) {
	src := `default { state_entry() {
		llGiveAgentInventory("00000000-0000-0000-0000-000000000007", "MyFolder", ["nope"], []);
		llOwnerSay("done");
	} }`
	agent, buf := agentGiveSim(t, src, nil)
	got := strings.TrimSpace(buf.String())
	if !strings.Contains(got, "[DEBUG]") {
		t.Errorf("expected [DEBUG] line, got %q", got)
	}
	if !strings.Contains(got, "done") {
		t.Errorf("expected 'done' in output, got %q", got)
	}
	if len(agent.Inventory) != 0 {
		t.Errorf("agent should have received nothing, got %+v", agent.Inventory)
	}
}

func TestGiveInventoryList(t *testing.T) {
	items := []simulator.InventoryItem{makeScriptItem("item1"), makeScriptItem("item2")}
	src := `default { state_entry() {
		llGiveInventoryList("Target", "MyFolder", ["item1", "item2"]);
	} }`
	sim, target, _ := giveWorld(t, src, items)
	sim.Drain("default")

	inv := target.Base().Inventory
	if len(inv) != 2 {
		t.Fatalf("target inventory = %+v, want item1 and item2", inv)
	}
	names := map[string]bool{inv[0].Name: true, inv[1].Name: true}
	if !names["item1"] || !names["item2"] {
		t.Errorf("target should hold item1 and item2, got %+v", inv)
	}
}

func TestRemoteLoadScriptPin(t *testing.T) {
	// Stub - just should not crash.
	src := `default { state_entry() {
		llRemoteLoadScriptPin("00000000-0000-0000-0000-000000000001", "script", 1234, TRUE, 0);
		llOwnerSay("ok");
	} }`
	got := runScript(t, src)
	if got != "ok" {
		t.Errorf("got %q, want %q", got, "ok")
	}
}

func TestSetRemoteScriptAccessPin(t *testing.T) {
	// No-op stub.
	src := `default { state_entry() {
		llSetRemoteScriptAccessPin(9999);
		llOwnerSay("ok");
	} }`
	got := runScript(t, src)
	if got != "ok" {
		t.Errorf("got %q, want %q", got, "ok")
	}
}

// TestBase64ToIntegerInvalidPrefix pins how llBase64ToInteger handles a string
// containing characters that are not base64.  SL stops at the first invalid
// character and decodes the valid PREFIX -- measured in-world 2026-07-27, where
// "BB!B" equals "BB" and "BBB!" equals "BBB" exactly.  The sim already did this;
// the behaviour had no test, and divergence D10 wrongly recorded it as broken.
//
// Not tested, because SL has no answer to test against: a string with NO valid
// prefix ("!BBB", "!!!!") returns uninitialized memory there -- the same call
// returned 14567217, then 10837293, within one script run.  The sim returns 0,
// which is the only deterministic choice available.
func TestBase64ToIntegerInvalidPrefix(t *testing.T) {
	for _, tc := range []struct {
		src  string
		want string
	}{
		{`llOwnerSay((string)llBase64ToInteger("BB!B"));`, "67108864"}, // == "BB"
		{`llOwnerSay((string)llBase64ToInteger("BBB!"));`, "68157440"}, // == "BBB"
		{`llOwnerSay((string)llBase64ToInteger("BBBB!!"));`, "68174080"},
		{`llOwnerSay((string)llBase64ToInteger("B!BB"));`, "0"}, // one char: no whole byte
		{`llOwnerSay((string)llBase64ToInteger(""));`, "0"},
	} {
		got := runScript(t, "default { state_entry() { "+tc.src+" } }")
		if got != tc.want {
			t.Errorf("%s got %q, want %q", tc.src, got, tc.want)
		}
	}
}

// TestLinksetDataReturnCodes pins the return codes and events of the write
// functions to a Second Life transcript (D73, measured 2026-12-13): rewriting
// the same value is NOUPDATE (5) and fires nothing, writing "" to a missing key
// is NOTFOUND (4), a wrong or missing password is EPROTECTED (3), and the event
// of a protected key carries no value.
func TestLinksetDataReturnCodes(t *testing.T) {
	src := emptyVarSrc + `
default {
    state_entry() {
        string e = runtimeEmpty();
        llOwnerSay("1 " + (string)llLinksetDataWrite("k", "x"));
        llOwnerSay("2 " + (string)llLinksetDataWrite("k", "x"));
        llOwnerSay("3 " + (string)llLinksetDataWrite("k", "y"));
        llOwnerSay("4 " + (string)llLinksetDataWrite("k", e));
        llOwnerSay("5 " + (string)llLinksetDataWrite("k", e));
        llOwnerSay("6 " + (string)llLinksetDataWriteProtected("p", e, "pw"));
        llOwnerSay("7 " + (string)llLinksetDataWriteProtected("p", "x", "pw"));
        llOwnerSay("8 " + (string)llLinksetDataWriteProtected("p", "x", "pw"));
        llOwnerSay("9 " + (string)llLinksetDataWriteProtected("p", "x", "bad"));
        llOwnerSay("10 " + (string)llLinksetDataWrite("p", "x"));
        llOwnerSay("11 " + (string)llLinksetDataWriteProtected("p", "z", "pw"));
        llOwnerSay("12 " + (string)llLinksetDataWriteProtected("p", e, "bad"));
        llOwnerSay("13 " + (string)llLinksetDataWrite("p", e));
        llOwnerSay("14 " + (string)llLinksetDataWriteProtected("p", e, "pw"));
        llOwnerSay("15 " + (string)llLinksetDataWriteProtected("p", e, "pw"));
    }
    linkset_data(integer action, string name, string value) {
        llOwnerSay("event " + (string)action + " " + name + " [" + value + "]");
    }
}`
	want := `1 0
2 5
3 0
4 0
5 4
6 4
7 0
8 5
9 3
10 3
11 0
12 3
13 3
14 0
15 4
event 1 k [x]
event 1 k [y]
event 2 k []
event 1 p []
event 1 p []
event 2 p []`
	if got := runScript(t, src); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}
