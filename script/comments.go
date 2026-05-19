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

func init() {
	Home = os.Getenv("HOME")
	if Home == "" {
		u, _ := user.Current()
		if u != nil {
			Home = u.HomeDir
		}
	}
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

	r := Parse("", source, nil, nil, nil)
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

func EncodeDataExternal(data []byte, flags ...string) []byte {
	cmd := exec.Command(Home+"/bin/lslparse", flags...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	cmd.Stdin = bytes.NewReader(data)
	err := cmd.Run()
	if err != nil {
		var w bytes.Buffer
		fmt.Fprintf(&w, "Failed: %v\n", err)
		w.Write(stderr.Bytes())
		w.Write(stdout.Bytes())
		return w.Bytes()
	}
	data = stdout.Bytes()
	for len(data) > 1 && data[len(data)-1] == '\n' && data[len(data)-2] == '\n' {
		data = data[:len(data)-1]
	}
	return data
}

type Test struct {
	Name    string
	Skip    bool
	NoParse bool // true if the result is not expected to parse
	Input   string
	Output  string
	Errors  []string
	Result  string
	Err     error
	trailer string
}

// Empty returns true if all the fields are their zero value excluding Name.
func (t *Test) Empty() bool {
	return !t.Skip && !t.NoParse && t.Input == "" && t.Output == "" && len(t.Errors) == 0 && t.Err == nil
}

func DecodeTest(data []byte) ([]*Test, error) {
	// If the first non-blank line is not a recognized test keyword,
	// treat the file as not a test file (no error, no tests).
Check:
	for _, line := range strings.Split(string(data), "\n") {
		switch line {
		case "":
		case "NAME:", "INPUT:", "OUTPUT:", "ERROR:", "SKIP:", "NOPARSE:", "RESULT:":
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

	mode := 0
	var tests []*Test
	t := &Test{}

	addTest := func() {
		t.Input += t.trailer
		t.Output += t.trailer
		tests = append(tests, t)
		t = &Test{}
		mode = 0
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
			;
		case len(line) == 0:
			switch mode {
			case 1:
				t.Input += "\n"
			case 2:
				t.Output += "\n"
			}
		case line[0] == '\t':
			line = line[1:]
			switch mode {
			case 0:
				fmt.Fprintf(os.Stderr, "Bad line %d: %s\n", i, line)
			case 1:
				if t.Input != "" {
					t.Input += "\n"
				}
				t.Input += line
			case 2:
				if t.Output != "" {
					t.Output += "\n"
				}
				t.Output += line
			case 3:
				t.Errors = append(t.Errors, line)
			case 4:
				t.Name = strings.TrimSpace(line)
			case 5:
				if t.Result != "" {
					t.Result += "\n"
				}
				t.Result += line
			}
		case line == "NAME:":
			if !t.Empty() {
				addTest()
			}
			mode = 4
		case prefix("NAME:"):
			if !t.Empty() {
				addTest()
			}
			t.Name = line
			mode = 0
		case line == "SKIP:":
			t.Skip = true
		case line == "NOPARSE:":
			t.NoParse = true
		case line == "INPUT:":
			if !t.Empty() {
				addTest()
			}
			mode = 1
		case line == "OUTPUT:":
			mode = 2
		case line == "ERROR:":
			mode = 3
		case line == "RESULT:":
			mode = 5
		case prefix("INPUT:"):
			if !t.Empty() {
				addTest()
			}
			if line == "" {
				mode = 1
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
			mode = 1
		default:
			fmt.Fprintf(os.Stderr, "Invalid line: %s\n", line)
		}
	}
	if !t.Empty() {
		addTest()
	}
	return tests, nil
}
