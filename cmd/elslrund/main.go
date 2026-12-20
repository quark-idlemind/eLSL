// elslrund runs LSL for programs that want LSL run, using the eLSL
// simulator and no grid at all.
//
// It serves script.v1 -- proto/script.proto in the slgo repository -- which
// is the seam between a program that wants a script run and whatever runs
// it.  slrun and slbench are written against that seam, so
//
//	elslrund --addr=127.0.0.1:9701 &
//	slrun --backend=127.0.0.1:9701 script.lsl
//	slbench --backend=127.0.0.1:9701 --code='llGetTime()'
//
// runs those programs against an interpreter in this process instead of
// against Second Life: no login, no region time, nothing anybody can see.
//
// Usage:
//
//	elslrund [--addr=HOST:PORT] [--objects=N] [--groups=N] [--timeout=N]
//
// Flags:
//
//	--addr=HOST:PORT   where to serve (default 127.0.0.1:9701)
//	--groups=N         how many groups of objects the pool holds (default 2)
//	--objects=N        how many objects in a group (default 4)
//	--timeout=N        seconds a run gets when the caller names none (default 30)
//	--defcache=PATH    location of the LSL definitions cache
//	--defsource=URL    where to fetch definitions when the cache is missing
//	--defage=DURATION  how old the cache may be before the source is asked
//	--version          print the version and exit
//
// # What this backend can and cannot do
//
// Health answers Capabilities, and the answers are worked out from what the
// simulator actually does rather than copied from anywhere; the reasoning
// for each is beside it in newServer.  The short of it: it compiles, it
// runs, it reports faults, objects keep their linkset data between runs of a
// lease -- and it has no memory model, so nothing here can tell a caller
// what a script costs or that one ran out of room.  A benchmark measuring
// bytecode size will get real transcripts, real timings and a size of zero.
//
// A script runs on the simulator's virtual clock, as it does in elslsim: a
// timer's tick is delivered by moving the clock to it, so a script that
// waits for one costs no waiting, and the clock runs no further than the
// run's timeout.
package main

import (
	"fmt"
	"io"
	"net"
	"os"
	"time"

	"github.com/pborman/getopt/v2"
	"github.com/pborman/options"
	"google.golang.org/grpc"

	"github.com/quark-idlemind/elsl/internal/buildinfo"
	"github.com/quark-idlemind/elsl/script/definitions"
	"github.com/quark-idlemind/elsl/simulator"
	"github.com/quark-idlemind/slgo/proto/scriptv1"
)

type rundFlags struct {
	Addr      string        `getopt:"--addr=HOST:PORT where to serve script.v1"`
	Groups    int           `getopt:"--groups=N how many groups of objects the pool holds"`
	Objects   int           `getopt:"--objects=N how many objects in a group"`
	Timeout   int64         `getopt:"--timeout=N seconds a run gets when the caller names none"`
	DefAge    time.Duration `getopt:"--defage=DURATION how old the definitions cache can get"`
	DefCache  string        `getopt:"--defcache=PATH location of the definitions cache"`
	DefSource string        `getopt:"--defsource=URL location of the definitions"`
	Version   bool          `getopt:"--version show the version and exit"`
}

func defaultFlags() *rundFlags {
	return &rundFlags{
		// Loopback, and deliberately.  The contract carries no credentials,
		// so anything that can reach this daemon can run arbitrary code in
		// this process's interpreter; a caller that wants it reachable from
		// elsewhere says so and has decided that.
		Addr: "127.0.0.1:9701",

		// Two groups of four.  slbench asks for nineteen objects and halves
		// the request until a backend grants it -- nineteen, nine, four --
		// and runs with what it gets, its searches sharing fewer rounds; four
		// is also what slrun and a script with a helper or two need.  Two
		// groups so that a second caller is served rather than queued,
		// which is the whole difference between the pool being a pool and
		// being a lock.  Objects cost a struct here, so the number is not
		// bounded by anything but taste.
		Groups:  2,
		Objects: 4,

		Timeout:   30,
		DefCache:  definitions.Cache,
		DefSource: definitions.Source,
		DefAge:    time.Hour * 24,
	}
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(argv []string, stdout, stderr io.Writer) int {
	flags := defaultFlags()
	set := getopt.New()
	set.SetProgram("elslrund")
	set.SetParameters("")
	if err := options.RegisterSet("", flags, set); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if err := set.Getopt(append([]string{"elslrund"}, argv...), nil); err != nil {
		fmt.Fprintln(stderr, err)
		set.PrintUsage(stderr)
		return 1
	}

	// Answered before the definitions are loaded, which reaches for a cache
	// file and can fall back to the network.  "which build is this?" must
	// not depend on either being reachable -- a stale or missing cache is
	// one of the things the answer is used to diagnose.  Same reasoning as
	// elslsim's.
	if flags.Version {
		fmt.Fprintln(stdout, buildinfo.VersionLine())
		return 0
	}
	if flags.Groups < 1 || flags.Objects < 1 {
		fmt.Fprintln(stderr, "a pool needs at least one group of at least one object")
		return 1
	}

	// Once, at startup, and not per request.  A daemon that loaded these
	// lazily would stall the first caller on an HTTP fetch and would answer
	// Health -- the liveness check -- before knowing whether it could
	// compile anything at all.
	defs, err := definitions.Load(flags.DefSource, flags.DefCache, flags.DefAge)
	if err != nil {
		fmt.Fprintf(stderr, "cannot load the LSL definitions: %v\n", err)
		return 1
	}
	// The simulator-only builtins (simSetTime, simAutoAdvance) are made
	// known to the parser, so a caller can drive the clocks from the script
	// it sends.  That is the one thing a script can do here that it cannot
	// do in world, and it is offered rather than hidden.  A timer needs
	// neither -- the run moves the virtual clock to its tick -- but a test
	// of something that reads the date has no other way to choose it, and
	// simAutoAdvance is how a script that polls llGetTime between events
	// sees time pass.
	simulator.AddSimFunctions(defs)

	lis, err := net.Listen("tcp", flags.Addr)
	if err != nil {
		fmt.Fprintf(stderr, "cannot serve at %s: %v\n", flags.Addr, err)
		return 1
	}
	s := newServer(defs, buildinfo.VersionLine(), flags.Groups, flags.Objects)
	s.deflt = flags.Timeout

	g := grpc.NewServer()
	scriptv1.RegisterRunnerServer(g, s)
	fmt.Fprintf(stdout, "elslrund serving script.v1 at %s: %d groups of %d objects\n",
		lis.Addr(), flags.Groups, flags.Objects)
	if err := g.Serve(lis); err != nil {
		fmt.Fprintf(stderr, "serving: %v\n", err)
		return 1
	}
	return 0
}
