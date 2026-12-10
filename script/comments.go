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
	if bytes.HasPrefix(ndata, stop[1:]) {
		return []byte{}, true
	}
	y := bytes.Index(ndata, stop)
	if y < 0 {
		return data, false
	}
	body := ndata[:y]
	if bytes.HasPrefix(body, []byte("// ")) {
		body = body[3:]
	}
	data = bytes.Replace(body, []byte("\n// "), []byte("\n"), -1)
	if len(data) > 0 && data[len(data)-1] != '\n' {
		data = append(data, '\n')
	}
	return data, true

}

// IsEnhanced returns true if data either has been encoded by EncodeData or
// it has a line starting "//@ pre:".
func IsEnhanced(data []byte) bool {
	if bytes.HasPrefix(data, start[1:]) || bytes.Contains(data, start) {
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
	return !t.Skip && !t.NoParse && t.Input == "" && t.Output == "" && t.Result == "" && len(t.Errors) == 0 && len(t.Warns) == 0 && len(t.Comments) == 0 && t.Err == nil
}

// testLines splits a test file into lines, consuming a CRLF as readily as a
// bare LF.
//
// The decoder used to split on '\n' alone, which kept the CR of a CRLF at the
// end of every line.  A keyword line then read "OUTPUT:\r" and matched nothing,
// so a fixture saved on Windows -- or round-tripped through anything that
// rewrites line endings -- lost its section structure: its later cases were
// merged into their predecessors and their assertions with them.  DecodeTest
// printed a complaint to stderr and reported success, so nothing went red and
// the case count simply fell.  Measured on this corpus: respelling all 387 files
// CRLF took 2610 decoded cases down to 1195, of which 1190 then failed for
// reasons that named the program rather than the file's bytes, and 4 of the
// remaining 5 passed having quietly stopped asserting what they were written to
// assert (T30).
//
// A CR that ENDS a line is half of a terminator and is consumed here.  A CR
// anywhere else in a line is data and is kept, which is what lets a fixture pin
// the compiler's CR handling: SL keeps a raw 0x0D inside a string literal (C56),
// and a section whose content is normalized could never say so.  Nothing is lost
// by consuming the trailing one, because the CRLF-in-a-literal that a line
// ending could express is spelled on a SINGLE line in the form elslc itself
// emits -- a raw CR followed by the \n escape -- so it passes through as data.
//
// A file whose lines end with a bare CR (classic Mac) is not split by this at
// all and would arrive as one enormous line; see recognitionLines for how that
// file is told apart from an ordinary source file that happens to be spelled the
// same way.
func testLines(data []byte) []string {
	lines := strings.Split(string(data), "\n")
	for i, line := range lines {
		if strings.HasSuffix(line, "\r") {
			lines[i] = line[:len(line)-1]
		}
	}
	return lines
}

// recognitionLines splits a file for the "is this a test file at all?" question
// ONLY, and it breaks on a bare CR as well as on LF and CRLF.
//
// DecodeTest is handed every file elslc compiles, so its answer for something
// that is not a test file must be (nil, nil) -- no tests, and no error either.
// That contract is what makes the bare-CR refusal below delicate: a source file
// with classic-Mac line endings holds carriage returns and no line feeds, and so
// does a FIXTURE with classic-Mac line endings, and the compiler supports the
// former (normalizeLineEndings and the crmap exist for it -- C54, C56).  Asking
// "does the file contain a CR and no LF" cannot tell them apart, and answering
// with an error refuses a source file elslc compiles perfectly well.
//
// Splitting on the CR too separates them, because the question the recognition
// pass asks is about the FIRST non-blank line: under this splitting a bare-CR
// fixture's first line is `NAME:' or `INPUT:' and a bare-CR source file's is
// `default {'.  So the fixture is refused loudly and the source file is handed
// back untouched.
//
// Moving the check after the recognition pass is not enough on its own, and
// splitting only on LF there would be worse than the bug it replaced: a bare-CR
// fixture would arrive as one line, be judged "not a test file", and vanish with
// no error at all -- which is the silent loss T30 is about, wearing a different
// hat.
//
// It is used for nothing else.  A CR that is not a line ending is data (see
// testLines), and splitting the CONTENT here would destroy it.
func recognitionLines(data []byte) []string {
	s := strings.ReplaceAll(string(data), "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.Split(s, "\n")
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
	// treat the file as not a test file (no error, no tests).  This runs over
	// recognitionLines, which breaks on a bare CR as well, so that the answer is
	// the same for a file however its line endings are spelled.
Check:
	for _, line := range recognitionLines(data) {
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

	// It is a test file.  Bare-CR line endings are not read by testLines, so
	// such a file would arrive as one enormous line and decode as a single case
	// with a preposterous NAME; refuse it instead.  Reaching this only after the
	// recognition pass is what keeps an ordinary source file with the same line
	// endings out of it -- see recognitionLines.
	if bytes.IndexByte(data, '\n') < 0 && bytes.IndexByte(data, '\r') >= 0 {
		return nil, fmt.Errorf("the file has carriage returns and no line feeds -- " +
			"its line endings are bare CRs, which this format does not read")
	}
	lines := testLines(data)

	mode := modeNone
	var tests []*Test
	t := &Test{}

	// The first thing wrong with the file.  Collected rather than returned on
	// the spot so the whole file is still parsed and the caller sees one clear
	// error rather than a truncated test list.
	var decodeErr error
	fail := func(format string, args ...interface{}) {
		if decodeErr == nil {
			decodeErr = fmt.Errorf(format, args...)
		}
	}

	addTest := func() {
		t.Input += t.trailer
		t.Output += t.trailer
		if t.SkipName != "" && t.SkipName != t.Name {
			switch t.Name {
			case "":
				fail("SKIP: names %q but the case it is in has no NAME:", t.SkipName)
			default:
				fail("SKIP: names %q but the case it is in is %q -- "+
					"a SKIP: line has moved, or a case has been renamed without it",
					t.SkipName, t.Name)
			}
		}
		tests = append(tests, t)
		t = &Test{}
		mode = modeNone
	}

	for i, line := range lines {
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
				fail("line %d: indented content without an active section keyword "+
					"(expected NAME:, INPUT:, OUTPUT:, ERROR:, WARN:, COMMENTS:, or "+
					"RESULT: above): %s", i+1, line)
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
			if x <= 0 {
				fail("line %d: malformed INPUT: shorthand %q", i+1, line)
				mode = modeInput
				break
			}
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
			// An unrecognized line is a fixture whose bytes are not what its
			// author thinks they are, and it used to be reported by printing to
			// stderr and returning success -- so the file loaded, the cases it
			// still produced ran, and whatever the line was supposed to say was
			// gone.  That is how the CRLF defect above survived: every keyword
			// line in the file came through here.
			hint := ""
			if strings.ContainsRune(line, '\r') {
				hint = " (it holds a carriage return that is not a line ending)"
			}
			fail("line %d: not a section keyword, a comment, or indented "+
				"content%s: %q", i+1, hint, line)
		}
	}
	if !t.Empty() {
		addTest()
	}
	return tests, decodeErr
}
