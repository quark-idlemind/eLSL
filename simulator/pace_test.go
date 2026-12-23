package simulator_test

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/quark-idlemind/elsl/simulator"
)

// The pace of events in single-script mode.  The scripts are in
// sl_bench/simdiff/probes/ev, and what they say is what they said in Second Life on
// 2026-12-22 but for a few milliseconds, so that a figure can be one off there.  So
// no answers are kept beside them.
func TestPaceOfScripts(t *testing.T) {
	defs := loadDefs(t)
	for name, want := range map[string]string{
		"pace": `queueing 0
queued message 22
chained message 22
sensor 44
changed 44
state change 0
timer 44
sleep .01 22
sleep .1 111`,
		"pace2": ` 0.010000=22 0.020000=22 0.023000=44 0.030000=44 0.040000=44 0.050000=67 0.070000=89 0.100000=111 0.150000=156 0.200000=200 0.300000=311 0.500000=511 1.000000=1000
llSetPos 200`,
		// The ticks of a timer keep to a grid; the sweeps of a sensor do not.
		"rebase": `timer 35 40 60 80
sensor 35 55 75 95`,
		"rebase2": `0.500000 20 40 60 80
1.200000 25 40 60 80
1.700000 35 40 60 80
2.300000 47 67 87 107
3.400000 69 89 109 129
own 0.500000 20 40 60 80 100
own 1.200000 20 45 60 80 100
own 1.700000 20 55 60 80 100
own 2.300000 20 67 87 107 127
own 3.400000 20 89 109 129 149`,
		"rebase3": `0.500000 20 40 60 80
1.200000 25 45 65 85
1.700000 35 55 75 95
2.300000 47 67 87 107
3.400000 69 89 109 129
own 0.500000 20 40 60 80 100
own 1.200000 20 45 65 85 105
own 1.700000 20 55 75 95 115
own 2.300000 20 67 87 107 127
own 3.400000 20 89 109 129 149`,
	} {
		t.Run(name, func(t *testing.T) {
			src := readFile(t, simdiffDir+"/probes/ev/"+name+".lsl")
			got, ok := runStandard(defs, name+".lsl", src, time.Minute)
			if !ok {
				t.Fatal("refused")
			}
			if got = strings.TrimSuffix(got, "\nDONE\n"); got != want {
				t.Errorf("\n--- got\n%s\n--- want\n%s", got, want)
			}
		})
	}
}

// Without DrainTimed the clock moves only when something moves it: a library
// function that sleeps does, by its sleep and no more, an event does not.
func TestDrainDoesNotPace(t *testing.T) {
	src := `default {
		state_entry() { llResetTime(); llSetPos(llGetPos()); llMessageLinked(LINK_THIS, 0, "", ""); }
		link_message(integer f, integer n, string m, key k) {
			llOwnerSay((string)llGetTime());
			llSetTexture("nosuch", 0);      // 0.2, and a second for the complaint
			llSetTexture(TEXTURE_BLANK, 0);
			llOwnerSay((string)llGetTime());
		}
	}`
	if got, want := runSimScript(t, src), "0.200000\n1.600000"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A script run on its own finds itself, its prim and its owner.
func TestStandaloneWorld(t *testing.T) {
	src := `default { state_entry() {
		llOwnerSay((string)llGetPos());
		llOwnerSay((string)llGetInventoryType(llGetScriptName()) + llGetInventoryName(INVENTORY_SCRIPT, 0));
		llOwnerSay((string)(llKey2Name(llGetKey()) == llGetObjectName()));
		llOwnerSay(llKey2Name(llGetOwner()));
		llSensor("", NULL_KEY, AGENT, 5.0, PI);
	} sensor(integer n) { llOwnerSay((string)n + llDetectedName(0)); } }`
	scr := parseStandard(loadDefs(t), "own.lsl", src)
	if scr == nil {
		t.Fatal("refused")
	}
	var buf bytes.Buffer
	simulator.NewStandalone(scr, "own.lsl", src, &buf).DrainTimed("default", 1)
	want := "<128.00000, 128.00000, 22.00000>\n10own.lsl\n1\nElslsim Owner\n1Elslsim Owner\n"
	if got := buf.String(); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
