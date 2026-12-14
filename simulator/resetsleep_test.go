package simulator_test

import (
	"strings"
	"testing"
	"time"
)

// -- llResetOtherScript of a script asleep in llSleep (D77) --------------------
//
// Measured in live Second Life 2026-12-13 (D77): two worn objects, a
// controller in one and a copy of a second script delivered into the other so
// the two share a prim.  The controller reset the sleeper 0.6 s into a 2 s
// llSleep; 30 variants of what follows the sleep, 1-3 runs each, identical
// every time:
//
//   - The sleep does not run out: the script's state_entry ran 20-40 ms after
//     the call (D75 had read the later output as a restart at the wake).
//   - Then the script goes on for a little: straight-line statements (500 in a
//     row), and calls of functions that make no call, run; it restarts at the
//     first of the end of one library call (the call itself happens), the
//     entry to a user function that makes any call, the end of a loop's
//     iteration or a jump, a state change, or a second llSleep.  A loop that
//     does not run, and a handler that ends, restart it too.
//   - Everything queued for it when it restarts is gone; see
//     TestResetOtherScriptDropsWhatWasQueued.

// resetSleepVictim is the script the cases run: the body runs at the start
// parameter 77, a restart (start parameter 0) says RESTARTED.
func resetSleepVictim(body string, sleepFirst bool) string {
	first := ""
	if sleepFirst {
		first = `llOwnerSay("start"); llSleep(3.0);`
	}
	return `integer g = 5;
fleaf() { g = 4; }
fcall() { llOwnerSay("fcall in"); }
fsleep() { llSleep(3.0); llOwnerSay("fsleep 1"); llOwnerSay("fsleep 2"); }
fsleepOnly() { llSleep(3.0); }
default
{
	state_entry()
	{
		if (llGetStartParameter() == 0) { llOwnerSay("RESTARTED"); return; }
		integer i;
		` + first + `
		` + body + `
	}
}
state two { state_entry() { llOwnerSay("TWO entry"); } }`
}

// resetSleepRun runs body after a llSleep a reset cuts short and returns what
// was said between the start and the restart, and how long it took.
func resetSleepRun(t *testing.T, body string) (string, time.Duration) {
	t.Helper()
	return resetSleepRunFirst(t, body, true)
}

// resetSleepRunFirst is resetSleepRun for a body that does the sleeping
// itself (sleepFirst false): it must say "start" before it sleeps.
func resetSleepRunFirst(t *testing.T, body string, sleepFirst bool) (string, time.Duration) {
	t.Helper()
	item := scriptItem("vic", resetSleepVictim(body, sleepFirst))
	item.StartParam = 77
	w, obj, out := lcAsync(item)
	waitForSaid(t, out, "start")
	t0 := time.Now()
	lcAddAsync(w, obj, "ctl", `default { state_entry() { llSleep(0.1); llResetOtherScript("vic"); } }`)
	waitForSaid(t, out, "RESTARTED")
	took := time.Since(t0)
	got := out.String()
	w.StopAll()
	w.Wait()
	return got, took
}

func TestResetOtherScriptWakesSleeper(t *testing.T) {
	got, took := resetSleepRun(t, `llOwnerSay("after");`)
	if took > 1500*time.Millisecond {
		t.Errorf("the restart took %v: the sleep ran out first", took)
	}
	if !strings.Contains(got, "after") {
		t.Errorf("the one library call after the sleep should run: %q", got)
	}
}

func TestResetOtherScriptAfterSleep(t *testing.T) {
	cases := []struct {
		name string
		body string
		want []string // said, in order, between "start" and "RESTARTED"
	}{
		{"one library call", `llOwnerSay("a1"); llOwnerSay("a2");`, []string{"a1"}},
		{"assignments run", `g = 1; g += 2; llOwnerSay("b1 g=" + (string)g); llOwnerSay("b2");`, []string{"b1 g=3"}},
		{"function that calls", `fcall(); llOwnerSay("c3");`, nil},
		{"leaf functions", `fleaf(); fleaf(); llOwnerSay("d1"); llOwnerSay("d2");`, []string{"d1"}},
		{"while loop", `while (i < 5) { i++; } llOwnerSay("e1");`, nil},
		{"loop that does not run", `while (i > 5) { i--; } for (i = 7; i < 3; i++) g = 1; llOwnerSay("f1"); llOwnerSay("f2");`, []string{"f1"}},
		{"for loop", `for (i = 0; i < 3; i++) llOwnerSay("g" + (string)i);`, []string{"g0"}},
		{"for loop without a call", `for (i = 0; i < 1; i++) g = 1; llOwnerSay("h1");`, nil},
		{"do loop run once", `do { i++; } while (i < 1); llOwnerSay("i1");`, nil},
		{"backward jump", `@top; i++; if (i < 3) jump top; llOwnerSay("j2");`, nil},
		{"second sleep", `llSleep(5.0); llOwnerSay("k1");`, nil},
		{"library call whose result is used", `llOwnerSay((string)llGetFreeMemory());`, nil},
		{"state change", `g = 1; state two;`, nil},
	}
	// The sleep is inside a function: the script comes back to its caller and
	// goes on there (it is the call after the sleep that counts, wherever it is).
	cases = append(cases, []struct {
		name string
		body string
		want []string
	}{
		{"call in the function that slept", `llOwnerSay("start"); fsleep(); llOwnerSay("l3");`, []string{"fsleep 1"}},
		{"call in the caller of the function that slept", `llOwnerSay("start"); fsleepOnly(); llOwnerSay("m1"); llOwnerSay("m2");`, []string{"m1"}},
	}...)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, took := resetSleepRunFirst(t, c.body, !strings.HasPrefix(c.body, `llOwnerSay("start")`))
			if took > 2*time.Second {
				t.Errorf("the restart took %v: the sleep ran out first", took)
			}
			lines := strings.Split(strings.TrimSpace(got), "\n")
			// Drop the leading "start" and the closing "RESTARTED".
			if len(lines) < 2 || lines[0] != "start" || lines[len(lines)-1] != "RESTARTED" {
				t.Fatalf("unexpected output %q", got)
			}
			said := lines[1 : len(lines)-1]
			if strings.Join(said, "|") != strings.Join(c.want, "|") {
				t.Errorf("said %q, want %q", said, c.want)
			}
		})
	}
}

// An event sent in the same moment as the reset is dropped with the rest of
// the queue; one sent a little later arrives, after the new state_entry.
// Measured in live SL 2026-12-13 (D77, 12 runs, sleeping and idle targets):
// sent in the same timestamp as the reset call, dropped 32 of 32; sent 19 ms
// or more after it, delivered 43 of 43 (the 19 ms one even before the new
// state_entry had run).  The reset takes effect some 20 ms into the next
// frame, so what is sent between is a race: that is why D75 saw an event
// arrive in one run and not in another.  The sim ties the rule to the call:
// the caller's frame runs to its next llSleep or the end of its handler, and
// the reset drops what was queued by then, whenever the target performs it
// (D80; this test used to fail under -race when the target was slow).
func TestResetOtherScriptDropsWhatWasQueued(t *testing.T) {
	item := scriptItem("vic", `default
{
	state_entry()
	{
		llOwnerSay("VIC state_entry sp=" + (string)llGetStartParameter());
		if (llGetStartParameter() == 77) llSleep(3.0);
	}
	link_message(integer s, integer n, string m, key id) { llOwnerSay("VIC link " + m); }
}`)
	item.StartParam = 77
	w, obj, out := lcAsync(item)
	waitForSaid(t, out, "VIC state_entry sp=77")
	lcAddAsync(w, obj, "ctl", `default { state_entry() {
		llSleep(0.1);
		llResetOtherScript("vic");
		llMessageLinked(LINK_THIS, 0, "early", "");
		llSleep(0.3);
		llMessageLinked(LINK_THIS, 0, "late", "");
	} }`)
	waitForSaid(t, out, "VIC link late")
	got := out.String()
	if strings.Contains(got, "VIC link early") {
		t.Errorf("a message sent with the reset call survived it: %q", got)
	}
	if strings.Index(got, "VIC state_entry sp=0") > strings.Index(got, "VIC link late") {
		t.Errorf("the message came before the new state_entry: %q", got)
	}
	w.StopAll()
	w.Wait()
}

// What a reset drops is fixed by the caller's frame, not by when the target
// gets round to the reset (D80): a message sent after the caller has slept is
// delivered, after the new state_entry, even when the target has not reset yet
// -- in a synchronous world it never has, since the caller's whole handler
// runs first.  Measured in live SL (D77): sent 19 ms or more after the call,
// delivered 43 of 43.
func TestResetOtherScriptKeepsWhatIsSentAfterTheFrame(t *testing.T) {
	item := scriptItem("vic", `default
{
	state_entry() { llOwnerSay("VIC state_entry sp=" + (string)llGetStartParameter()); }
	link_message(integer s, integer n, string m, key id) { llOwnerSay("VIC link " + m); }
}`)
	item.StartParam = 77
	w, p, buf := lcRig(t, item)
	lcRun(t, w, p, `llMessageLinked(LINK_THIS, 0, "before", "");
		llResetOtherScript("vic");
		llMessageLinked(LINK_THIS, 0, "early", "");
		llSleep(0.1);
		llMessageLinked(LINK_THIS, 0, "late", "");
		llMessageLinked(LINK_THIS, 0, "later", "");`)
	got := strings.TrimSpace(buf.String())
	want := "VIC state_entry sp=0\nVIC link late\nVIC link later"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
