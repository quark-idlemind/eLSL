package client

import (
	"bytes"
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	"github.com/quark-idlemind/elsl/internal/elslc"
	"github.com/quark-idlemind/elsl/remote/elslcpb"
	"github.com/quark-idlemind/elsl/remote/server"
)

// definitionsCache is enough of the LSL definitions for the scripts here.
const definitionsCache = `#
constants:
  TRUE:
    type: integer
    value: "1"
  FALSE:
    type: integer
    value: "0"
events:
  state_entry:
    arguments: []
functions:
  llSay:
    arguments: [{channel: {type: integer}}, {msg: {type: string}}]
  llOwnerSay:
    arguments: [{msg: {type: string}}]
`

// startServer starts a compile server in this process, points Dial at it, and
// returns the definitions cache it uses.
func startServer(t *testing.T) string {
	t.Helper()
	cache := filepath.Join(t.TempDir(), "lsl_definitions.yaml")
	if err := os.WriteFile(cache, []byte(definitionsCache), 0644); err != nil {
		t.Fatal(err)
	}
	// An unreachable source: the cache is fresh, so it is never fetched.
	srv := server.New("file:///nonexistent", cache, time.Hour)
	lis := bufconn.Listen(1 << 20)
	g := grpc.NewServer()
	elslcpb.RegisterCompilerServer(g, srv)
	go g.Serve(lis)
	t.Cleanup(g.Stop)

	old := Dial
	Dial = func(string) (*grpc.ClientConn, error) {
		return grpc.NewClient("passthrough:///bufconn",
			grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return lis.Dial() }),
			grpc.WithTransportCredentials(insecure.NewCredentials()))
	}
	t.Cleanup(func() { Dial = old })
	return cache
}

type outcome struct {
	code           int
	stdout, stderr string
}

func runClient(argv []string, stdin string) outcome {
	var stdout, stderr bytes.Buffer
	code := Run(argv, strings.NewReader(stdin), &stdout, &stderr)
	return outcome{code, stdout.String(), stderr.String()}
}

func runLocal(cache string, argv []string, stdin string) outcome {
	var stdout, stderr bytes.Buffer
	code := elslc.Run(append([]string{"--defcache", cache}, argv...), strings.NewReader(stdin), &stdout, &stderr)
	return outcome{code, stdout.String(), stderr.String()}
}

func write(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
}

// TestSameAsElslc compiles each case with the client and with a local elslc,
// from the same working directory, and wants the same exit code and the same
// bytes on stdout and stderr.
func TestSameAsElslc(t *testing.T) {
	cache := startServer(t)
	dir := t.TempDir()
	t.Chdir(dir)
	inc := filepath.Join(dir, "inc")
	write(t, filepath.Join(dir, "main.lsl"), `#include "local.h"
#include "lib.h"
default { state_entry() { llSay(0, LOCAL + LIB); } }
`)
	write(t, filepath.Join(dir, "local.h"), "#define LOCAL \"local\"\n")
	write(t, filepath.Join(inc, "lib.h"), "#define LIB \"lib\"\n")
	write(t, filepath.Join(dir, "missing.lsl"), `#include "nowhere.h"
default { state_entry() { } }
`)
	write(t, filepath.Join(dir, "pre.lsl"), "integer PRE = 7;\n")
	write(t, filepath.Join(dir, "usepre.lsl"), "default { state_entry() { llSay(PRE, \"x\"); } }\n")
	write(t, filepath.Join(dir, "bad.lsl"), "default { state_entry() { llSay(0 \"x\"); } }\n")
	write(t, filepath.Join(dir, "sub", "nested.lsl"), `#include "near.h"
default { state_entry() { llOwnerSay(NEAR); } }
`)
	write(t, filepath.Join(dir, "sub", "near.h"), "#define NEAR \"near\"\n")
	write(t, filepath.Join(dir, "imp.lsl"), `#import "lib.h"
default { state_entry() { llOwnerSay(LIB); } }
`)

	stdinSrc := "#include \"local.h\"\ndefault { state_entry() { llOwnerSay(LOCAL); } }\n"
	cases := []struct {
		name  string
		argv  []string
		stdin string
	}{
		{"includes", []string{"-I", "inc", "main.lsl"}, ""},
		{"absolute include path", []string{"-I", inc, "main.lsl"}, ""},
		{"deps", []string{"--deps", "-I", "inc", "main.lsl"}, ""},
		{"include missing", []string{"main.lsl"}, ""},
		{"nowhere", []string{"missing.lsl"}, ""},
		{"nowhere as comments", []string{"-e", "missing.lsl"}, ""},
		{"nested dir", []string{"--deps", "sub/nested.lsl"}, ""},
		{"import", []string{"-I", "inc", "imp.lsl"}, ""},
		{"preamble", []string{"--preamble", "pre.lsl", "usepre.lsl"}, ""},
		{"missing preamble", []string{"--preamble", "nope.lsl", "usepre.lsl"}, ""},
		{"syntax error", []string{"bad.lsl"}, ""},
		{"stdin", nil, stdinSrc},
		{"stdin with path", []string{"--path", "sub/x.lsl", "--deps"}, stdinSrc},
		{"cxref", []string{"--cxref", "-I", "inc", "main.lsl"}, ""},
		{"encoded comment", []string{"-c", "--encode", "-I", "inc", "main.lsl"}, ""},
		{"pretty print", []string{"--pp", "-I", "inc", "main.lsl"}, ""},
		{"define", []string{"-D", "LIB=\"d\"", "-D", "LOCAL", "bad.lsl"}, ""},
		{"no such source", []string{"absent.lsl"}, ""},
		{"two sources", []string{"main.lsl", "bad.lsl"}, ""},
		{"decode", []string{"--decode", "main.lsl"}, ""},
		{"no code", []string{"-n", "-I", "inc", "main.lsl"}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			argv := append([]string{"--norc"}, tc.argv...)
			got := runClient(argv, tc.stdin)
			want := runLocal(cache, argv, tc.stdin)
			if got != want {
				t.Errorf("client and elslc differ\nclient: %d\n%s\n--stderr--\n%s\nelslc: %d\n%s\n--stderr--\n%s",
					got.code, got.stdout, got.stderr, want.code, want.stdout, want.stderr)
			}
		})
	}
}

// TestCompileAsksForEachFile follows the protocol from the client's side: the
// server asks for the files in the order the compile reads them, one at a
// time, by the name the compile gives it, and a file that is not there sends it
// on to the next directory of the search path.
func TestCompileAsksForEachFile(t *testing.T) {
	startServer(t)
	conn, err := Dial("")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	files := map[string]string{
		"/inc/a.h": "#include \"b.h\"\n",
		"b.h":      "#define B 1\n",
	}
	var asked []string
	readFile := func(path string) ([]byte, error) {
		asked = append(asked, path)
		if data, ok := files[path]; ok {
			return []byte(data), nil
		}
		return nil, os.ErrNotExist
	}
	flags := elslc.DefaultFlags()
	flags.Include = []string{"/inc"}
	flags.NoCode = true
	req := &elslcpb.CompileRequest{
		Path:    "main.lsl",
		Cwd:     "/src",
		Source:  []byte("#include \"a.h\"\ndefault { state_entry() { llSay(B, \"\"); } }\n"),
		Options: elslcpb.NewOptions(flags, nil),
	}
	result, err := Compile(context.Background(), elslcpb.NewCompilerClient(conn), req, readFile)
	if err != nil {
		t.Fatal(err)
	}
	if result.GetExitCode() != 0 || len(result.GetStderr()) != 0 {
		t.Fatalf("compile failed: %d\n%s", result.GetExitCode(), result.GetStderr())
	}
	// a.h: the source's directory ("main.lsl" is in "."), then ".", then
	// /inc.  b.h: the directory of a.h, then ".", which is where it is.
	want := []string{"a.h", "a.h", "/inc/a.h", "/inc/b.h", "b.h"}
	if strings.Join(asked, " ") != strings.Join(want, " ") {
		t.Errorf("asked for %q, want %q", asked, want)
	}
}

// TestTraceFileIgnored: a client cannot make the server create a file.
func TestTraceFileIgnored(t *testing.T) {
	startServer(t)
	dir := t.TempDir()
	t.Chdir(dir)
	trace := filepath.Join(dir, "trace")
	write(t, "x.lsl", "default { state_entry() { } }\n")
	got := runClient([]string{"--norc", "-D", "TRACE_FILE=" + trace, "x.lsl"}, "")
	if got.code != 0 || !strings.Contains(got.stderr, "TRACE_FILE") {
		t.Errorf("got %d, stderr %q; want 0 and a note about TRACE_FILE", got.code, got.stderr)
	}
	if _, err := os.Stat(trace); err == nil {
		t.Errorf("the server created %s", trace)
	}
}

// TestConcurrentCompiles runs compiles at once, as a server's clients do.  Run
// it under -race.
func TestConcurrentCompiles(t *testing.T) {
	startServer(t)
	conn, err := Dial("")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	c := elslcpb.NewCompilerClient(conn)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			flags := elslc.DefaultFlags()
			src := "#include \"h.h\"\ndefault { state_entry() { llSay(N, \"\"); } }\n"
			req := &elslcpb.CompileRequest{Path: "m.lsl", Cwd: "/", Source: []byte(src), Options: elslcpb.NewOptions(flags, nil)}
			result, err := Compile(context.Background(), c, req, func(path string) ([]byte, error) {
				if path == "h.h" {
					return []byte("#define N " + string(rune('0'+i)) + "\n"), nil
				}
				return nil, os.ErrNotExist
			})
			if err != nil {
				t.Error(err)
				return
			}
			if want := "llSay(" + string(rune('0'+i)) + ","; !strings.Contains(string(result.GetStdout()), want) {
				t.Errorf("compile %d: %s%s does not contain %s", i, result.GetStdout(), result.GetStderr(), want)
			}
		}()
	}
	wg.Wait()
}

// TestUnreachableServer: no server is an error, not an empty compile.
func TestUnreachableServer(t *testing.T) {
	start := time.Now()
	got := runClient([]string{"--norc", "--server", "unix:" + filepath.Join(t.TempDir(), "none"), "--wait", "300ms", "--version"}, "")
	if d := time.Since(start); d < 300*time.Millisecond || d > 5*time.Second {
		t.Errorf("gave up after %v, want about the 300ms --wait asked for", d)
	}
	if got.code == 0 || !strings.Contains(got.stderr, Program) {
		t.Errorf("got %d, stderr %q; want a failure", got.code, got.stderr)
	}
}

// TestWaitsForServer: a client started while the server is down -- as it is
// for a moment while it restarts into a new binary -- waits for it to come up.
func TestWaitsForServer(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir) // a relative socket: the absolute path can be too long
	cache := filepath.Join(dir, "lsl_definitions.yaml")
	if err := os.WriteFile(cache, []byte(definitionsCache), 0644); err != nil {
		t.Fatal(err)
	}
	write(t, "x.lsl", "default { state_entry() { llOwnerSay(\"x\"); } }\n")
	g := grpc.NewServer()
	elslcpb.RegisterCompilerServer(g, server.New("file:///nonexistent", cache, time.Hour))
	t.Cleanup(g.Stop)
	go func() {
		time.Sleep(700 * time.Millisecond)
		lis, err := net.Listen("unix", "sock")
		if err != nil {
			t.Error(err)
			return
		}
		g.Serve(lis)
	}()
	got := runClient([]string{"--norc", "--server", "unix:sock", "x.lsl"}, "")
	if got.code != 0 || !strings.Contains(got.stdout, `llOwnerSay("x")`) {
		t.Errorf("got %d\n%s\n%s", got.code, got.stdout, got.stderr)
	}
}
