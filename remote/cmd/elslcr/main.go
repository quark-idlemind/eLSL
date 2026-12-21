// The elslcr program is elslc run on a compile server (elslcd).  It takes
// elslc's options, and --server to say which server; it reads the rc files
// and the source here, the server compiles them, and the files the source
// includes are read here as the server asks for them.  Its output and exit
// code are the server's compile's.
package main

import (
	"os"

	"github.com/quark-idlemind/elsl/remote/client"
)

func main() {
	os.Exit(client.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
