// Package definitions is used to read and write lsl_definitions.yaml files.
package definitions

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

var Verbose bool

func vprintf(format string, v ...any) {
	if Verbose {
		fmt.Fprintf(os.Stderr, format, v...)
	}
}

// Source is the default source for the lsl_definitions.yaml file.
const Source = "https://raw.githubusercontent.com/secondlife/lsl-definitions/refs/heads/main/lsl_definitions.yaml"

// Schema is the json schema for the lsl_definitions.yaml file.
const Schema = "https://raw.githubusercontent.com/secondlife/lsl-definitions/refs/heads/main/lsl_definitions.schema.json"

var Cache string

func init() {
	home, err := os.UserHomeDir()
	if err != nil {
		home = os.Getenv("HOME")
	}
	Cache = filepath.Join(home, ".cache", "lslparse", "lsl_definitions.yaml")
}

type Definitions struct {
	Version   string              `yaml:"llsd-lsl-syntax-version,omitempty"`
	Constants map[string]Constant `yaml:"constants,omitempty"`
	Events    map[string]Event    `yaml:"events,omitempty"`
	Functions map[string]Function `yaml:"functions,omitempty"`
	Types     map[string]ToolTip  `yaml:"types,omitempty"`
	Controls  map[string]ToolTip  `yaml:"controls,omitempty"`
}

type ToolTip struct {
	Private bool   `yaml:"private,omitempty"`
	ToolTip string `yaml:"tooltip,omitempty"`
}

type Constant struct {
	Deprecated     any    `yaml:"deprecated,omitempty"`
	Private        bool   `yaml:"private,omitempty"` // Should this function be omitted from the generated documentation.
	SLuaDeprecated any    `yaml:"slua-deprecated,omitempty"`
	SLuaRemoved    bool   `yaml:"slua-removed,omitempty"`
	SLuaType       string `yaml:"slua-type,omitempty"`
	ToolTip        string `yaml:"tooltip,omitempty"`
	Type           string `yaml:"type,omitempty"`
	Value          string `yaml:"value,omitempty"`
}

type Event struct {
	Arguments         []map[string]Type `yaml:"arguments,omitempty,flow"`
	Deprecated        any               `yaml:"deprecated,omitempty"`
	DetectedSemantics bool              `yaml:"detected-semantics,omitempty"` // If true, the event or function is involved in the DetectedEvent wrapper in SLua
	SLuaDeprecated    any               `yaml:"slua-deprecated,omitempty"`
	SLuaRemoved       bool              `yaml:"slua-removed,omitempty"`
	ToolTip           string            `yaml:"tooltip,omitempty"`
}

type Type struct {
	AssetSemantics bool   `yaml:"asset-semantics,omitempty"` // If true this argument represents an inventory item and can accept either name or uuid
	BoolSemantics  bool   `yaml:"bool-semantics,omitempty"`  // If true then the returned integer represents a boolean 1 or 0
	IndexSemantics bool   `yaml:"index-semantics,omitempty"` // If true then the returned integer from this function represents 0 based index
	SLuaType       string `yaml:"slua-type,omitempty"`
	ToolTip        string `yaml:"tooltip,omitempty"`
	Type           string `yaml:"type,omitempty"`
}

type Function struct {
	Arguments          []map[string]Type `yaml:"arguments,omitempty,flow"`
	AssetSemantics     bool              `yaml:"asset-semantics,omitempty"`    // If true this argument represents an inventory item and can accept either name or uuid
	BoolSemantics      bool              `yaml:"bool-semantics,omitempty"`     // If true then the returned integer represents a boolean 1 or 0
	Deprecated         any               `yaml:"deprecated,omitempty"`         // Has this function been deprecated.
	DetectedSemantics  bool              `yaml:"detected-semantics,omitempty"` // If true, the event or function is involved in the DetectedEvent wrapper in SLua
	Energy             float64           `yaml:"energy,omitempty"`             // Script energy consumed by the function. (When in doubt just use 10.0)
	Experience         bool              `yaml:"experience,omitempty"`         // If true, this function requires an experience to be set for the script to compile.
	FuncID             int               `yaml:"func-id,omitempty"`            // The LSO function identifier, (See comment at the top of this file.)
	GodMode            bool              `yaml:"god-mode,omitempty"`           // If true, this function can only be executed in god mode.
	IndexSemantics     bool              `yaml:"index-semantics,omitempty"`    // If true then the returned integer from this function represents 0 based index
	LindenExperience   bool              `yaml:"linden-experience,omitempty"`  // If true, this function requires a linden-owned experience.
	MonoSleep          float64           `yaml:"mono-sleep,omitempty"`         // Sleep in the mono script runtime
	MustUse            bool              `yaml:"must-use,omitempty"`           // If true or `pure` is true, then the functions return value should not be discarded, as it serves no other purpose
	Native             bool              `yaml:"native,omitempty"`             // If true, this function must use a native implementation for non-LSO VMs.
	Private            bool              `yaml:"private,omitempty"`            // Should this function be omitted from the generated documentation.
	Pure               bool              `yaml:"pure,omitempty"`               // Is the function guaranteed to have no side effects.
	RequiresPermission []string          `yaml:"requires-permission,omitempty"`
	Return             string            `yaml:"return,omitempty"`          // Return type of the function.
	Sleep              float64           `yaml:"sleep,omitempty"`           // Additional sleep time imposed by the script after this function completes.
	SluaDeprecated     any               `yaml:"slua-deprecated,omitempty"` // Has this function or event been deprecated in SLua.
	SluaRemoved        bool              `yaml:"slua-removed,omitempty"`    // Has this function or event been removed in SLua.
	SluaReturn         string            `yaml:"slua-return,omitempty"`     // More specific return type for slua type-checking.
	SluaType           string            `yaml:"slua-type,omitempty"`       // More specific argument type for slua type-checking.
	ToolTip            string            `yaml:"tooltip,omitempty"`
	TypeArguments      []string          `yaml:"type-arguments,omitempty"` // type variables used for generic type-checking this slua function.
}

func readTo(r io.Reader, b byte) error {
	for {
		var buf [1]byte
		if _, err := r.Read(buf[:]); err != nil {
			return err
		}
		if buf[0] == b {
			return nil
		}
	}
}

func decodeString(s string) (ret string) {
	defer func() {
		ret = strings.ReplaceAll(ret, `"`, `\"`)
	}()
	var b string
	o := s
	for len(s) > 0 {
		x := strings.Index(s, `\`)
		if x < 0 {
			return b + s
		}
		b += s[:x]
		s = s[x+1:]
		if len(s) == 0 {
			return b
		}
		switch s[0] {
		case 'u':
			if len(s) < 7 || s[1] != '{' || s[6] != '}' {
				vprintf("Cannot decode: %s\n", o)
				return b
			}
			n, err := strconv.ParseInt(s[2:6], 16, 64)
			if err != nil {
				panic(err)
			}
			b += string(rune(n))
			s = s[7:]
		case 'x':
			if len(s) < 3 {
				vprintf("Cannot decode: %s\n", o)
				return b
			}
			n, err := strconv.ParseInt(s[1:3], 16, 64)
			if err != nil {
				panic(err)
			}
			b += string(rune(n))
			s = s[3:]
		case 'r':
			b += "\r"
			s = s[1:]
		case 'n':
			b += "\n"
			s = s[1:]
		case 't':
			b += "\t"
			s = s[1:]
		default:
			vprintf("Cannot decode: %s\n", o)
		}
	}
	return b
}

func open(path string) (io.ReadCloser, error) {
	// First, just try to open the path
	fp, oerr := os.Open(path)
	if oerr == nil {
		vprintf("Opened %s\n", path)
		return fp, nil
	}
	url, err := url.Parse(path)
	if err != nil {
		// Return the error for Open rather than from url.Parse
		return nil, oerr
	}
	switch url.Scheme {
	case "file":
		vprintf("Open %s\n", url.Path)
		return os.Open(url.Path)
	case "http", "https":

		vprintf("Fetching %v\n", url)
		resp, err := http.Get(url.String())
		if err != nil {
			return nil, err
		}
		return resp.Body, nil
	default:
		// Unsupported scheme
		return nil, oerr
	}
}

// Read reads the lsl_definitions.yaml from fp.  It either returns the read
// definitions or nil and an error.
func Read(fp io.Reader) (*Definitions, error) {
	// The definitions file starts:
	//	%YAML 1.2
	//	---
	//	# yaml-language-server: ...
	// Read until we get a '#' then until we get a '\n'
	if err := readTo(fp, '#'); err != nil {
		return nil, err
	}
	if err := readTo(fp, '\n'); err != nil {
		return nil, err
	}
	d := yaml.NewDecoder(fp)
	// d.KnownFields(true)
	var defs Definitions
	if err := d.Decode(&defs); err != nil {
		return nil, err
	}

	for name, c := range defs.Constants {
		if c.Type == "string" {
			c.Value = decodeString(c.Value)
			defs.Constants[name] = c
		}
	}

	return &defs, nil
}

func cleanArguments(args []map[string]Type) {
	for _, arg := range args {
		for name, a := range arg {
			arg[name] = Type{
				Type: a.Type,
			}
		}
	}
}

// Cache writes a minimized cached version of d to w.
// A side effect is all unnecessary fields in d are removed.
func (d *Definitions) Cache(w io.Writer) error {
	// There needs to be at least one comment in the output
	fmt.Fprint(w, "#\n")
	d.Types = nil
	d.Controls = nil

	for name, c := range d.Constants {
		if c.Type == "string" {
			c.Value = strings.ReplaceAll(c.Value, "\n", `\n`)
			// c.Value = strconv.Quote(c.Value)
			// c.Value = strings.ReplaceAll(c.Value, `\u`, `\\u`)
			// c.Value = c.Value[1 : len(c.Value)-1]
		}
		d.Constants[name] = Constant{
			Type:  c.Type,
			Value: c.Value,
		}
	}
	for name, e := range d.Events {
		cleanArguments(e.Arguments)
		d.Events[name] = Event{
			Arguments: e.Arguments,
		}
	}
	for name, f := range d.Functions {
		cleanArguments(f.Arguments)
		d.Functions[name] = Function{
			Arguments: f.Arguments,
			Return:    f.Return,
		}
	}
	out, err := yaml.Marshal(d)
	if err == nil {
		_, err = w.Write(out)
	}
	return err
}

// CacheFile writes a minimized cached version of d to path.
// A side effect is all unnecessary fields in d are removed.
func (d *Definitions) CacheFile(path string) error {
	fp, err := os.Create(path)
	if err != nil {
		return err
	}
	defer fp.Close()
	return d.Cache(fp)
}

// readCache parses the cache file ignoring its age.  It returns nil if cache
// is empty, missing, or unreadable.
func readCache(cache string) *Definitions {
	if cache == "" {
		return nil
	}
	fp, err := os.Open(cache)
	if err != nil {
		return nil
	}
	defer fp.Close()
	vprintf("Opened %s\n", cache)
	defs, _ := Read(fp)
	return defs
}

// CheckCache returns the parsed cache file or nil if it is missing or older than age.
// Cache must e a filepath and not a URL.
func CheckCache(cache string, age time.Duration) *Definitions {
	if cache == "" {
		return nil
	}
	fi, err := os.Stat(cache)
	if err != nil {
		return nil
	}
	if fi.ModTime().Add(age).Before(time.Now()) {
		return nil
	}
	return readCache(cache)
}

// Load returns the defintions read from source if cache does not exist or cache
// is older than age.  If cache is younger than age then the defintions read
// from cache are return.  If the defintions are read from source and cache is
// not empty then the definitions are cached at cache.  If saving the cache
// fails the definitions and the cache error are both returned.
func Load(source, cache string, age time.Duration) (*Definitions, error) {
	if defs := CheckCache(cache, age); defs != nil {
		return defs, nil
	}
	fp, err := open(source)
	if err != nil {
		// The source is unreachable (e.g. offline).  Fall back to a stale
		// cache if one exists rather than failing outright.
		if defs := readCache(cache); defs != nil {
			vprintf("Source %s unavailable (%v); using stale cache %s\n", source, err, cache)
			return defs, nil
		}
		return nil, err
	}
	defer fp.Close()
	defs, err := Read(fp)
	if err != nil {
		// The fetched data was unusable; prefer a stale cache to nothing.
		if cdefs := readCache(cache); cdefs != nil {
			vprintf("Source %s unusable (%v); using stale cache %s\n", source, err, cache)
			return cdefs, nil
		}
		return nil, err
	}
	if cache == "" {
		return defs, nil
	}
	os.MkdirAll(filepath.Dir(cache), 0755)
	os.Remove(cache)
	vprintf("Writing %s\n", cache)
	return defs, defs.CacheFile(cache)
}
