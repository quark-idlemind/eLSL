// Package server is the elslc compile service: elslc's compiler behind gRPC,
// reading the files a compile needs from its client.  See elslcpb/elslc.proto
// for the protocol.
package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/quark-idlemind/elsl/internal/buildinfo"
	"github.com/quark-idlemind/elsl/internal/elslc"
	"github.com/quark-idlemind/elsl/remote/elslcpb"
	"github.com/quark-idlemind/elsl/script/definitions"
)

// Server is the Compiler service.  The zero value is not ready: use New.
type Server struct {
	elslcpb.UnimplementedCompilerServer

	defSource, defCache string
	defAge              time.Duration

	// Log, if not nil, receives a line for each compile that fails for a
	// reason other than the source: a broken stream, a compiler panic, a
	// definitions reload that went wrong.
	Log io.Writer

	mu     sync.Mutex
	defs   *definitions.Definitions
	loaded time.Time // when defs was loaded
}

// New returns a Server that loads the LSL definitions as elslc's --defsource,
// --defcache and --defage options say, and loads them again once they are
// older than defAge.
func New(defSource, defCache string, defAge time.Duration) *Server {
	return &Server{defSource: defSource, defCache: defCache, defAge: defAge}
}

func (s *Server) logf(format string, v ...any) {
	if s.Log != nil {
		fmt.Fprintf(s.Log, format+"\n", v...)
	}
}

// Definitions returns the LSL definitions, loading them if they never were or
// are older than the server's defAge.  A reload that fails keeps the
// definitions already loaded: a server whose definitions source went away
// still compiles against the ones it has.
func (s *Server) Definitions() (*definitions.Definitions, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.defs != nil && time.Since(s.loaded) < s.defAge {
		return s.defs, nil
	}
	defs, err := definitions.Load(s.defSource, s.defCache, s.defAge)
	if defs == nil {
		if s.defs != nil {
			s.logf("reloading definitions: %v (keeping the ones loaded %s)", err, s.loaded.Format(time.RFC3339))
			s.loaded = time.Now()
			return s.defs, nil
		}
		return nil, err
	}
	// Load returns the definitions together with an error when only writing
	// the cache failed.  elslc stops on that; a server has its definitions
	// and need not.
	if err != nil {
		s.logf("caching definitions: %v", err)
	}
	s.defs, s.loaded = defs, time.Now()
	return defs, nil
}

// Version answers with the line elslc --version prints.
func (s *Server) Version(context.Context, *elslcpb.VersionRequest) (*elslcpb.VersionReply, error) {
	return &elslcpb.VersionReply{Version: buildinfo.VersionLine()}, nil
}

// Compile runs one compile; see elslcpb.Compiler.
func (s *Server) Compile(stream elslcpb.Compiler_CompileServer) error {
	first, err := stream.Recv()
	if err != nil {
		return err
	}
	req := first.GetCompile()
	if req == nil {
		return status.Error(codes.InvalidArgument, "the first message of a compile must be a CompileRequest")
	}
	flags, preambles, notes := Flags(req.GetOptions())
	files := &clientFiles{stream: stream, cwd: req.GetCwd()}
	var stdout, stderr bytes.Buffer
	for _, n := range notes {
		fmt.Fprintln(&stderr, n)
	}
	code, err := s.compile(flags, req.GetPath(), req.GetSource(), elslc.Env{
		Stdout:    &stdout,
		Stderr:    &stderr,
		Files:     files,
		Preambles: preambles,
		Definitions: func(*elslc.Flags) (*definitions.Definitions, error) {
			return s.Definitions()
		},
	})
	if err != nil {
		s.logf("compile of %s: %v", req.GetPath(), err)
		return status.Error(codes.Internal, err.Error())
	}
	// The stream broke under the compile, which then went on as though each
	// file it asked for were missing.  Its result is not this source's.
	if files.err != nil {
		s.logf("compile of %s: %v", req.GetPath(), files.err)
		return files.err
	}
	return stream.Send(&elslcpb.ServerMessage{Msg: &elslcpb.ServerMessage_Result{Result: &elslcpb.Result{
		Stdout:   stdout.Bytes(),
		Stderr:   stderr.Bytes(),
		ExitCode: int32(code),
	}}})
}

// compile runs elslc.Compile, turning a compiler panic into an error so that
// one source the compiler cannot handle does not take the server down with it.
func (s *Server) compile(flags *elslc.Flags, path string, data []byte, env elslc.Env) (code int, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("compiler panic: %v\n%s", r, debug.Stack())
		}
	}()
	return elslc.Compile(flags, path, data, env), nil
}

// traceFile is the define that makes the compiler write a trace to the file it
// names.  The name would be one in the server's file system, so a client must
// not be able to give it.
const traceFile = "TRACE_FILE"

// Flags returns the elslc options o describes, the preamble files to read, and
// a note for each option the server will not honor.
func Flags(o *elslcpb.Options) (*elslc.Flags, map[string]string, []string) {
	flags := elslc.DefaultFlags()
	var notes []string
	flags.Verbose = o.GetVerbose()
	flags.Include = o.GetInclude()
	preambles := map[string]string{}
	for _, p := range o.GetPreamble() {
		flags.Preamble = append(flags.Preamble, p.GetName())
		preambles[p.GetName()] = p.GetFile()
	}
	for _, d := range o.GetDefine() {
		if name, _, _ := strings.Cut(d, "="); name == traceFile {
			notes = append(notes, "elslcd: the "+traceFile+" define names a file on the server; ignored")
			continue
		}
		flags.Define = append(flags.Define, d)
	}
	flags.Pragma = o.GetPragma()
	flags.NoCode = o.GetNoCode()
	flags.Comment = o.GetComment()
	flags.Errors = o.GetErrors()
	flags.Elides = o.GetElides()
	flags.CXRef = o.GetCxref()
	flags.Encode = o.GetEncode()
	flags.Decode = o.GetDecode()
	flags.Info = o.GetInfo()
	flags.Standard = o.GetStandard()
	flags.NoOpt = o.GetNoOpt()
	flags.PrettyPrint = o.GetPrettyPrint()
	flags.Attribute = o.GetAttribute()
	flags.Walks = o.GetWalks()
	flags.Deps = o.GetDeps()
	return flags, preambles, notes
}

// clientFiles is the client's file system, read over the compile's stream.
type clientFiles struct {
	stream elslcpb.Compiler_CompileServer
	cwd    string // the client's working directory
	err    error  // set once the stream has failed; every read then fails
}

// Abs makes path absolute in the client's file system.
func (f *clientFiles) Abs(path string) (string, error) {
	if filepath.IsAbs(path) || f.cwd == "" {
		return filepath.Clean(path), nil
	}
	return filepath.Join(f.cwd, path), nil
}

// ReadFile asks the client for path and waits for its answer.  A relative path
// is sent as it is: the client reads it relative to its working directory, and
// a read error then names it as a local elslc's would.
func (f *clientFiles) ReadFile(path string) ([]byte, error) {
	if f.err != nil {
		return nil, f.err
	}
	err := f.stream.Send(&elslcpb.ServerMessage{Msg: &elslcpb.ServerMessage_NeedFile{NeedFile: &elslcpb.FileRequest{Path: path}}})
	if err != nil {
		f.err = fmt.Errorf("asking for %s: %w", path, err)
		return nil, f.err
	}
	m, err := f.stream.Recv()
	if err != nil {
		f.err = fmt.Errorf("waiting for %s: %w", path, err)
		return nil, f.err
	}
	reply := m.GetFile()
	switch {
	case reply == nil:
		f.err = status.Errorf(codes.InvalidArgument, "asked for %s, got something other than a FileReply", path)
		return nil, f.err
	case reply.GetPath() != path:
		f.err = status.Errorf(codes.InvalidArgument, "asked for %s, got %s", path, reply.GetPath())
		return nil, f.err
	case reply.GetError() != "":
		return nil, errors.New(reply.GetError())
	}
	return reply.GetData(), nil
}
