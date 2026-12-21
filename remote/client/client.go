// Package client is elslcr, the client of the elslc compile service.  It takes
// elslc's options, reads the rc files and the source as elslc does, has the
// server compile it, answers the server's requests for the files the source
// includes, and writes what the server's compile wrote.  See
// elslcpb/elslc.proto for the protocol.
package client

import (
	"context"
	"fmt"
	"io"
	"os"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/backoff"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/quark-idlemind/elsl/internal/buildinfo"
	"github.com/quark-idlemind/elsl/internal/elslc"
	"github.com/quark-idlemind/elsl/remote/elslcpb"
)

// DefaultServer is the server a client uses when neither --server nor
// $ELSLC_SERVER names one.  It is the address elslcd listens on by default.
const DefaultServer = "localhost:7651"

// ServerEnv is the environment variable that names the server.
const ServerEnv = "ELSLC_SERVER"

// Program is the client's name in its diagnostics.
const Program = "elslcr"

type clientFlags struct {
	Server string        `getopt:"--server=ADDR the compile server: HOST:PORT or unix:PATH (default $ELSLC_SERVER, else localhost:7651)"`
	Wait   time.Duration `getopt:"--wait=DURATION how long to wait for the server to be reachable"`
}

// DefaultWait is how long a client waits for an unreachable server.  A server
// restarting into a new binary (see elslcd) is gone for a moment; a compile
// that starts then waits for it rather than failing.
const DefaultWait = 10 * time.Second

// Dial connects to the server at addr.  It is a variable so that a test can
// connect to a server in the same process.
//
// The reconnect backoff is shorter than gRPC's (a second, growing to two
// minutes): the server that is not there is usually one restarting.
var Dial = func(addr string) (*grpc.ClientConn, error) {
	return grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithConnectParams(grpc.ConnectParams{
			Backoff: backoff.Config{
				BaseDelay:  100 * time.Millisecond,
				Multiplier: 1.6,
				Jitter:     0.2,
				MaxDelay:   time.Second,
			},
			MinConnectTimeout: 2 * time.Second,
		}))
}

// waitReady waits up to d for conn to reach its server.
func waitReady(ctx context.Context, conn *grpc.ClientConn, d time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	conn.Connect()
	for {
		state := conn.GetState()
		if state == connectivity.Ready {
			return nil
		}
		if !conn.WaitForStateChange(ctx, state) {
			return fmt.Errorf("not reachable after %v", d)
		}
	}
}

// Run runs the client with the arguments argv (without the program name) and
// returns its exit code: the server's compile's, or 1 if there was none.
func Run(argv []string, stdin io.Reader, stdout, stderr io.Writer) int {
	cflags := &clientFlags{Wait: DefaultWait}
	flags, set, args, code := elslc.ParseArgs(Program, argv, stderr, cflags)
	if code != 0 {
		return code
	}
	addr := cflags.Server
	if addr == "" {
		addr = os.Getenv(ServerEnv)
	}
	if addr == "" {
		addr = DefaultServer
	}
	conn, err := Dial(addr)
	if err != nil {
		fmt.Fprintf(stderr, "%s: %s: %v\n", Program, addr, err)
		return 1
	}
	defer conn.Close()
	c := elslcpb.NewCompilerClient(conn)
	ctx := context.Background()
	ready := func() bool {
		if err := waitReady(ctx, conn, cflags.Wait); err != nil {
			fmt.Fprintf(stderr, "%s: %s: %v\n", Program, addr, err)
			return false
		}
		return true
	}

	if flags.Version {
		fmt.Fprintln(stdout, buildinfo.VersionLine())
		if !ready() {
			return 1
		}
		v, err := c.Version(ctx, &elslcpb.VersionRequest{})
		if err != nil {
			fmt.Fprintf(stderr, "%s: %s: %v\n", Program, addr, err)
			return 1
		}
		fmt.Fprintf(stdout, "server %s: %s\n", addr, v.GetVersion())
		return 0
	}
	// The definitions are the server's: it loads its own, from where its own
	// options say.  Taking these from a client would let any client make the
	// server fetch a URL or write a file of its choosing.
	for _, name := range []string{"defsource", "defcache", "defage"} {
		if set.IsSet(name) {
			fmt.Fprintf(stderr, "%s: --%s is ignored: the server loads its own definitions\n", Program, name)
		}
	}

	elslc.FindRC(elslc.RCPath(flags, args), flags, set, stderr)
	path, data, err := elslc.ReadSource(flags, args, stdin)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if !ready() {
		return 1
	}
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", Program, err)
		return 1
	}
	req := &elslcpb.CompileRequest{
		Path:    path,
		Source:  data,
		Cwd:     cwd,
		Options: elslcpb.NewOptions(flags, elslc.ExpandPreambles(flags)),
	}
	result, err := Compile(ctx, c, req, os.ReadFile)
	if err != nil {
		fmt.Fprintf(stderr, "%s: %s: %v\n", Program, addr, err)
		return 1
	}
	stderr.Write(result.GetStderr())
	stdout.Write(result.GetStdout())
	return int(result.GetExitCode())
}

// Compile has the server compile req, answering each file it asks for with
// readFile, and returns the compile's result.
func Compile(ctx context.Context, c elslcpb.CompilerClient, req *elslcpb.CompileRequest, readFile func(string) ([]byte, error)) (*elslcpb.Result, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stream, err := c.Compile(ctx)
	if err != nil {
		return nil, err
	}
	if err := stream.Send(&elslcpb.ClientMessage{Msg: &elslcpb.ClientMessage_Compile{Compile: req}}); err != nil {
		return nil, err
	}
	for {
		m, err := stream.Recv()
		if err != nil {
			return nil, err
		}
		switch m := m.GetMsg().(type) {
		case *elslcpb.ServerMessage_Result:
			stream.CloseSend()
			return m.Result, nil
		case *elslcpb.ServerMessage_NeedFile:
			path := m.NeedFile.GetPath()
			reply := &elslcpb.FileReply{Path: path}
			if data, err := readFile(path); err != nil {
				reply.Error = err.Error()
			} else {
				reply.Data = data
			}
			if err := stream.Send(&elslcpb.ClientMessage{Msg: &elslcpb.ClientMessage_File{File: reply}}); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("unexpected message from the server: %T", m)
		}
	}
}
