package simulator_test

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/quark-idlemind/elsl/script"
	"github.com/quark-idlemind/elsl/script/definitions"
	"github.com/quark-idlemind/elsl/simulator"
)

// parseWithSimFns compiles src against the cached definitions plus the
// simulator-only builtins (simSetTime, simAutoAdvance), the way lslsim does.
func parseWithSimFns(t *testing.T, src string) *script.Script {
	t.Helper()
	defs, err := definitions.Load(definitions.Source, definitions.Cache, 24*time.Hour)
	if err != nil {
		t.Fatalf("definitions.Load: %v", err)
	}
	simulator.AddSimFunctions(defs)
	p := script.New(defs)
	result := p.Parse(&bytes.Buffer{}, "test", []byte(src))
	if result.Fatal || result.Script == nil || result.Script.Failed {
		for _, e := range result.Errors {
			t.Logf("parse error: %s:%d: %s", e.File, e.Line, e.Message)
		}
		t.Fatal("parse failed")
	}
	return result.Script
}

// runSimScript runs src in a worldless sim (legacy single-script mode) with
// the simulator-only builtins available, returning the trimmed output.
func runSimScript(t *testing.T, src string) string {
	t.Helper()
	var buf bytes.Buffer
	sim := simulator.New(parseWithSimFns(t, src), nil, &buf)
	sim.Prim.Scripts = []*simulator.Sim{sim}
	sim.Drain("default")
	return strings.TrimSpace(buf.String())
}

func TestSimSetTimeAndSleepAdvance(t *testing.T) {
	src := `default { state_entry() {
		simSetTime("2026-12-31T23:59:55.000000Z");
		llOwnerSay(llGetTimestamp());
		llOwnerSay(llGetDate());
		llSleep(4.5);
		llOwnerSay(llGetTimestamp());
		llSleep(0.5);
		llOwnerSay(llGetTimestamp());
		llOwnerSay(llGetDate());
	} }`
	got := runSimScript(t, src)
	want := strings.Join([]string{
		"2026-12-31T23:59:55.000000Z",
		"2026-12-31",
		"2026-12-31T23:59:59.500000Z",
		"2027-01-01T00:00:00.000000Z",
		"2027-01-01",
	}, "\n")
	if got != want {
		t.Errorf("clock:\n got %q\nwant %q", got, want)
	}
}

func TestSimSetTimeUnixAndGMTclock(t *testing.T) {
	// 2026-07-01T12:00:00Z == unix 1782907200.
	src := `default { state_entry() {
		simSetTime("2026-07-01T12:00:00Z");
		llOwnerSay((string)llGetUnixTime());
		llOwnerSay((string)llGetGMTclock());
	} }`
	got := runSimScript(t, src)
	want := "1782907200\n43200.000000"
	if got != want {
		t.Errorf("unix/gmt:\n got %q\nwant %q", got, want)
	}
}

func TestVirtualElapsedTime(t *testing.T) {
	src := `default { state_entry() {
		llResetTime();
		llSleep(2.5);
		llOwnerSay((string)llGetTime());
		llSleep(1.5);
		llOwnerSay((string)llGetAndResetTime());
		llOwnerSay((string)llGetTime());
	} }`
	got := runSimScript(t, src)
	want := "2.500000\n4.000000\n0.000000"
	if got != want {
		t.Errorf("llGetTime:\n got %q\nwant %q", got, want)
	}
}

// A pending timer keeps its remaining time across simSetTime: the wall-clock
// anchor moves but the virtual-clock schedule does not.
func TestTimerSurvivesSetTime(t *testing.T) {
	src := `default {
		state_entry() {
			llSetTimerEvent(5.0);
			simSetTime("2026-12-31T23:59:55.000000Z");
			llSleep(4.5);
			llOwnerSay("armed " + llGetTimestamp());
			llSleep(0.5);
		}
		timer() {
			llSetTimerEvent(0.0);
			llOwnerSay("fired " + llGetTimestamp());
		}
	}`
	got := runSimScript(t, src)
	want := "armed 2026-12-31T23:59:59.500000Z\nfired 2027-01-01T00:00:00.000000Z"
	if got != want {
		t.Errorf("timer/settime:\n got %q\nwant %q", got, want)
	}
}

// simAutoAdvance moves the clock after every dispatched event, so an armed
// timer sustains an event chain through a synchronous Drain.
func TestAutoAdvanceDrivesTimerChain(t *testing.T) {
	src := `integer count;
	default {
		state_entry() {
			simSetTime("2026-01-01T00:00:00Z");
			simAutoAdvance(1.0);
			llSetTimerEvent(1.0);
		}
		timer() {
			count++;
			llOwnerSay((string)count + " " + llGetTimestamp());
			if (count == 3) {
				llSetTimerEvent(0.0);
				simAutoAdvance(0.0);
			}
		}
	}`
	got := runSimScript(t, src)
	want := strings.Join([]string{
		"1 2026-01-01T00:00:01.000000Z",
		"2 2026-01-01T00:00:02.000000Z",
		"3 2026-01-01T00:00:03.000000Z",
	}, "\n")
	if got != want {
		t.Errorf("auto-advance:\n got %q\nwant %q", got, want)
	}
}

// The World clock is shared: one sim's simSetTime is visible to another sim,
// and World.AdvanceTime services both.
func TestWorldClockShared(t *testing.T) {
	prim := simulator.DefaultObject()
	world := simulator.NewWorld(prim.Base().Object)

	setSrc := `default { state_entry() {
		simSetTime("2030-06-15T08:30:00Z");
	} }`
	readSrc := `default { state_entry() {
		llOwnerSay(llGetTimestamp());
	} }`

	var bufA, bufB bytes.Buffer
	simA := simulator.New(parseWithSimFns(t, setSrc), prim, &bufA)
	simA.World = world
	simB := simulator.New(parseWithSimFns(t, readSrc), prim, &bufB)
	simB.World = world
	prim.Base().Scripts = []*simulator.Sim{simA, simB}

	simA.Drain("default")
	world.AdvanceTime(2.5)
	simB.Drain("default")

	got := strings.TrimSpace(bufB.String())
	want := "2030-06-15T08:30:02.500000Z"
	if got != want {
		t.Errorf("world clock: got %q, want %q", got, want)
	}
}

// A bodyless prototype declaration (the way scripts announce simulator-only
// builtins to plain lslparse) must not shadow the real builtin.
func TestPrototypeDoesNotShadowBuiltin(t *testing.T) {
	src := `simSetTime(string timestamp);
	default { state_entry() {
		simSetTime("2031-04-01T06:00:00Z");
		llOwnerSay(llGetTimestamp());
	} }`
	got := runSimScript(t, src)
	want := "2031-04-01T06:00:00.000000Z"
	if got != want {
		t.Errorf("prototype shadow: got %q, want %q", got, want)
	}
}

func TestParseSimTimeLayouts(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want string
	}{
		{"2026-12-31T23:59:55.123456Z", "2026-12-31T23:59:55.123456Z"},
		{"2026-12-31T23:59:55", "2026-12-31T23:59:55Z"},
		{"2026-12-31 23:59:55", "2026-12-31T23:59:55Z"},
		{"2026-12-31", "2026-12-31T00:00:00Z"},
	} {
		got, err := simulator.ParseSimTime(tc.in)
		if err != nil {
			t.Errorf("ParseSimTime(%q): %v", tc.in, err)
			continue
		}
		if s := got.UTC().Format(time.RFC3339Nano); s != tc.want {
			t.Errorf("ParseSimTime(%q) = %s, want %s", tc.in, s, tc.want)
		}
	}
	if _, err := simulator.ParseSimTime("not a time"); err == nil {
		t.Error("ParseSimTime accepted garbage")
	}
}
