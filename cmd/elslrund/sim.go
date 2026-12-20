package main

// The simulator, seen as somewhere a script can be sent.
//
// This is the whole of what the daemon knows about eLSL: compile a source
// string, run the result in a prim, and hand back what it said and how it
// stopped.  Everything above here is the contract.
//
// # Why the script is run unoptimized
//
// A backend runs what it was handed.  elslc's optimizer is a good thing to
// point at a script you are about to upload; it is the wrong thing to
// interpose between what a caller sent and what ran, because then a fault
// is reported against a statement the caller never wrote and a measurement
// is of code it did not ask for.  The caller can optimize before it sends.
//
// # What is lost between the simulator and a Line
//
// The simulator has no callback and no channel: llOwnerSay, and llSay,
// llShout, llWhisper and the rest on channel 0, do a fmt.Fprintln straight
// at Sim.Out at the moment they run.  That turns out to be a better seam
// than it sounds -- a writer that forwards is a writer that streams -- but
// it flattens four things a region keeps apart:
//
//   - Every way of speaking is written identically, with no speaker and no
//     channel, so a Line cannot say which was used.
//   - Chat on any other channel is not written at all.  It goes to the
//     World's listeners, and there is no World here, so nobody hears it --
//     llSay(DEBUG_CHANNEL, ...) included.
//   - A message containing a newline is written the same way as two
//     messages, so the daemon cannot tell them apart and reports lines.
//   - Nothing marks the debug channel except the text the simulator itself
//     prefixes, which is what debugLine reads.

import (
	"bytes"
	"fmt"
	"strings"
	"sync"

	"github.com/quark-idlemind/elsl/script"
	"github.com/quark-idlemind/elsl/script/definitions"
	"github.com/quark-idlemind/elsl/simulator"
)

// spoken is one thing an object said, or the fault that ended the run.
//
// Both travel one channel so that they arrive in the order they happened.
// A fault reported out of band would overtake the lines the script got out
// before it, and those lines are most of what somebody diagnosing the fault
// has to go on.
type spoken struct {
	text  string
	fault string
}

// compile turns source into something runnable, or into the compiler's
// complaints.
//
// The verdict is data, not an error: a script that will not compile is an
// ordinary answer to a Run and the caller asked for it.
func compile(defs *definitions.Definitions, name, src string) (*script.Script, []string) {
	p := script.New(defs)
	p.Pragmas = append(p.Pragmas, "no-optimize")

	// The parser writes diagnostics at this writer as well as returning
	// them.  Into a buffer that is dropped, because the daemon's stdout is
	// not the caller's and a complaint about one caller's script must not
	// land in a log the next caller reads.
	var diag bytes.Buffer
	r := p.Parse(&diag, name, []byte(src))

	// Three ways to fail and all three matter: Fatal is the parse giving
	// up, a nil Script is nothing to run, and Failed is a script that
	// parsed and was then rejected.  elslsim checks all three, and a check
	// of any two of them lets a broken script through to the interpreter,
	// where it panics.
	if r.Fatal || r.Script == nil || r.Script.Failed {
		errs := make([]string, 0, len(r.Errors))
		for _, e := range r.Errors {
			errs = append(errs, fmt.Sprintf("%s:%d: %s%s", e.File, e.Line, e.CodeTag(), e.Message))
		}
		if len(errs) == 0 {
			// A refusal with nothing said is worse than a vague one: the
			// caller reports "compilation failed" and has nothing to print.
			errs = append(errs, "the script was refused and the compiler said nothing about why")
		}
		return nil, errs
	}
	return r.Script, nil
}

// running is a script in progress: what it is saying, and the handle that
// stops it.
type running struct {
	sim *simulator.Sim

	// say carries lines and at most one fault, and is closed when the run
	// is over.  Closing is the only "it has finished" -- the simulator has
	// no other way to say so.
	say <-chan spoken

	// give is closed by whoever stops listening.  Without it a run that has
	// been abandoned blocks forever on a send nobody will ever receive,
	// which is the leak this daemon exists to avoid.
	give chan struct{}

	done sync.WaitGroup
}

// stop abandons the run and waits for the interpreter to let go of the prim.
//
// The wait is the point.  The prim goes back to the pool when this returns
// and the next run in it starts immediately; a goroutine still unwinding
// inside the old script would be writing linkset data underneath it.
func (r *running) stop() {
	// Nothing to abort when the script never started -- a fault in a global
	// initialiser is a run that was over before it began, and its channel
	// is already closed.
	if r.sim == nil {
		return
	}
	r.sim.Abort()
	close(r.give)
	r.done.Wait()
}

// launch compiles nothing and runs everything: scr in prim, on a goroutine of
// its own, saying what it says as it says it.
//
// limit is how many virtual seconds the script's clock may run.  The run
// goes on while there is an event queued or a timer set, and a timer's tick
// is delivered by moving the clock to it, as elslsim does: nothing sleeps,
// so a script that ticks once a second for a minute takes no minute.  The
// limit is what stops one that never turns its timer off, and the caller
// passes the run's timeout, so the script hears no tick that would have come
// after the caller stopped listening in world.
func launch(scr *script.Script, prim simulator.Prim, name string, limit float64) *running {
	ch := make(chan spoken, 64)
	r := &running{say: ch, give: make(chan struct{})}
	w := &chatter{ch: ch, give: r.give}

	// New evaluates the script's global initialisers, so it can panic on
	// the same things a statement can -- a divide by zero in a global is a
	// fault before the first event.  Recovered here so that the caller gets
	// a Fault rather than the daemon getting a crash.
	var fault string
	func() {
		defer func() {
			if p := recover(); p != nil {
				fault = fmt.Sprint(p)
			}
		}()
		r.sim = simulator.New(scr, prim, w)
		r.sim.ScriptName = name
		// The prim has to know its script, because llGetInventoryName and
		// the script-state builtins look for it there.  One and not
		// several: an object in this daemon holds the script being run and
		// nothing else, which is what makes Fault.script always this one.
		prim.Base().Scripts = []*simulator.Sim{r.sim}
	}()
	if fault != "" {
		ch <- spoken{fault: fault}
		close(ch)
		return r
	}

	r.done.Add(1)
	go func() {
		defer r.done.Done()
		defer close(ch)
		defer func() {
			if p := recover(); p != nil {
				// The simulator raises a run-time error by panicking with a
				// string -- "Math Error", "call stack too deep ...", the
				// NullReferenceException of a skipped string local -- and
				// catches none of them itself.  A bug in the interpreter
				// arrives the same way and is reported the same way: from
				// out here the two are indistinguishable, and a caller told
				// "the run stopped and this is what was said about it" is
				// better served than one told nothing.
				w.send(spoken{fault: fmt.Sprint(p)})
			}
		}()
		r.sim.DrainTimed("default", limit)
	}()
	return r
}

// chatter turns the simulator's io.Writer into lines on a channel.
type chatter struct {
	ch   chan<- spoken
	give <-chan struct{}

	// buf holds a partial line.  Every chat builtin ends with a newline, so
	// in practice it is always empty between writes; it is here because
	// io.Writer promises nothing about where a write ends and a caller that
	// assumed whole lines would silently join two messages one day.
	buf []byte
}

func (c *chatter) Write(p []byte) (int, error) {
	c.buf = append(c.buf, p...)
	for {
		i := bytes.IndexByte(c.buf, '\n')
		if i < 0 {
			return len(p), nil
		}
		line := string(c.buf[:i])
		c.buf = c.buf[i+1:]
		if !c.send(spoken{text: line}) {
			// Nobody is listening.  Returning an error would be truer but
			// the simulator ignores what Write returns, so the only way to
			// stop is to stop -- and Abort has already been called on the
			// script that is writing this.
			return len(p), nil
		}
	}
}

// send hands one thing over, or gives up if the listener has gone.
func (c *chatter) send(s spoken) bool {
	select {
	case c.ch <- s:
		return true
	case <-c.give:
		return false
	}
}

// debugLine says whether a line is the simulator commenting on the script
// rather than the script speaking.
//
// By prefix, which is all there is: the simulator writes chat and its own
// remarks at one writer and marks only its own.  "[DEBUG] " is what the
// simulator writes where Second Life would shout an error on DEBUG_CHANNEL
// -- an inventory function asked for an item that is not there -- and
// "[sim] " is what the interpreter writes when it has something to say
// about the script it is running: a state that does not exist, an HTTP
// call it will not make, a function it does not implement.  Both are the
// debug channel's job in world, so both are marked.
//
// A script whose own output starts with either prefix is misreported. That
// is a real cost and it is smaller than the alternative: without this every
// caller printing a transcript for a person prints the interpreter's
// remarks in among the script's own words.
func debugLine(text string) bool {
	return strings.HasPrefix(text, "[DEBUG] ") || strings.HasPrefix(text, "[sim] ")
}
