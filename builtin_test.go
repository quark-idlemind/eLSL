package simulator_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/script"
	"github.com/quark-idlemind/elsl/simulator"
)

// mustParse parses an LSL script and fails the test on error.
func mustParse(t *testing.T, src string) *script.Script {
	t.Helper()
	result := script.Parse("test", []byte(src), nil, nil)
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

	world := []*simulator.Object{primA.Base().Object, primB.Base().Object}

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
			`default { state_entry() { list l = ["a"]; llOwnerSay("|" + llList2String(l, 5) + "|"); } }`,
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
		root := &simulator.Box{PrimBase: simulator.PrimBase{
			UUID:  simulator.NewUUID(),
			Owner: simulator.NullKey,
			Name:  "Root",
		}}
		child := &simulator.Box{PrimBase: simulator.PrimBase{
			UUID:  simulator.NewUUID(),
			Owner: simulator.NullKey,
			Name:  "Child",
		}}
		obj := &simulator.Object{Prims: []simulator.Prim{root, child}}
		root.Object = obj
		child.Object = obj

		result := script.Parse("test", []byte(`default { state_entry() {
			llOwnerSay((string)llGetNumberOfPrims());
		} }`), nil, nil)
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
	w.simA.Drain("default")  // registers listener
	w.simB.Drain("default")  // says "hello" -> enqueues listen in A
	w.simA.DrainPending()    // processes listen event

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
	w.simA.Drain("default")  // registers then removes listener
	w.simB.Drain("default")  // sends say -- should not deliver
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
	world := []*simulator.Object{primReceiver.Base().Object, primBystander.Base().Object}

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
	result := script.Parse("test", []byte(srcA), nil, nil)
	if result.Fatal || result.Script == nil || result.Script.Failed {
		t.Fatal("parse failed")
	}
	prim := simulator.DefaultObject()
	var buf bytes.Buffer
	sim := simulator.New(result.Script, prim, &buf)
	prim.Base().Scripts = []*simulator.Sim{sim}
	sim.World = []*simulator.Object{prim.Base().Object}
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
	root := &simulator.Box{PrimBase: simulator.PrimBase{UUID: simulator.NewUUID(), Name: "Root"}}
	child := &simulator.Box{PrimBase: simulator.PrimBase{UUID: simulator.NewUUID(), Name: "Child"}}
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
