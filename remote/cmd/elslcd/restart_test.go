package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/quark-idlemind/elsl/remote/elslcpb"
)

// startWatcher watches path with a short settle and returns the channel it
// closes and a count of the validations it ran.
func startWatcher(t *testing.T, path string, validate func(string) error) (<-chan struct{}, func() int) {
	t.Helper()
	running, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	n := 0
	w := &binaryWatcher{
		path:   path,
		settle: 50 * time.Millisecond,
		validate: func(p string) error {
			mu.Lock()
			n++
			mu.Unlock()
			return validate(p)
		},
		logf: t.Logf,
	}
	found := make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go w.run(ctx, running, found)
	time.Sleep(100 * time.Millisecond) // let the watch start
	return found, func() int { mu.Lock(); defer mu.Unlock(); return n }
}

func expectFound(t *testing.T, found <-chan struct{}, want bool) {
	t.Helper()
	select {
	case <-found:
		if !want {
			t.Fatal("reported a new binary that is not one")
		}
	case <-time.After(time.Second):
		if want {
			t.Fatal("did not report the new binary")
		}
	}
}

func TestWatcherSeesRenameOver(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "elslcd")
	os.WriteFile(bin, []byte("old"), 0755)
	found, _ := startWatcher(t, bin, func(string) error { return nil })
	os.WriteFile(bin+".tmp", []byte("new"), 0755)
	os.Rename(bin+".tmp", bin)
	expectFound(t, found, true)
}

func TestWatcherSeesRewriteInPlace(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "elslcd")
	os.WriteFile(bin, []byte("old"), 0755)
	found, _ := startWatcher(t, bin, func(string) error { return nil })
	os.WriteFile(bin, []byte("newer"), 0755)
	expectFound(t, found, true)
}

func TestWatcherSeesRemoveAndCreate(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "elslcd")
	os.WriteFile(bin, []byte("old"), 0755)
	found, _ := startWatcher(t, bin, func(string) error { return nil })
	os.Remove(bin)
	time.Sleep(200 * time.Millisecond)
	os.WriteFile(bin, []byte("new"), 0755)
	expectFound(t, found, true)
}

// A neighbour changing, or the binary being touched without changing, is not
// a new binary.
func TestWatcherIgnoresOthers(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "elslcd")
	os.WriteFile(bin, []byte("old"), 0755)
	fi, _ := os.Stat(bin)
	found, validations := startWatcher(t, bin, func(string) error { return nil })
	os.WriteFile(filepath.Join(dir, "elslcr"), []byte("new"), 0755)
	os.Chmod(bin, 0700)
	os.Chtimes(bin, fi.ModTime(), fi.ModTime())
	expectFound(t, found, false)
	if n := validations(); n != 0 {
		t.Errorf("validated %d times", n)
	}
}

// A binary that fails validation is not restarted into, nor tried again until
// it changes; the next good one is.
func TestWatcherRejectsBadBinary(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "elslcd")
	os.WriteFile(bin, []byte("old"), 0755)
	found, validations := startWatcher(t, bin, func(p string) error {
		if data, _ := os.ReadFile(p); string(data) == "bad" {
			return errors.New("bad binary")
		}
		return nil
	})
	os.WriteFile(bin, []byte("bad"), 0755)
	expectFound(t, found, false)
	os.Chmod(bin, 0700) // an event, but the same file
	expectFound(t, found, false)
	if n := validations(); n != 1 {
		t.Errorf("validated %d times, want 1", n)
	}
	os.WriteFile(bin, []byte("good"), 0755)
	expectFound(t, found, true)
}

func TestSessionsWaitForIdle(t *testing.T) {
	s := newSessions()
	isIdle := func() bool {
		select {
		case <-s.idle:
			return true
		default:
			return false
		}
	}
	s.begin()
	s.begin()
	if isIdle() {
		t.Fatal("idle with no restart asked for")
	}
	s.restart()
	if isIdle() {
		t.Fatal("idle with two sessions active")
	}
	s.end()
	if isIdle() {
		t.Fatal("idle with a session active")
	}
	s.end()
	if !isIdle() {
		t.Fatal("not idle once the sessions ended")
	}
	s.begin()
	s.end() // closing idle again would panic
}

const testDefinitions = `#
events:
  state_entry:
    arguments: []
functions:
  llOwnerSay:
    arguments: [{msg: {type: string}}]
`

// buildServer builds this program into path.
func buildServer(t *testing.T, path string) {
	t.Helper()
	if out, err := exec.Command("go", "build", "-o", path, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
}

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

// TestExitWaitsForSession runs a real server, installs a new binary over it
// while a compile is waiting for a file, and wants the compile to finish and
// only then the server to exit, with exitRestart, leaving no socket behind.
func TestExitWaitsForSession(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the server")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "elslcd")
	buildServer(t, bin)
	cache := filepath.Join(dir, "defs.yaml")
	os.WriteFile(cache, []byte(testDefinitions), 0644)

	// A relative socket: an absolute one under the test's temporary
	// directory can be longer than a unix socket path may be.
	t.Chdir(dir)
	log := &lockedBuffer{}
	server := exec.Command(bin, "--listen", "unix:sock", "--defcache", cache, "--defsource", "file:///nonexistent")
	server.Stdout, server.Stderr = log, log
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan struct{})
	go func() { server.Wait(); close(exited) }()
	t.Cleanup(func() {
		server.Process.Kill()
		<-exited
	})

	conn, err := grpc.NewClient("unix:sock", grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	c := elslcpb.NewCompilerClient(conn)
	deadline := time.Now().Add(10 * time.Second)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		_, err := c.Version(ctx, &elslcpb.VersionRequest{})
		cancel()
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the server never answered: %v; its log:\n%s", err, log)
		}
		time.Sleep(50 * time.Millisecond)
	}

	// A compile, left waiting for the file it asked for.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stream, err := c.Compile(ctx)
	if err != nil {
		t.Fatal(err)
	}
	stream.Send(&elslcpb.ClientMessage{Msg: &elslcpb.ClientMessage_Compile{Compile: &elslcpb.CompileRequest{
		Path:    "m.lsl",
		Cwd:     dir,
		Source:  []byte("#include \"h.h\"\ndefault { state_entry() { llOwnerSay(H); } }\n"),
		Options: &elslcpb.Options{},
	}}})
	m, err := stream.Recv()
	if err != nil || m.GetNeedFile() == nil {
		t.Fatalf("want a FileRequest, got %v, %v", m, err)
	}

	// Install a new binary as an install does: a new file renamed over.
	data, err := os.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin+".tmp", data, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(bin+".tmp", bin); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(10 * time.Second)
	for !strings.Contains(log.String(), "has been replaced") {
		if time.Now().After(deadline) {
			t.Fatalf("the server did not notice the new binary; its log:\n%s", log)
		}
		time.Sleep(50 * time.Millisecond)
	}
	select {
	case <-exited:
		t.Fatalf("exited with a session active; log:\n%s", log)
	case <-time.After(500 * time.Millisecond):
	}

	// Finish the compile.
	stream.Send(&elslcpb.ClientMessage{Msg: &elslcpb.ClientMessage_File{File: &elslcpb.FileReply{
		Path: m.GetNeedFile().GetPath(),
		Data: []byte("#define H \"h\"\n"),
	}}})
	m, err = stream.Recv()
	if err != nil || m.GetResult() == nil {
		t.Fatalf("want the Result, got %v, %v; log:\n%s", m, err, log)
	}
	if r := m.GetResult(); r.GetExitCode() != 0 || !strings.Contains(string(r.GetStdout()), `llOwnerSay("h")`) {
		t.Fatalf("compile: %d\n%s\n%s", r.GetExitCode(), r.GetStdout(), r.GetStderr())
	}

	select {
	case <-exited:
	case <-time.After(5 * time.Second):
		t.Fatalf("the server did not exit once the session ended; log:\n%s", log)
	}
	if code := server.ProcessState.ExitCode(); code != exitRestart {
		t.Errorf("exit status %d, want %d; log:\n%s", code, exitRestart, log)
	}
	if _, err := os.Lstat(filepath.Join(dir, "sock")); err == nil {
		t.Errorf("the socket was left behind")
	}
	t.Logf("server log:\n%s", log)
}
