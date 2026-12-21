// The elslc program transcribes enhanced LSL (Linden Scripting Language)
// into standard LSL.  Enhanced LSL is desinged to make scripting for second
// life more efficient.  Ths elslc program also provide some level of
// optimization, such as dead code removal,
//
// The program itself is internal/elslc, which the compile server and its
// client (remote/) share.
package main

import (
	"os"

	"github.com/quark-idlemind/elsl/internal/elslc"
)

func main() {
	os.Exit(elslc.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
