// lslsim runs an LSL script in the simulator.
//
// Usage:
//
//	lslsim [-world <prims.json>] [-object <N>] <script.lsl> [event [args...]]
//
// If no event is specified, only state_entry is dispatched.
// If an event name is given, it is dispatched after state_entry.
//
// Flags:
//
//	-world <prims.json>   JSON file describing the world objects (see below).
//	-object <N>           0-based index of the object the script runs in (default 0).
//
// Without -world, the script runs in a default single box prim named "Object".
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
//	lslsim myscript.lsl
//	lslsim -world world.json myscript.lsl
//	lslsim myscript.lsl touch_start 1
//	lslsim myscript.lsl listen 0 "" "" "hello"
package main

import (
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/quark-idlemind/elsl/script"
	"github.com/quark-idlemind/elsl/simulator"
)

func main() {
	worldFile := flag.String("world", "", "JSON file describing world objects")
	objectIdx := flag.Int("object", 0, "0-based index of the object the script runs in")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: lslsim [-world <prims.json>] [-object <N>] <script.lsl> [event [args...]]")
		flag.PrintDefaults()
	}
	flag.Parse()

	args := flag.Args()
	if len(args) < 1 {
		flag.Usage()
		os.Exit(1)
	}

	path := args[0]
	src, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error reading %s: %v\n", path, err)
		os.Exit(1)
	}

	result := script.Parse(path, src, nil, nil)
	if result.Fatal || result.Script == nil || result.Script.Failed {
		for _, e := range result.Errors {
			fmt.Fprintf(os.Stderr, "%s:%d: %s\n", e.File, e.Line, e.Message)
		}
		os.Exit(1)
	}
	for _, e := range result.Errors {
		fmt.Fprintf(os.Stderr, "%s:%d: %s\n", e.File, e.Line, e.Message)
	}

	// Determine the prim the script runs in.
	var scriptPrim simulator.Prim

	if *worldFile != "" {
		objects, err := simulator.LoadObjects(*worldFile)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error loading world %s: %v\n", *worldFile, err)
			os.Exit(1)
		}
		if *objectIdx < 0 || *objectIdx >= len(objects) {
			fmt.Fprintf(os.Stderr, "object index %d out of range (world has %d objects)\n",
				*objectIdx, len(objects))
			os.Exit(1)
		}
		scriptPrim = objects[*objectIdx].Prims[0] // root prim runs the script
	}

	sim := simulator.New(result.Script, scriptPrim, os.Stdout)

	// Queue any extra event from command-line arguments.
	if len(args) >= 2 {
		eventName := args[1]
		eventArgs := parseEventArgs(args[2:])
		sim.EnqueueEvent(eventName, eventArgs...)
	}

	sim.Run("default")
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
