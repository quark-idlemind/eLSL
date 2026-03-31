package main

import (
	"fmt"
	"os"
	"sort"
	"time"

	"github.com/pborman/options"
	"github.com/quark-idlemind/elsl/script/definitions"
)

type flags struct {
	Source  string        `getopt:"-s --source=PATH Path or URL to lsl_definitions.yaml"`
	Force   bool          `getopt:"-f --force Do not check cache"`
	Cache   string        `getopt:"-c --cache=PATH Path to cached result"`
	NoCache bool          `getopt:"-n --no-cache Do not cache result"`
	Age     time.Duration `getopt:"--age=DURATION how old of cache files we accept"`
}

var opts = &flags{
	Source: definitions.Source,
	Cache:  definitions.Cache,
	Age:    time.Duration(time.Hour * 24),
}

func main() {
	args := options.RegisterAndParse(opts)
	if len(args) != 0 {
		options.Usage()
		os.Exit(1)
	}

	defs, err := definitions.Load(opts.Source, opts.Cache, opts.Age)
	if err != nil {
		if defs == nil {
			fmt.Fprintf(os.Stderr, "loading from source: %v\n", err)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "saving cache: %v\n", err)
	}

	var names []string

	for name := range defs.Constants {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		c := defs.Constants[name]
		if c.Type == "string" {
			fmt.Printf("$const %s = \"%s\"; // %s\n", name, c.Value, c.Type)
		} else {
			fmt.Printf("$const %s = %s; // %s\n", name, c.Value, c.Type)
		}
	}

	names = names[:0]
	for name := range defs.Events {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		e := defs.Events[name]
		fmt.Printf("$event %s(", name)
		for i, arg := range e.Arguments {
			for name, t := range arg {
				if i > 0 {
					fmt.Printf(", ")
				}
				fmt.Printf("%s %s", t.Type, name)
			}
		}
		fmt.Printf(");\n")
	}

	names = names[:0]
	for name := range defs.Functions {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		f := defs.Functions[name]
		if f.Return == "void" {
			f.Return = "$void"
		}
		fmt.Printf("%s %s(", f.Return, name)
		for i, arg := range f.Arguments {
			for name, t := range arg {
				if i > 0 {
					fmt.Printf(", ")
				}
				fmt.Printf("%s %s", t.Type, name)
			}
		}
		fmt.Printf(");\n")
	}
}
