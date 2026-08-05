package script

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"strings"

	yindent "github.com/pborman/indent"
)

var Home string

// ELSLCPath is the path to the elslc executable invoked by
// EncodeDataExternal.  It defaults to $HOME/bin/elslc; callers (such as the
// editor helper) may override it with an absolute path or one resolved via
// exec.LookPath.  It is assigned in init, after Home, because a package-level
// initializer would run before Home is set.
var ELSLCPath string

func init() {
	Home = os.Getenv("HOME")
	if Home == "" {
		u, _ := user.Current()
		if u != nil {
			Home = u.HomeDir
		}
	}
	ELSLCPath = Home + "/bin/elslc"
}

var (
	start   = []byte("\n//##-- Start of original code.  Do not edit.\n")
	stop    = []byte("\n//##-- End of original code.  Do not edit.\n")
	myMagic = []byte("//@ pre:")
)

// Encomment wraps data in comments like:
//
//	//##-- Start of original code.  Do not edit.
//	//
//	// $const    V = <1, 2, 3, 4>;
//	// $const V2 = V / 2;
//	//
//	// default { state_entry(){
//	// 	TRUE; FALSE;
//	// 	PI; V; V2;
//	// } }
//	//
//	//##-- End of original code.  Do not edit.
func Encomment(data []byte) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "%s", start[1:])
	yindent.NewWriter(&b, "// ").Write(data)
	s := stop
	if len(data) == 0 || data[len(data)-1] == '\n' {
		s = s[1:]
	}
	fmt.Fprintf(&b, "%s", s)
	return b.Bytes()
}

// EncodeData runs source through the preprocessor and then returns a byte slice
// continaining the the encoded data.  The encoded starts with the original
// source with start and stop lines added and each line given a prefix followed
// the the processed data.
func EncodeData(source []byte) []byte {
	var buf bytes.Buffer

	r := New(nil).Parse(os.Stdout, "", source)
	if len(r.Errors) > 0 {
		w := yindent.NewWriter(&buf, "// ")
		fmt.Fprintf(w, "Errors:\n")
		for _, line := range r.Errors {
			fmt.Fprintf(w, "%s\n", line)
		}
	}
	buf.Write(Encomment(source))
	if !r.Fatal && r.Script != nil {
		buf.Write(r.Script.Bytes())
	}
	data := buf.Bytes()
	for len(data) > 1 && data[len(data)-1] == '\n' && data[len(data)-2] == '\n' {
		data = data[:len(data)-1]
	}
	return data
}

// Decode unwraps wrapped code.  It returns true if the code was wrapped
// or false if the code was not wrapped.
func DecodeData(data []byte) ([]byte, bool) {
	var ndata []byte
	if bytes.HasPrefix(data, start[1:]) {
		ndata = data[len(start)-1:]
	} else {
		x := bytes.Index(data, start)
		if x < 0 {
			return data, false
		}
		ndata = data[x+len(start):]
	}
	y := bytes.Index(ndata, stop)
	if y < 0 {
		return data, false
	}
	data = bytes.Replace(ndata[3:y], []byte("\n// "), []byte("\n"), -1)
	if len(data) > 0 && data[len(data)-1] != '\n' {
		data = append(data, '\n')
	}
	return data, true

}

// IsEnhanced returns true if data either has been encoded by EncodeData or
// it has a line starting "//@ pre:".
func IsEnhanced(data []byte) bool {
	if bytes.Contains(data, start) {
		return true
	}
	i := bytes.Index(data, myMagic)
	switch {
	case i < 0:
		return false
	case i == 0:
		return true
	case data[i-1] == '\n':
		return true
	case i == 3 && bytes.Equal(data[i-3:i], []byte("// ")):
		return true
	case i > 3 && bytes.Equal(data[i-4:i], []byte("\n// ")):
		return true
	default:
		return false
	}
}

// EncodeDataExternal runs data through the external elslc binary (ELSLCPath)
// with the given flags and returns its standard output.  A non-nil error is
// returned only when elslc cannot be executed or exits non-zero; in that
// case the returned bytes are a comment block describing the failure.  Note
// that compile errors are not reported this way: when "-e" is passed elslc
// exits zero and emits the errors as comments, so err is nil for them.
func EncodeDataExternal(data []byte, flags ...string) ([]byte, error) {
	cmd := exec.Command(ELSLCPath, flags...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	cmd.Stdin = bytes.NewReader(data)
	if err := cmd.Run(); err != nil {
		var w bytes.Buffer
		fmt.Fprintf(&w, "Failed: %v\n", err)
		w.Write(stderr.Bytes())
		w.Write(stdout.Bytes())
		return w.Bytes(), err
	}
	data = stdout.Bytes()
	for len(data) > 1 && data[len(data)-1] == '\n' && data[len(data)-2] == '\n' {
		data = data[:len(data)-1]
	}
	return data, nil
}

type Test struct {
	Name     string
	Skip     bool
	SkipName string // the name SKIP: carried, "" if it carried none
	NoParse  bool   // true if the result is not expected to parse
	Input    string
	Output   string
	Errors   []string
	Warns    []string
	Comments []string
	Result   string
	Err      error
	trailer  string
}

// Empty returns true if all the fields are their zero value excluding Name.
func (t *Test) Empty() bool {
	return !t.Skip && !t.NoParse && t.Input == "" && t.Output == "" && len(t.Errors) == 0 && len(t.Warns) == 0 && len(t.Comments) == 0 && t.Err == nil
}

// DecodeTest parser modes: indented content captured under each section
// keyword (NAME:, INPUT:, OUTPUT:, ERROR:, WARN:, COMMENTS:, RESULT:) is
// appended to the
// matching Test field.  modeNone means no active capturing section.
const (
	modeNone = iota
	modeInput
	modeOutput
	modeError
	modeWarn
	modeComments
	modeName
	modeResult
)

func DecodeTest(data []byte) ([]*Test, error) {
	// If the first non-blank line is not a recognized test keyword,
	// treat the file as not a test file (no error, no tests).
Check:
	for _, line := range strings.Split(string(data), "\n") {
		switch line {
		case "":
		case "NAME:", "INPUT:", "OUTPUT:", "ERROR:", "WARN:", "COMMENTS:", "SKIP:", "NOPARSE:", "RESULT:":
			break Check
			// recognized -- proceed to full parse below
		default:
			if strings.HasPrefix(line, "NAME:") || strings.HasPrefix(line, "INPUT:") {
				break Check
			}
			if !strings.HasPrefix(line, "//") {
				return nil, nil
			}
		}
	}

	mode := modeNone
	var tests []*Test
	t := &Test{}

	// The first mis-named SKIP:.  Collected rather than returned on the spot so
	// the whole file is still parsed and the caller sees one clear error rather
	// than a truncated test list.
	var skipErr error

	addTest := func() {
		t.Input += t.trailer
		t.Output += t.trailer
		if t.SkipName != "" && t.SkipName != t.Name && skipErr == nil {
			switch t.Name {
			case "":
				skipErr = fmt.Errorf("SKIP: names %q but the case it is in has no NAME:", t.SkipName)
			default:
				skipErr = fmt.Errorf("SKIP: names %q but the case it is in is %q -- "+
					"a SKIP: line has moved, or a case has been renamed without it",
					t.SkipName, t.Name)
			}
		}
		tests = append(tests, t)
		t = &Test{}
		mode = modeNone
	}

	for i, line := range strings.Split(string(data), "\n") {
		prefix := func(s string) bool {
			if !strings.HasPrefix(line, s) {
				return false
			}
			line = strings.TrimSpace(line[len(s):])
			return true
		}
		switch {
		case prefix("//"):

		case len(line) == 0:
			switch mode {
			case modeInput:
				t.Input += "\n"
			case modeOutput:
				t.Output += "\n"
			}
		case line[0] == '\t':
			line = line[1:]
			switch mode {
			case modeNone:
				fmt.Fprintf(os.Stderr, "Bad line %d: indented content without an active section keyword (expected NAME:, INPUT:, OUTPUT:, ERROR:, WARN:, COMMENTS:, or RESULT: above): %s\n", i, line)
			case modeInput:
				if t.Input != "" {
					t.Input += "\n"
				}
				t.Input += line
			case modeOutput:
				if t.Output != "" {
					t.Output += "\n"
				}
				t.Output += line
			case modeWarn:
				t.Warns = append(t.Warns, strings.TrimSpace(line))
			case modeComments:
				t.Comments = append(t.Comments, strings.TrimSpace(line))
			case modeError:
				t.Errors = append(t.Errors, line)
			case modeName:
				t.Name = strings.TrimSpace(line)
			case modeResult:
				if t.Result != "" {
					t.Result += "\n"
				}
				t.Result += line
			}
		case line == "NAME:":
			if !t.Empty() {
				addTest()
			}
			mode = modeName
		case prefix("NAME:"):
			if !t.Empty() {
				addTest()
			}
			t.Name = line
			mode = modeNone
		case prefix("SKIP:"):
			// SKIP: may name the case it disarms, and that name is checked
			// against NAME: when the case closes.  It exists because a bare
			// `SKIP:' is IDENTICAL in every case, so anything that reasons
			// about lines rather than cases -- a three-way merge, a
			// de-duplicating editor -- can drop one, or attach one to the
			// wrong case, and leave a file that still parses.  Both have
			// happened here: a merge silently disarmed two live cases, and a
			// conflict resolution left an orphan SKIP: that armed a third.
			// A named SKIP: is unique, so a merge has nothing to collapse, and
			// a misplaced one names a case it is not in and is refused.
			t.Skip = true
			t.SkipName = line
		case line == "NOPARSE:":
			t.NoParse = true
		case line == "INPUT:":
			if !t.Empty() {
				addTest()
			}
			mode = modeInput
		case line == "OUTPUT:":
			mode = modeOutput
		case line == "ERROR:":
			mode = modeError
		case line == "WARN:":
			mode = modeWarn
		case line == "COMMENTS:":
			mode = modeComments
		case line == "RESULT:":
			mode = modeResult
		case prefix("INPUT:"):
			if !t.Empty() {
				addTest()
			}
			if line == "" {
				mode = modeInput
				break
			}
			if line[len(line)-1] != ')' {
				line += "()"
			}
			x := strings.Index(line, "(")
			t.Input = fmt.Sprintf("$hasSideEffect(%s);\n", line[:x])
			t.trailer = fmt.Sprintf(`
default {
	state_entry() {
		%s;
	}
}
`, line)
			mode = modeInput
		default:
			fmt.Fprintf(os.Stderr, "Invalid line: %s\n", line)
		}
	}
	if !t.Empty() {
		addTest()
	}
	return tests, skipErr
}
