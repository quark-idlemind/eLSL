// The elslcd program is the elslc compile server.  It compiles the sources
// elslcr sends it, reading the files they include from the client.  See
// elslcpb/elslc.proto for the protocol.
package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/pborman/getopt/v2"
	"github.com/pborman/options"
	"google.golang.org/grpc"

	"github.com/quark-idlemind/elsl/internal/buildinfo"
	"github.com/quark-idlemind/elsl/remote/client"
	"github.com/quark-idlemind/elsl/remote/elslcpb"
	"github.com/quark-idlemind/elsl/remote/server"
	"github.com/quark-idlemind/elsl/script/definitions"
)

type serverFlags struct {
	Listen    string        `getopt:"--listen=ADDR listen on ADDR: HOST:PORT or unix:PATH"`
	DefAge    time.Duration `getopt:"--defage=DURATION how old the definitions can get"`
	DefCache  string        `getopt:"--defcache=PATH location of the definitions cache"`
	DefSource string        `getopt:"--defsource=URL location of the definitions"`
	Quiet     bool          `getopt:"-q --quiet do not log failed compiles"`
	Version   bool          `getopt:"--version show the version and exit"`
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(argv []string, stdout, stderr io.Writer) int {
	flags := &serverFlags{
		Listen:    client.DefaultServer,
		DefAge:    24 * time.Hour,
		DefCache:  definitions.Cache,
		DefSource: definitions.Source,
	}
	set := getopt.New()
	set.SetProgram("elslcd")
	if err := options.RegisterSet("", flags, set); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if err := set.Getopt(append([]string{"elslcd"}, argv...), nil); err != nil {
		fmt.Fprintln(stderr, err)
		set.PrintUsage(stderr)
		return 1
	}
	if set.NArgs() > 0 {
		set.PrintUsage(stderr)
		return 1
	}
	if flags.Version {
		fmt.Fprintln(stdout, buildinfo.VersionLine())
		return 0
	}

	srv := server.New(flags.DefSource, flags.DefCache, flags.DefAge)
	if !flags.Quiet {
		srv.Log = stderr
	}
	// Load the definitions now, so that a server that cannot get them says
	// so when it starts rather than on its first compile.
	if _, err := srv.Definitions(); err != nil {
		fmt.Fprintf(stderr, "elslcd: definitions: %v\n", err)
		return 1
	}

	lis, err := listen(flags.Listen)
	if err != nil {
		fmt.Fprintf(stderr, "elslcd: %v\n", err)
		return 1
	}
	g := grpc.NewServer()
	elslcpb.RegisterCompilerServer(g, srv)

	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigs
		g.GracefulStop()
	}()
	if err := g.Serve(lis); err != nil {
		fmt.Fprintf(stderr, "elslcd: %v\n", err)
		return 1
	}
	return 0
}

// listen listens on addr, a unix socket if it is "unix:PATH" (or
// "unix://PATH", as gRPC also spells it) and TCP otherwise.
func listen(addr string) (net.Listener, error) {
	path, ok := strings.CutPrefix(addr, "unix:")
	if !ok {
		return net.Listen("tcp", addr)
	}
	path = strings.TrimPrefix(path, "//")
	// A socket left behind by a server that did not shut down cleanly would
	// make the listen fail; remove it, but nothing that is not a socket.
	if fi, err := os.Lstat(path); err == nil {
		if fi.Mode().Type() != fs.ModeSocket {
			return nil, fmt.Errorf("%s: exists and is not a socket", path)
		}
		if err := os.Remove(path); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	lis, err := net.Listen("unix", path)
	// The kernel's answer to a socket path longer than sun_path holds (104
	// bytes on macOS and the BSDs, 108 on Linux) is a bare "invalid argument".
	if err != nil && len(path) >= 104 {
		err = fmt.Errorf("%w (the path is %d bytes; a unix socket path may be at most 103 on some systems)", err, len(path))
	}
	return lis, err
}
