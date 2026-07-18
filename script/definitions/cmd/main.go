package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/pborman/options"
	"github.com/quark-idlemind/elsl/script/definitions"
)

type flags struct {
	Source  string        `getopt:"-s --source=PATH Path or URL to lsl_definitions.yaml"`
	Force   bool          `getopt:"-f --force Do not check cache"`
	Cache   string        `getopt:"-c --cache=PATH Path to cached result"`
	NoCache bool          `getopt:"-n --no-cache Do not cache result"`
	Age     time.Duration `getopt:"--age=DURATION how old of cache files we accept"`
	Tips    string        `getopt:"--tips=PATH Write a tooltip file to PATH ('-' for standard output)"`
}

var opts = &flags{
	Source: definitions.Source,
	Cache:  definitions.Cache,
	Age:    time.Duration(time.Hour * 24),
}

func main() {
	args := options.RegisterAndParse(opts)
	if len(args) != 0 {
		options.Usage()
		os.Exit(1)
	}

	if opts.Tips != "" {
		// The cache is minimized and has no tooltips, so always read the
		// source when building a tooltip file.
		defs, err := definitions.Load(opts.Source, "", 0)
		if err != nil {
			fmt.Fprintf(os.Stderr, "loading from source: %v\n", err)
			os.Exit(1)
		}
		if err := writeTipsFile(opts.Tips, defs); err != nil {
			fmt.Fprintf(os.Stderr, "writing %s: %v\n", opts.Tips, err)
			os.Exit(1)
		}
		return
	}

	defs, err := definitions.Load(opts.Source, opts.Cache, opts.Age)
	if err != nil {
		if defs == nil {
			fmt.Fprintf(os.Stderr, "loading from source: %v\n", err)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "saving cache: %v\n", err)
	}

	var names []string

	for name := range defs.Constants {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		c := defs.Constants[name]
		if c.Type == "string" {
			fmt.Printf("$const %s = \"%s\"; // %s\n", name, c.Value, c.Type)
		} else {
			fmt.Printf("$const %s = %s; // %s\n", name, c.Value, c.Type)
		}
	}

	names = names[:0]
	for name := range defs.Events {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		e := defs.Events[name]
		fmt.Printf("$event %s(", name)
		for i, arg := range e.Arguments {
			for name, t := range arg {
				if i > 0 {
					fmt.Printf(", ")
				}
				fmt.Printf("%s %s", t.Type, name)
			}
		}
		fmt.Printf(");\n")
	}

	names = names[:0]
	for name := range defs.Functions {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		f := defs.Functions[name]
		if f.Return == "void" {
			f.Return = "$void"
		}
		fmt.Printf("%s %s(", f.Return, name)
		for i, arg := range f.Arguments {
			for name, t := range arg {
				if i > 0 {
					fmt.Printf(", ")
				}
				fmt.Printf("%s %s", t.Type, name)
			}
		}
		fmt.Printf(");\n")
	}
}

// writeTipsFile writes defs to path as a tooltip file ("-" is stdout).
func writeTipsFile(path string, defs *definitions.Definitions) error {
	if path == "-" {
		return writeTips(os.Stdout, defs)
	}
	fp, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := writeTips(fp, defs); err != nil {
		fp.Close()
		return err
	}
	return fp.Close()
}

// writeTips writes defs as a tooltip file: one entry per name, each an
// unindented term line followed by the tooltip body on indented lines.
// '#' in column 0 is a comment.  An editor that supports tooltip files
// shows the body when the pointer hovers over the term.
func writeTips(w io.Writer, defs *definitions.Definitions) error {
	b := bufio.NewWriter(w)
	fmt.Fprintf(b, "# Tooltip file of LSL definitions.\n")
	fmt.Fprintf(b, "# Generated from %s.  Do not edit.\n\n", opts.Source)

	fmt.Fprintf(b, "# Types.\n")
	for _, name := range sortedKeys(defs.Types) {
		entry(b, name, tipText(defs.Types[name].ToolTip))
	}

	fmt.Fprintf(b, "# Controls.\n")
	for _, name := range sortedKeys(defs.Controls) {
		c := defs.Controls[name]
		lines := []string{tipText(c.ToolTip)}
		if c.Deprecated {
			lines = append(lines, "Deprecated.")
		}
		entry(b, name, lines...)
	}

	fmt.Fprintf(b, "# Constants.\n")
	for _, name := range sortedKeys(defs.Constants) {
		c := defs.Constants[name]
		value := c.Value
		if c.Type == "string" || c.Type == "key" {
			value = strconv.Quote(value)
		}
		entry(b, name,
			fmt.Sprintf("%s %s = %s", c.Type, name, value),
			"",
			tipText(c.ToolTip),
			deprecatedNote(c.Deprecated))
	}

	fmt.Fprintf(b, "# Events.\n")
	for _, name := range sortedKeys(defs.Events) {
		e := defs.Events[name]
		entry(b, name,
			signature("", name, e.Arguments),
			"",
			tipText(e.ToolTip),
			deprecatedNote(e.Deprecated))
	}

	fmt.Fprintf(b, "# Functions.\n")
	for _, name := range sortedKeys(defs.Functions) {
		f := defs.Functions[name]
		lines := []string{
			signature(f.Return, name, f.Arguments),
			"",
			tipText(f.ToolTip),
			deprecatedNote(f.Deprecated),
		}
		if len(f.RequiresPermission) > 0 {
			lines = append(lines, "Requires "+strings.Join(f.RequiresPermission, " or ")+".")
		}
		if f.Experience {
			lines = append(lines, "Requires an experience.")
		}
		if f.GodMode {
			lines = append(lines, "God mode only.")
		}
		if f.Sleep > 0 {
			lines = append(lines, fmt.Sprintf("Sleeps %g seconds.", f.Sleep))
		}
		entry(b, name, lines...)
	}

	return b.Flush()
}

// entry writes one tooltip entry: the term line followed by the body lines
// indented four spaces.  Lines may contain embedded newlines.  Leading and
// trailing blank lines are dropped; if no body text remains the entry is
// skipped entirely, since a term line with an empty body deletes the term.
func entry(b *bufio.Writer, term string, lines ...string) {
	var body []string
	for _, l := range lines {
		body = append(body, strings.Split(l, "\n")...)
	}
	for len(body) > 0 && strings.TrimSpace(body[0]) == "" {
		body = body[1:]
	}
	for len(body) > 0 && strings.TrimSpace(body[len(body)-1]) == "" {
		body = body[:len(body)-1]
	}
	if len(body) == 0 {
		return
	}
	fmt.Fprintf(b, "%s\n", term)
	for _, l := range body {
		if strings.TrimSpace(l) == "" {
			fmt.Fprintf(b, "\n") // interior blank lines are kept in the body
		} else {
			fmt.Fprintf(b, "    %s\n", l)
		}
	}
	fmt.Fprintf(b, "\n")
}

// signature formats an LSL event or function declaration.  Functions with no
// return type (or void) are written without one, as in LSL source.
func signature(ret, name string, args []map[string]definitions.Type) string {
	var sb strings.Builder
	if ret != "" && ret != "void" {
		sb.WriteString(ret)
		sb.WriteString(" ")
	}
	sb.WriteString(name)
	sb.WriteString("(")
	for i, arg := range args {
		for aname, t := range arg {
			if i > 0 {
				sb.WriteString(", ")
			}
			sb.WriteString(t.Type)
			sb.WriteString(" ")
			sb.WriteString(aname)
		}
	}
	sb.WriteString(")")
	return sb.String()
}

// tipText prepares tooltip text from the definitions for display: the
// source embeds literal \n sequences as line breaks (as rendered by the
// Second Life viewer), so expand them into real newlines.
func tipText(s string) string {
	return strings.ReplaceAll(s, `\n`, "\n")
}

// deprecatedNote renders a schema deprecated field, which is either a bare
// true or an object with optional reason and use members.  It returns ""
// when d is nil (not deprecated).
func deprecatedNote(d any) string {
	if d == nil {
		return ""
	}
	s := "Deprecated"
	if m, ok := d.(map[string]any); ok {
		if use, ok := m["use"].(string); ok && use != "" {
			s += "; use " + use + " instead"
		}
		if reason, ok := m["reason"].(string); ok && reason != "" {
			s += " (" + reason + ")"
		}
	}
	return s + "."
}

// sortedKeys returns the keys of m in sorted order.
func sortedKeys[V any](m map[string]V) []string {
	names := make([]string, 0, len(m))
	for name := range m {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
