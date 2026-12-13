// elslsim runs an LSL script in the simulator.
//
// Usage:
//
//	elslsim [-world <prims.json>] [-object <N>] <script.lsl> [event [args...]]
//
// If no event is specified, only state_entry is dispatched.
// If an event name is given, it is dispatched after state_entry.
// The script then keeps running while it has work: events it queued for itself
// (a link_message from llMessageLinked to its own prim) and timer events from
// llSetTimerEvent, whose waits are skipped on the virtual clock.  It ends when
// the queue is empty and no timer is set, or --limit simulated seconds (60 by
// default) have passed.
//
// Flags:
//
//	-world <prims.json>   JSON file describing the world objects (see below).
//	                      It must exist; elslsim does not create it.
//	-new                  Start an empty world (mutually exclusive with -world).
//	                      Build it up interactively and write it with "save PATH".
//	-object <N>           0-based index of the object the script runs in (default 0).
//	--limit <SECONDS>     Simulated seconds a script may keep running on its timer
//	                      (default 60).
//	--version             Print the version and exit.
//
// Without -world or -new, the script runs in a default single box prim named
// "Object".
//
// The world JSON file is a list of objects, each containing a list of prims.
// The first prim of the selected object is the root prim (link 1 in a multi-
// prim object, or link 0 in a single-prim object).
//
//	[
//	  {
//	    "prims": [
//	      {
//	        "type": "box",
//	        "name": "Root",
//	        "pos":  [128.0, 128.0, 25.0],
//	        "size": [1.0, 1.0, 0.5]
//	      },
//	      {
//	        "type": "sphere",
//	        "name": "Child",
//	        "pos":  [0.0, 0.0, 0.75]
//	      }
//	    ]
//	  }
//	]
//
// Valid prim types: box, cylinder, prism, sphere, torus, tube, ring, sculpt.
//
// Example:
//
//	elslsim myscript.lsl
//	elslsim -world world.json myscript.lsl
//	elslsim myscript.lsl touch_start 1
//	elslsim myscript.lsl listen 0 "" "" "hello"
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/pborman/getopt/v2"
	"github.com/pborman/options"
	"github.com/quark-idlemind/elsl/internal/buildinfo"
	"github.com/quark-idlemind/elsl/script"
	"github.com/quark-idlemind/elsl/script/definitions"
	"github.com/quark-idlemind/elsl/simulator"
)

type lslsimFlags struct {
	World     string        `getopt:"--world=PATH JSON file describing world objects"`
	New       bool          `getopt:"--new start an empty world (save it with 'save PATH')"`
	DefAge    time.Duration `getopt:"--defage=DURATION how old the cache can get"`
	DefCache  string        `getopt:"--defcache=PATH location of the definitions cache"`
	DefSource string        `getopt:"--defsource=URL location of the definitions"`
	Limit     float64       `getopt:"--limit=SECONDS stop a script that is only waiting for its timer after this many simulated seconds (default 60)"`
	Optimize  bool          `getopt:"-O --optimize"`
	Standard  bool          `getopt:"--std standard LSL only"`
	Version   bool          `getopt:"--version show the version and exit"`
}

func defaultFlags() *lslsimFlags {
	return &lslsimFlags{
		DefCache:  definitions.Cache,
		DefSource: definitions.Source,
		DefAge:    time.Hour * 24,
		Limit:     simulator.DefaultRunLimit,
	}
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func parseArgs(argv []string, stderr io.Writer) (*lslsimFlags, *getopt.Set, []string, int) {
	flags := defaultFlags()
	set := getopt.New()
	set.SetProgram("elslsim")
	set.SetParameters("[-world <prims.json> | -new] [<script.lsl> [event [args...]]]")
	if err := options.RegisterSet("", flags, set); err != nil {
		fmt.Fprintln(stderr, err)
		return nil, nil, nil, 2
	}
	// --defsours was elslsim's original spelling of --defsource, and elslc has
	// only ever spelled it in full.  Kept as an alias bound to the same field
	// so anything scripted against the old name keeps working; listed as
	// deprecated rather than hidden because getopt has no way to hide an
	// option, and a silently-accepted flag is worse than a documented one.
	set.FlagLong(&flags.DefSource, "defsours", 0, "deprecated alias for --defsource", "URL")

	if err := set.Getopt(append([]string{"elslsim"}, argv...), nil); err != nil {
		fmt.Fprintln(stderr, err)
		set.PrintUsage(stderr)
		return nil, nil, nil, 1
	}
	return flags, set, set.Args(), 0
}

func run(argv []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags, set, args, exitCode := parseArgs(argv, stderr)
	if exitCode != 0 {
		return exitCode
	}

	// Answered before definitions.Load, which reaches for a cache file and can
	// fall back to the network.  "which build is this?" must not depend on
	// either being reachable -- a stale or missing cache is one of the things
	// the answer is used to diagnose.
	if flags.Version {
		fmt.Fprintln(stdout, buildinfo.VersionLine())
		return 0
	}

	defs, err := definitions.Load(flags.DefSource, flags.DefCache, flags.DefAge)
	if err != nil {
		fmt.Fprintf(stderr, "Failed to load definitions: %v\n", err)
		return 1
	}
	// Make the simulator-only builtins (simSetTime, simAutoAdvance) known to
	// the parser for every script elslsim compiles.
	simulator.AddSimFunctions(defs)

	// World mode: load objects from JSON (or start empty with --new), then
	// start all scripts as goroutines.
	if flags.World != "" || flags.New {
		if flags.World != "" && flags.New {
			fmt.Fprintln(stderr, "--new and --world are mutually exclusive; --new starts an empty world (save it with 'save PATH')")
			return 1
		}
		return runWorld(flags.World, flags.New, flags, stdin, stdout, stderr, defs)
	}

	// Legacy single-script mode: args[0] is the script path.
	if len(args) < 1 {
		set.PrintUsage(stderr)
		return 1
	}

	path := args[0]
	var src []byte
	if path == "-" {
		path = "stdin"
		src, err = io.ReadAll(stdin)
	} else {
		src, err = os.ReadFile(path)
	}
	if err != nil {
		fmt.Fprintf(stderr, "error reading %s: %v\n", path, err)
		return 1
	}

	p := script.New(defs)
	if !flags.Optimize {
		p.Pragmas = append(p.Pragmas, "no-optimize")
	}
	if flags.Standard {
		p.Pragmas = append(p.Pragmas, "standard")
	}
	result := p.Parse(stdout, path, src)
	if result.Fatal || result.Script == nil || result.Script.Failed {
		for _, e := range result.Errors {
			fmt.Fprintf(stderr, "%s:%d: %s%s\n", e.File, e.Line, e.CodeTag(), e.Message)
		}
		return 1
	}
	for _, e := range result.Errors {
		fmt.Fprintf(stderr, "%s:%d: %s%s\n", e.File, e.Line, e.CodeTag(), e.Message)
	}

	sim := simulator.New(result.Script, nil, stdout)
	sim.ScriptName = filepath.Base(path)
	// The script is the only one in its prim, so an llMessageLinked it sends
	// to its own link reaches it.
	sim.Prim.Scripts = []*simulator.Sim{sim}

	if len(args) >= 2 {
		eventName := args[1]
		eventArgs := parseEventArgs(args[2:])
		sim.EnqueueEvent(eventName, eventArgs...)
	}

	// Runs until nothing is left to do: the queue is empty and no timer is
	// set.  The clock is virtual, so a timer costs no waiting; --limit bounds a
	// script that never turns its timer off.
	return drain(sim, flags.Limit, stderr)
}

// drain runs the script to the end of its work.  The simulator raises a script
// run-time error ("Math Error" for a division by zero) by panicking with a
// string; here that is what Second Life does to the script -- it stops, and
// says why -- and not a stack trace.  The exit status is 1 when it happens.
// Anything else that panics is a bug in the simulator and is left to crash
// with its trace.
func drain(sim *simulator.Sim, limit float64, stderr io.Writer) (status int) {
	defer func() {
		if r := recover(); r != nil {
			msg, ok := r.(string)
			if !ok {
				panic(r)
			}
			fmt.Fprintf(stderr, "Script run-time error: %s\n", msg)
			status = 1
		}
	}()
	sim.DrainTimed("default", limit)
	return 0
}

// runWorld loads a world JSON file (or starts an empty world when newWorld is
// set), starts all scripts as goroutines, enters interactive CLI mode, and
// waits for all scripts to finish after quit.
func runWorld(worldPath string, newWorld bool, flags *lslsimFlags, in io.Reader, out, stderr io.Writer, defs *definitions.Definitions) int {
	var objects []*simulator.Object
	var agents []*simulator.Agent
	if newWorld {
		// Start with an empty world.  Build it up interactively (create / link /
		// script) and "save PATH" to write it out.
		fmt.Fprintln(stderr, "starting an empty world; use 'save PATH' to write it")
	} else {
		var err error
		objects, agents, err = simulator.LoadWorld(worldPath)
		if err != nil {
			fmt.Fprintf(stderr, "error loading world %s: %v\n", worldPath, err)
			return 1
		}
	}

	// Build the shared world registry: scripts run as goroutines (async) and new
	// scripts (rez/create) compile through the loader carrying the definitions.
	world := simulator.NewWorld(objects...)
	world.SetOutput(out)
	world.SetAsync(true)
	world.SetLoader(func(name string, src []byte) *script.Script {
		return parseScript(name, src, flags, out, stderr, defs)
	})
	for _, obj := range objects {
		world.StartObject(obj)
	}

	// Choose a default target prim: root of the first object.
	var defaultPrim simulator.Prim
	if len(objects) > 0 && len(objects[0].Prims) > 0 {
		defaultPrim = objects[0].Prims[0]
	}

	// Register any avatars loaded from the world file.  Reuse the first loaded
	// avatar as the CLI identity so the saved-and-reloaded avatar (with its
	// inventory) is the one the operator acts as; only mint a fresh default
	// "Avatar" when the world has none.
	avatarID := ""
	avatarName := "Avatar"
	for _, a := range agents {
		world.AddAgent(a)
		if avatarID == "" {
			avatarID = a.UUID
			avatarName = a.Name
		}
	}
	if avatarID == "" {
		avatarID = simulator.NewUUID()
		world.AddAgent(simulator.NewAgent(avatarID, avatarName, simulator.Vector{128, 128, 22}))
	}

	state := &simulator.CLIState{
		AvatarID:   avatarID,
		AvatarName: avatarName,
		Default:    defaultPrim,
		World:      world,
	}

	if err := simulator.Interactive(in, "elslsim> ", func(tokens []simulator.Token) bool {
		return simulator.ProcessCommand(tokens, state)
	}); err != nil && err != io.EOF {
		fmt.Fprintln(stderr, err)
	}

	// Stop all running scripts then wait for them to exit.
	world.StopAll()
	world.Wait()
	return 0
}

// parseScript compiles LSL source src, reporting errors against path.
// Returns nil on failure.
func parseScript(path string, src []byte, flags *lslsimFlags, stdout, stderr io.Writer, defs *definitions.Definitions) *script.Script {
	p := script.New(defs)
	if !flags.Optimize {
		p.Pragmas = append(p.Pragmas, "no-optimize")
	}
	result := p.Parse(stdout, path, src)
	for _, e := range result.Errors {
		fmt.Fprintf(stderr, "%s:%d: %s%s\n", e.File, e.Line, e.CodeTag(), e.Message)
	}
	if result.Fatal || result.Script == nil || result.Script.Failed {
		return nil
	}
	return result.Script
}

// parseEventArgs converts string arguments to simulator Values.
// Integers, floats, vectors <x,y,z>, rotations <x,y,z,s>, and strings are supported.
func parseEventArgs(raw []string) []simulator.Value {
	vals := make([]simulator.Value, len(raw))
	for i, s := range raw {
		vals[i] = parseArg(s)
	}
	return vals
}

func parseArg(s string) simulator.Value {
	// Vector or rotation: starts with '<'
	if strings.HasPrefix(s, "<") && strings.HasSuffix(s, ">") {
		inner := s[1 : len(s)-1]
		parts := strings.Split(inner, ",")
		switch len(parts) {
		case 3:
			x := parseFloat(parts[0])
			y := parseFloat(parts[1])
			z := parseFloat(parts[2])
			return simulator.VectorVal(x, y, z)
		case 4:
			x := parseFloat(parts[0])
			y := parseFloat(parts[1])
			z := parseFloat(parts[2])
			sv := parseFloat(parts[3])
			return simulator.RotationVal(x, y, z, sv)
		}
	}
	// Integer
	if n, err := strconv.ParseInt(s, 10, 32); err == nil {
		return simulator.IntVal(int32(n))
	}
	// Float
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return simulator.FloatVal(f)
	}
	// String
	return simulator.StringVal(s)
}

func parseFloat(s string) float64 {
	f, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return f
}
