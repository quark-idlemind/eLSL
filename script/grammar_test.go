package script

import (
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"
)

var _ = fmt.Printf

var tests = map[string]bool{}
var verbose bool

func TestMain(m *testing.M) {
	var testNames string
	flag.StringVar(&testNames, "tests", "", "only run these tests")
	flag.BoolVar(&verbose, "verbose", false, "more verbose results")
	flag.Parse()
	if testNames != "" {
		for _, n := range strings.Split(testNames, ",") {
			tests[n] = true
		}
	}
	os.Exit(m.Run())
}

func trim(in string) string {
	var b strings.Builder
	inSpace := false
	for _, c := range in {
		if c == ' ' || c == '\t' || c == '\n' {
			inSpace = true
		} else {
			if inSpace {
				b.WriteString(" ")
				inSpace = false
			}
			b.WriteString(string(c))
		}
	}
	return b.String()
}

const (
	KeepMe  = false
	SkipMe  = true
	Default = KeepMe
)

func readTest(path string) ([]*Test, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return DecodeTest(data)
}

func runTest(name string) bool {
	if len(tests) == 0 {
		return true
	}
	if tests[name] {
		tests[name] = false
		return true
	}
	return false
}

func TestBasic(t *testing.T) {
	fd, err := os.Open("test_cases")
	if err != nil {
		t.Fatal(err)
	}
	names, err := fd.Readdirnames(-1)
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(names)
	failed := map[string]bool{}
	for _, name := range names {
		if !strings.HasPrefix(name, "test") {
			continue
		}
		if !runTest(name) {
			continue
		}
		tests, err := readTest("test_cases/" + name)
		if err != nil {
			failed[name] = true
			t.Fatal(err)
		}
		for i, tt := range tests {
			myname := tt.Name
			if myname == "" {
				if len(tests) > 1 {
					myname = fmt.Sprintf("%s-%d", name, i+1)
				} else {
					myname = name
				}
			}
			t.Run(name+":"+myname, func(t *testing.T) {
				if tt.Run(myname, t) == false {
					failed[name] = true
				}
			})
		}
	}
	for n, v := range tests {
		if v {
			t.Errorf("unknown test: %s", n)
		}
	}
	if len(failed) == 0 {
		return
	}
	names = nil
	for name := range failed {
		names = append(names, name)
	}
	sort.Strings(names)
	fmt.Printf("Failed tests:\n%s\n", strings.Join(names, " "))
}

func (tt *Test) Run(name string, t *testing.T) bool {
	if tt.Skip {
		return true
	}
	ResetLabels()
	ResetVars()
	r := Parse(name, []byte(tt.Input), nil, nil, nil)
	for _, err := range r.Errors {
		t.Logf("Error: %v", err)
	}
	switch {
	case len(tt.Errors) > 0 && len(tt.Output) > 0:
		t.Errorf("internal error, have both ERROR and OUTPUT")
		return true
	case len(tt.Errors) == 0 && len(r.Errors) == 0:
		got := r.Script.String()
		sgot := strings.TrimSpace(trim(got))
		swant := strings.TrimSpace(trim(tt.Output))
		if tt.NoParse {
			// The test of $event produces results that will
			// not parse, but is correct anyhow.  That should
			// be the only test that defines NOPARSE.
			if sgot != swant {
				t.Errorf("\nGot:  %s\nWant: %s", sgot, swant)
				if verbose {
					t.Errorf("Formatted Got:\n%s\n", r.Script)
					t.Errorf("Formatted Want:\n%s\n", tt.Output)
				}
				return false
			}
			return true
		}
		// The test of $event produces results that will
		// not parse, but is correct anyhow.  That should
		// be the only test that defines NOPARSE.
		if sgot != swant {
			t.Errorf("\nGot:  %s\nWant: %s", sgot, swant)
			if verbose {
				t.Errorf("Formatted Got:\n%s\n", r.Script)
				t.Errorf("Formatted Want:\n%s\n", tt.Output)
			}
		}
		if r := Parse(name+".out", []byte(got), nil, nil, nil); len(r.Errors) != 0 {
			t.Errorf("Result does not parse\n%s", got)
			for _, e := range r.Errors {
				t.Error(e)
			}
			return false
		}
		want := Parse(name+".out", []byte(tt.Output), r.Pragmas, nil, nil)
		if  len(want.Errors) != 0 {
			t.Errorf("Want does not parse\n%s", tt.Output)
			for _, e := range r.Errors {
				t.Error(e)
			}
			return false
		}
		if sgot != swant {
			return false
		}
		diffs := want.Script.Compare(r.Script)
		if len(diffs) == 0 {
			return true
		}
		// r.Script.PrintTree("GOT", 0)
		// want.Script.PrintTree("WANT", 0)
		for _, line := range diffs {
			t.Error(line)
		}
t.Errorf("GOT: %v\n", r.Script)
t.Errorf("GOT: %v\n", sgot)
t.Errorf("WANT: %v\n", want.Script)
		return false
	case len(tt.Errors) == 0:
		if r.Fatal {
			t.Error("Fatal errors")
		} else {
			t.Error("errors not marked as fatal")
		}
		return false
	case len(r.Errors) == 0:
		for _, err := range tt.Errors {
			t.Errorf("Did not get error %q", err)
		}
		return false
	case len(tt.Errors) > 0 && len(r.Errors) == 0:
		if r.Fatal {
			t.Error("Fatal errors")
		} else {
			t.Error("errors not marked as fatal")
		}
		return false
	default:
		var b strings.Builder
		for _, err := range r.Errors {
			fmt.Fprintf(&b, "%v\n", err)
		}
		errors := b.String()
		ret := true
		for _, err := range tt.Errors {
			if !strings.Contains(errors, err) {
				ret = false
				t.Errorf("Did not get error %q", err)
			}
		}
		return ret
	}
}

func TestRegressions(t *testing.T) {
	if Default == SkipMe {
		return
	}
	return
	const dir = "regress"
	fd, err := os.Open(dir)
	if err != nil {
		t.Fatalf("%v", err)
	}
	defer fd.Close()
	names, err := fd.Readdirnames(-1)
	if err != nil {
		t.Fatalf("%v", err)
	}
	for _, name := range names {
		if !strings.HasSuffix(name, ".lsl") {
			continue
		}
		input, err := os.ReadFile(dir + "/" + name)
		if err != nil {
			t.Errorf("%v", err)
			continue
		}
		wantb, err := os.ReadFile(dir + "/" + name[:len(name)-3] + "out")
		if err != nil {
			t.Errorf("%v", err)
			continue
		}
		want := string(wantb)
		r := Parse(name, input, nil, nil, nil)
		if len(r.Errors) > 0 {
			for _, err := range r.Errors {
				t.Errorf("%s %v", name, err)
			}
			continue
		}
		got := r.Script.String()
		if got != want {
			t.Errorf("%s:\nGot:\n%s\nWant:\n%s", name, got, want)
		}
	}
}
