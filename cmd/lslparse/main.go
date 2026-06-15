// The lslparse program transcribes enhanced LSL (Linden Scripting Language)
// into standard LSL.  Enhanced LSL is desinged to make scripting for second
// life more efficient.  Ths lslparse program also provide some level of
// optimization, such as dead code removal,
package main

import (
	"fmt"
	"io"
	"io/ioutil"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pborman/getopt/v2"
	"github.com/pborman/indent"
	"github.com/pborman/options"

	"github.com/quark-idlemind/elsl/code"
	"github.com/quark-idlemind/elsl/script"
	"github.com/quark-idlemind/elsl/script/definitions"
)

var flags = &struct {
	Verbose     bool          `getopt:"-v display additional information"`
	Include     []string      `getopt:"--include -I=PATH[,...] include paths"`
	Preamble    []string      `getopt:"--preamble=PATH[,...] always parse PATH"`
	Define      []string      `getopt:"--define -D=NAME[=VAL][,...] predefine values"`
	Pragma      []string      `getopt:"--pragma -P=NAME[,...] predeclared pragmas"`
	NoCode      bool          `getopt:"-n do not display code, only errors"`
	Comment     bool          `getopt:"-c --comment include original source as a comment"`
	Errors      bool          `getopt:"-e --errors include errors as comments"`
	Elides      bool          `getopt:"--elides show all elides"`
	CXRef       bool          `getopt:"--cxref show identifier cross referene"`
	Obfuscate   bool          `getopt:"--obs obfuscate the output"`
	Decode      bool          `getopt:"--decode just decode the input"`
	Path        string        `getopt:"--path=PATH set source path to PATH"`
	DefAge      time.Duration `getopt:"--defage=DURATION how old the cache can get"`
	DefCache    string        `getopt:"--defcache=PATH location of the definitions cache"`
	DefSource   string        `getopt:"--defsource=URL location of the definitions"`
	NoRC        bool          `getopt:"--norc do not load $HOME/.lslrc"`
	Info        bool          `getopt:"--info show additional information"`
	Standard    bool          `getopt:"--std only accept standard LSL"`
	NoOpt       bool          `getopt:"--noopt do not optimizations"`
	PrettyPrint bool          `getopt:"--pp pritty print (--std and --noopt)"`
}{
	DefCache:  definitions.Cache,
	DefSource: definitions.Source,
	DefAge:    time.Hour * 24,
}

var (
	start    = []byte("//##-- Start of original code.  Do not edit.")
	stop     = []byte("//##-- End of original code.  Do not edit.")
	preMagic = []byte("// Code preprocessed")
)

func expandPath(path string) string {
	if path == "~" {
		path = "${HOME}"
	} else if strings.HasPrefix(path, "~/") {
		path = "${HOME}/" + path[2:]
	}
	return os.ExpandEnv(path)
}

func findRC(path string) {
	dir, err := filepath.Abs(path)
	if err != nil {
		panic(err)
	}
	dict := map[string][]string{}
	if !flags.NoRC {
		path = filepath.Join(os.Getenv("HOME"), ".lslrc")
		if data, err := ioutil.ReadFile(path); err == nil {
			processRC(path, string(data), dict)
		}
		for dir != "/" {
			path := filepath.Join(dir, ".lslrc")
			if data, err := ioutil.ReadFile(path); err == nil {
				processRC(path, string(data), dict)
				break
			}
			dir = filepath.Dir(dir)
		}
	}
	for k, vs := range dict {
		switch k {
		case ".verbose":
			for _, v := range vs {
				switch v {
				case "1":
					if !getopt.IsSet('v') {
						flags.Verbose = true
					}
				case "0":
					if !getopt.IsSet('v') {
						flags.Verbose = false
					}
				default:
					fmt.Fprintf(os.Stderr, ".verbose must be assigned 1 or 0\n")
				}
			}
		case ".include":
			for i, v := range vs {
				vs[i] = expandPath(v)
			}
			flags.Include = vs
		case ".pragma":
			if getopt.IsSet("pragma") {
				flags.Pragma = append(vs, flags.Pragma...)
			} else {
				flags.Pragma = vs
			}
		case ".preamble":
			if getopt.IsSet("preamble") {
				flags.Preamble = append(vs, flags.Preamble...)
			} else {
				flags.Preamble = vs
			}
		default:
			if k[0] == '.' {
				fmt.Fprintf(os.Stderr, "%s: unknown directive\n", k)
			}
			flags.Define = append([]string{k + "=" + strings.Join(vs, " ")}, flags.Define...)
		}
	}
}

func processRC(path, data string, dict map[string][]string) {
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}

		eq := strings.Index(line, "=")
		if eq <= 0 {
			fmt.Fprintf(os.Stderr, "%s: invalid line: %s\n", path, line)
			continue
		}
		value := strings.TrimSpace(line[eq+1:])
		if line[eq-1] == '+' {
			name := strings.TrimSpace(line[:eq-1])
			if name != "" {
				dict[name] = append(dict[name], value)
			}
		} else {
			name := strings.TrimSpace(line[:eq])
			if name != "" {
				dict[name] = []string{value}
			}
		}
	}
}

func main() {
	args := options.RegisterAndParse(flags)
	if len(args) == 0 {
		findRC(".")
	} else {
		findRC(args[0])
	}

	// p is constructed here and populated before the data is read so that
	// all configuration is set before Parse is called.
	p := script.New(nil) // defs loaded later; overwritten below after Load
	p.Verbose = flags.Verbose
	p.ImportPaths = flags.Include
	if flags.Obfuscate {
		p.Obfuscate = true
		p.Newline = ""
		p.Indent = ""
		p.Space = ""
	}

	var data []byte
	var path string
	var err error
	switch len(args) {
	case 0:
		data, err = ioutil.ReadAll(os.Stdin)
	case 1:
		path = args[0]
		data, err = ioutil.ReadFile(path)
	default:
		fmt.Fprintln(os.Stderr, "at most one source file may be given")
		os.Exit(1)
	}
	if flags.Path != "" {
		path = flags.Path
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	var defines []script.Define
	for _, d := range flags.Define {
		var v string
		if x := strings.Index(d, "="); x > 0 {
			v = d[x+1:]
			d = d[:x]
		}
		defines = append(defines, script.Define{
			Name:  d,
			Value: v,
		})
	}

	if tests, err := script.DecodeTest(data); err == nil && len(tests) > 0 {
		if len(tests[0].Input) > 0 {
			data = []byte(tests[0].Input)
		}
		if len(tests) > 1 {
			fmt.Fprintf(os.Stderr, "Skipping all but the first test in the file.")
		}
	}

	data, err = code.Decode(data)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s\n", err)
		os.Exit(1)
	}
	if flags.Decode {
		os.Stdout.Write(data)
		return
	}
	var preamble []byte

	for _, pre := range flags.Preamble {
		predata, err := ioutil.ReadFile(expandPath(pre))
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if len(predata) > 0 {
			preamble = append(preamble, []byte(fmt.Sprintf("#path \"%s\"\n#line 0\n", pre))...)
			preamble = append(preamble, predata...)
		}
	}
	if len(preamble) > 0 {
		data = append(append(preamble, []byte(fmt.Sprintf("#path \"%s\"\n#line 0\n", path))...), data...)
	}
	defs, err := definitions.Load(flags.DefSource, flags.DefCache, flags.DefAge)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	p.Definitions = defs
	p.Pragmas = flags.Pragma
	p.Defines = defines
	if flags.Standard || flags.PrettyPrint {
		p.Pragmas = append(p.Pragmas, "standard")
	}
	if flags.NoOpt || flags.PrettyPrint {
		p.Pragmas = append(p.Pragmas, "no-optimize")
	}
	r := p.Parse(os.Stdout, path, data)
	if flags.Info {
		fmt.Printf("//: Number of optimization 1 passes: %d\n", r.Passes1)
		fmt.Printf("//: Number of optimization 2 passes: %d\n", r.Passes2)
	}
	if len(r.Errors) > 0 {
		var w io.Writer = os.Stderr
		if flags.Errors {
			w = indent.NewWriter(os.Stdout, "// ")
		}
		for _, err := range r.Errors {
			fmt.Fprintf(w, "%s\n", err)
		}
		if !flags.Errors && r.Fatal {
			os.Exit(1)
		}
	}
	if flags.CXRef {
		for _, uid := range r.CXRefIDs {
			var mark string
			if uid.Param {
				mark = "*"
			}
			fmt.Printf("%s%s%s[%d]", mark, uid.Name, uid.Scope, len(r.CXRef[uid]))
			for _, l := range r.CXRef[uid] {
				if l.File == path || l.File == "" {
					fmt.Printf(" %d:%d", l.Line, l.Column)
				} else {
					fmt.Printf(" %s:%d:%d", l.File, l.Line, l.Column)
				}
			}
			fmt.Println()
		}
		return
	}
	if flags.Elides {
		for _, em := range r.Script.Elided {
			if em.Elided() {
				fmt.Printf("%s\n", em.Message)
			}
		}

	}
	r.PrintCallTree()
	if false && flags.Comment {
		fmt.Printf("%s at %s\n", preMagic, time.Now().Local().Format("2006-01-02 15:04:05 MST"))
	}
	if len(r.Comments) > 0 {
		fmt.Println(strings.Join(r.Comments, "\n"))
	}
	if p.Obfuscate {
		flags.Obfuscate = true
	}
	if flags.Obfuscate {
		r.Script.Obfuscate()
	}
	if len(data) > 0 && data[len(data)-1] != '\n' {
		data = append(data, '\n')
	}
	if flags.Comment {
		if flags.Obfuscate {
			data, err := code.Encode(data)
			if err != nil {
				fmt.Fprintf(os.Stderr, "%s\n", err)
				os.Exit(1)
			}
			os.Stdout.Write(data)
			fmt.Println()
		} else {
			fmt.Printf("%s\n", start)
			os.Stdout.Write(indent.Bytes([]byte("// "), data))
			fmt.Printf("%s\n", stop)
		}
	}
	if len(r.Errors) == 0 && !flags.NoCode {
		fmt.Printf("%v", r.Script)
	}
}
