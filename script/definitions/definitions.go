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

	"github.com/quark-idlemind/elsl/internal/paths"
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
	Cache = filepath.Join(paths.Cache(), "lsl_definitions.yaml")
}

type Definitions struct {
	Version         string                    `yaml:"llsd-lsl-syntax-version,omitempty"`
	Enums           map[string]Enum           `yaml:"enums,omitempty"`
	Constants       map[string]Constant       `yaml:"constants,omitempty"`
	Events          map[string]Event          `yaml:"events,omitempty"`
	Functions       map[string]Function       `yaml:"functions,omitempty"`
	Types           map[string]ToolTip        `yaml:"types,omitempty"`
	Controls        map[string]Control        `yaml:"controls,omitempty"`
	BuilderRulesets map[string]BuilderRuleset `yaml:"builder-rulesets,omitempty"`
}

type ToolTip struct {
	Private bool   `yaml:"private,omitempty"`
	ToolTip string `yaml:"tooltip,omitempty"`
}

// Control describes an entry in the controls section (keywords such as
// state, return, etc).  Unlike other sections, its deprecated field is a
// plain boolean rather than the shared deprecated object, because this
// section is copied verbatim to keywords_lsl.xml.
type Control struct {
	Deprecated bool   `yaml:"deprecated,omitempty"` // This keyword has been deprecated.
	ToolTip    string `yaml:"tooltip,omitempty"`
}

// Enum documents the relationship between LSL's functions and constants.
type Enum struct {
	Deprecated     any      `yaml:"deprecated,omitempty"`
	Enum           string   `yaml:"enum,omitempty"`         // The enum portion of this enum+flag.
	Flag           string   `yaml:"flag,omitempty"`         // The flag portion of this enum+flag.
	Mask           string   `yaml:"mask,omitempty"`         // The mask to extract the enum portion of this enum+flag.
	OtherValues    bool     `yaml:"other-values,omitempty"` // This parameter accepts values outside the defined enum.
	Prefix         string   `yaml:"prefix,omitempty"`       // The prefix common to all member constants.
	SLuaDeprecated any      `yaml:"slua-deprecated,omitempty"`
	SpecialMembers []string `yaml:"special-members,omitempty,flow"` // Valid member names whose value violates the validation rules.
	ToolTip        string   `yaml:"tooltip,omitempty"`
	Type           string   `yaml:"type,omitempty"` // One of: enum, flag, enum+flag, param-dict, param-list.
}

type Constant struct {
	Access         string          `yaml:"access,omitempty"`  // Access mode: arg, read, write, or read/write.
	Default        any             `yaml:"default,omitempty"` // The default value.
	Deprecated     any             `yaml:"deprecated,omitempty"`
	Details        string          `yaml:"details,omitempty"`        // Additional information.
	Enum           string          `yaml:"enum,omitempty"`           // A category of constants valid for this value.
	MemberOf       []string        `yaml:"member-of,omitempty,flow"` // The enums this constant is a member of, if any.
	PrettyName     string          `yaml:"pretty-name,omitempty"`    // Override the auto-generated property alias when used as a table-ruleset key.
	Private        bool            `yaml:"private,omitempty"`        // Should this constant be omitted from the generated documentation.
	Range          []any           `yaml:"range,omitempty,flow"`     // The start and end values.
	SLuaDeprecated any             `yaml:"slua-deprecated,omitempty"`
	SLuaRemoved    bool            `yaml:"slua-removed,omitempty"`
	SLuaType       string          `yaml:"slua-type,omitempty"`
	ToolTip        string          `yaml:"tooltip,omitempty"`
	Type           string          `yaml:"type,omitempty"`
	Value          string          `yaml:"value,omitempty"`
	Values         []ConstantValue `yaml:"values,omitempty"`     // A list of values associated to the constant.
	ValueType      string          `yaml:"value-type,omitempty"` // For rule-tag constants, the type of the value that follows this constant in the list.
}

// ConstantValue is one of the values associated to a Constant.
type ConstantValue struct {
	Access    string `yaml:"access,omitempty"`     // Access mode: arg, read, write, or read/write.
	Default   any    `yaml:"default,omitempty"`    // The default value.
	Details   string `yaml:"details,omitempty"`    // Additional information.
	Enum      string `yaml:"enum,omitempty"`       // A category of constants valid for this value.
	Name      string `yaml:"name,omitempty"`       // The name of this value.
	Range     []any  `yaml:"range,omitempty,flow"` // The start and end values.
	ValueType string `yaml:"value-type,omitempty"` // For rule-tag constants, the type of the value that follows this constant in the list.
}

type Event struct {
	Arguments         []map[string]Type `yaml:"arguments,omitempty,flow"`
	Categories        []string          `yaml:"categories,omitempty,flow"` // The categories the event belongs to.
	Deprecated        any               `yaml:"deprecated,omitempty"`
	DetectedSemantics bool              `yaml:"detected-semantics,omitempty"` // If true, the event or function is involved in the DetectedEvent wrapper in SLua
	SLuaDeprecated    any               `yaml:"slua-deprecated,omitempty"`
	SLuaRemoved       bool              `yaml:"slua-removed,omitempty"`
	ToolTip           string            `yaml:"tooltip,omitempty"`
	UsesEnum          any               `yaml:"uses-enum,omitempty"` // An enum name (string) or list of constant names ([]string).
}

type Type struct {
	AssetSemantics    bool   `yaml:"asset-semantics,omitempty"`     // If true this argument represents an inventory item and can accept either name or uuid
	BoolSemantics     bool   `yaml:"bool-semantics,omitempty"`      // If true then the returned integer represents a boolean 1 or 0
	EnumSemantics     string `yaml:"enum-semantics,omitempty"`      // This argument's integer value represents a value of the named enum
	IndexSemantics    bool   `yaml:"index-semantics,omitempty"`     // If true then the returned integer from this function represents 0 based index
	ParamSemantics    string `yaml:"param-semantics,omitempty"`     // This argument's list value represents a parameter list to set
	ParamGetSemantics string `yaml:"param-get-semantics,omitempty"` // This argument's list value represents a parameter list to get
	Range             []any  `yaml:"range,omitempty,flow"`          // The minimum and maximum valid values as [min, max]
	Ruleset           string `yaml:"ruleset,omitempty"`             // Name of a builder-ruleset for automatic dict-to-list coercion
	SLuaType          string `yaml:"slua-type,omitempty"`
	ToolTip           string `yaml:"tooltip,omitempty"`
	Type              string `yaml:"type,omitempty"`
}

type Function struct {
	Arguments          []map[string]Type `yaml:"arguments,omitempty,flow"`
	AssetSemantics     bool              `yaml:"asset-semantics,omitempty"`     // If true this argument represents an inventory item and can accept either name or uuid
	BoolSemantics      bool              `yaml:"bool-semantics,omitempty"`      // If true then the returned integer represents a boolean 1 or 0
	Categories         []string          `yaml:"categories,omitempty,flow"`     // The categories the function belongs to.
	Deprecated         any               `yaml:"deprecated,omitempty"`          // Has this function been deprecated.
	DetectedSemantics  bool              `yaml:"detected-semantics,omitempty"`  // If true, the event or function is involved in the DetectedEvent wrapper in SLua
	Energy             float64           `yaml:"energy,omitempty"`              // Script energy consumed by the function. (When in doubt just use 10.0)
	EnumSemantics      string            `yaml:"enum-semantics,omitempty"`      // The returned integer represents a value of the named enum.
	Experience         bool              `yaml:"experience,omitempty"`          // If true, this function requires an experience to be set for the script to compile.
	FuncID             int               `yaml:"func-id,omitempty"`             // The LSO function identifier, (See comment at the top of this file.)
	GodMode            bool              `yaml:"god-mode,omitempty"`            // If true, this function can only be executed in god mode.
	IndexSemantics     bool              `yaml:"index-semantics,omitempty"`     // If true then the returned integer from this function represents 0 based index
	LindenExperience   bool              `yaml:"linden-experience,omitempty"`   // If true, this function requires a linden-owned experience.
	MonoSleep          float64           `yaml:"mono-sleep,omitempty"`          // Sleep in the mono script runtime
	MustUse            bool              `yaml:"must-use,omitempty"`            // If true or `pure` is true, then the functions return value should not be discarded, as it serves no other purpose
	Native             bool              `yaml:"native,omitempty"`              // If true, this function must use a native implementation for non-LSO VMs.
	OtherValues        bool              `yaml:"other-values,omitempty"`        // Overwrites the other-values field in the category of constants.
	ParamGetSemantics  string            `yaml:"param-get-semantics,omitempty"` // The returned list represents a list of the requested parameter values.
	Private            bool              `yaml:"private,omitempty"`             // Should this function be omitted from the generated documentation.
	Pure               bool              `yaml:"pure,omitempty"`                // Is the function guaranteed to have no side effects.
	RequiresPermission []string          `yaml:"requires-permission,omitempty"`
	Return             string            `yaml:"return,omitempty"`          // Return type of the function.
	Sleep              float64           `yaml:"sleep,omitempty"`           // Additional sleep time imposed by the script after this function completes.
	SluaDeprecated     any               `yaml:"slua-deprecated,omitempty"` // Has this function or event been deprecated in SLua.
	SluaRemoved        bool              `yaml:"slua-removed,omitempty"`    // Has this function or event been removed in SLua.
	SluaReturn         string            `yaml:"slua-return,omitempty"`     // More specific return type for slua type-checking.
	SluaType           string            `yaml:"slua-type,omitempty"`       // More specific argument type for slua type-checking.
	ToolTip            string            `yaml:"tooltip,omitempty"`
	TypeArguments      []string          `yaml:"type-arguments,omitempty"` // type variables used for generic type-checking this slua function.
	UsesEnum           any               `yaml:"uses-enum,omitempty"`      // An enum name (string) or list of constant names ([]string).
}

// BuilderRuleset is a ruleset that codegens into a fluent-builder SLua class.
type BuilderRuleset struct {
	DispatchFn   string                 `yaml:"dispatch-fn,omitempty"`        // (table only) ll.* function name whose signature drives code generation.
	Enum         string                 `yaml:"enum,omitempty"`               // Name of the LSL enum backing this ruleset.
	FillerTokens []string               `yaml:"filler-tokens,omitempty,flow"` // (table optional) Tokens stripped from member names when generating pretty property aliases.
	FlagEnum     string                 `yaml:"flag-enum,omitempty"`          // (table optional) Name of the LSL flag enum whose bits are exposed as boolean properties.
	FlagField    string                 `yaml:"flag-field,omitempty"`         // (table optional) Name of the integer property that flag-enum bits are ORed into.
	FlagMask     string                 `yaml:"flag-mask,omitempty"`          // (table optional) Suffix stripped from each flag constant name before tokenizing.
	LuaFn        string                 `yaml:"lua-fn,omitempty"`             // (table only) Lua function name exposed in lua-module.
	LuaModule    string                 `yaml:"lua-module,omitempty"`         // (table only) Lua global module name.
	LuaType      string                 `yaml:"lua-type,omitempty"`           // (table only) Lua type name within the module.
	Rules        map[string]BuilderRule `yaml:"rules,omitempty"`              // (builder only) Map of rule constant names to their rule definitions.
	Type         string                 `yaml:"type,omitempty"`               // The kind of fluent interface this ruleset generates: builder or table.
}

// BuilderRule is one rule of a builder-type BuilderRuleset.
type BuilderRule struct {
	FaceTarget  bool             `yaml:"face-target,omitempty"`  // This rule targets a specific face.
	MethodName  string           `yaml:"method-name,omitempty"`  // Override the derived SLua builder method name.
	Nullable    bool             `yaml:"nullable,omitempty"`     // This rule's params may all be NULL.
	Params      [][]string       `yaml:"params,omitempty,flow"`  // An array of parameter [type, name] pairs.
	VariantEnum string           `yaml:"variant-enum,omitempty"` // Name of the LSL enum whose members key into each variant's applies-to.
	Variants    []BuilderVariant `yaml:"variants,omitempty"`     // Variants whose additional params depend on the discriminator value.
	VariantsOn  string           `yaml:"variants-on,omitempty"`  // Name of the discriminator parameter (must appear in params).
}

// BuilderVariant is one variant of a BuilderRule with a discriminator.
type BuilderVariant struct {
	AppliesTo []string   `yaml:"applies-to,omitempty,flow"` // Members of the rule's variant-enum for which this variant applies.
	Params    [][]string `yaml:"params,omitempty,flow"`     // An array of parameter [type, name] pairs.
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
	d.Enums = nil
	d.Types = nil
	d.Controls = nil
	d.BuilderRulesets = nil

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
			// Deprecation is kept: elslc warns about a call to a deprecated
			// builtin (llRemoteLoadScript and friends still compile in SL but
			// do nothing except shout at runtime).  Dropping it here is why
			// that warning had no data to work from.
			Deprecated: f.Deprecated,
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
