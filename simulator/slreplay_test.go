package simulator_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/quark-idlemind/elsl/script"
	"github.com/quark-idlemind/elsl/script/definitions"
	"github.com/quark-idlemind/elsl/simulator"
)

// These tests hold the simulator to what Second Life did.  The probes in
// sl_bench/simdiff/probes were run there by simdiff.py, which kept the answers
// beside them; known.txt lists the cases where the simulator is known to differ
// and why.  A case that differs and is not listed fails, and so does one that is
// listed and does not differ.
//
// They do the same as simdiff.py --replay, without the subprocesses.

const simdiffDir = "../sl_bench/simdiff"

// parseStandard reads src as elslsim --std does, and returns nil if it is refused.
func parseStandard(defs *definitions.Definitions, name, src string) *script.Script {
	p := script.New(defs)
	p.Pragmas = append(p.Pragmas, "no-optimize", "standard")
	r := p.Parse(&bytes.Buffer{}, name, []byte(src))
	if r.Fatal || r.Script == nil || r.Script.Failed || len(r.Script.CheckStandard(defs, name, []byte(src))) > 0 {
		return nil
	}
	return r.Script
}

// runStandard runs src as elslsim --std does and returns what it said, up to a
// run-time error if there is one.  Refused source gives ok false.
// It is stopped after limit.
func runStandard(defs *definitions.Definitions, name, src string, limit time.Duration) (out string, ok bool) {
	scr := parseStandard(defs, name, src)
	if scr == nil {
		return "", false
	}
	var buf bytes.Buffer
	defer func() {
		if recover() != nil {
			out, ok = buf.String(), true
		}
	}()
	sim := simulator.NewStandalone(scr, name, src, &buf)
	defer time.AfterFunc(limit, sim.Abort).Stop()
	sim.DrainTimed("default", simulator.DefaultRunLimit)
	return buf.String(), true
}

func loadDefs(t *testing.T) *definitions.Definitions {
	t.Helper()
	defs, err := definitions.Load(definitions.Source, definitions.Cache, 24*time.Hour)
	if err != nil {
		t.Fatalf("definitions.Load: %v", err)
	}
	return defs
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// knownDiffs reads known.txt: per file, the cases that differ; a script has the
// one case "".
func knownDiffs(t *testing.T) map[string]map[string]bool {
	known := map[string]map[string]bool{}
	for _, l := range strings.Split(readFile(t, simdiffDir+"/known.txt"), "\n") {
		if l == "" || l[0] == '#' {
			continue
		}
		file, c, _ := strings.Cut(l, ": ")
		if known[file] == nil {
			known[file] = map[string]bool{}
		}
		known[file][c] = true
	}
	return known
}

// perScript is how many cases simdiff.py put in a script.  It matters where a case
// leaves something behind for the next.
const perScript = 60

func TestReplayProbes(t *testing.T) {
	defs, known := loadDefs(t), knownDiffs(t)
	_, helpers, _ := strings.Cut(readFile(t, simdiffDir+"/simdiff.py"), "HELPERS = r'''")
	helpers, _, ok := strings.Cut(helpers, "'''")
	if !ok {
		t.Fatal("no HELPERS in simdiff.py")
	}
	files, _ := filepath.Glob(simdiffDir + "/probes/*.probe.sl")
	if len(files) == 0 {
		t.Fatal("no probes")
	}
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".sl")
		t.Run(name, func(t *testing.T) {
			var kept struct {
				Pre []string
				SL  map[string]string
			}
			if err := json.Unmarshal([]byte(readFile(t, f)), &kept); err != nil {
				t.Fatal(err)
			}
			p := &probe{defs: defs, head: strings.Join(kept.Pre, "\n") + helpers, sl: kept.SL, res: map[string]string{}}
			var cases []string
			for _, l := range strings.Split(readFile(t, strings.TrimSuffix(f, ".sl")), "\n") {
				if c := normCase(l); kept.SL[c] != "" {
					cases = append(cases, c)
				}
			}
			if len(cases) < len(kept.SL) {
				t.Errorf("%d of the %d cases with an answer are in the probe", len(cases), len(kept.SL))
			}
			for len(cases) > 0 {
				n := min(perScript, len(cases))
				p.run(cases[:n])
				cases = cases[n:]
			}
			for c, want := range kept.SL {
				for _, w := range []string{"HALT", "REFUSED"} {
					if strings.HasPrefix(want, w) {
						want = w
					}
				}
				switch got := p.res[c]; {
				case got != want && !known[name][c]:
					t.Errorf("%s\n  SL        %s\n  simulator %s", c, want, got)
				case got == want && known[name][c]:
					t.Errorf("%s: listed in known.txt, but the simulator agrees with SL", c)
				}
			}
			for c := range known[name] {
				if _, ok := kept.SL[c]; !ok {
					t.Errorf("%s: listed in known.txt, but it is no case of the probe", c)
				}
			}
		})
	}
}

// normCase is a line of a probe as simdiff.py writes it with the answer.
func normCase(l string) string {
	kind, expr, _ := strings.Cut(l, " ")
	return kind + " " + strings.TrimSpace(expr)
}

// probe runs the cases of a probe file; head is what comes before them.
type probe struct {
	defs *definitions.Definitions
	head string
	sl   map[string]string
	res  map[string]string
}

var probeWrap = map[string]string{"i": "(string)(%)", "f": "zf(%)", "s": "zs(%)", "k": "zs((string)(%))",
	"v": "zv(%)", "r": "zr(%)", "l": "zl(%)"}

func (p *probe) source(cases []string) string {
	src, calls := p.head, ""
	for i, c := range cases {
		kind, expr, _ := strings.Cut(c, " ")
		stmts := ""
		if i := strings.LastIndex(expr, ";;"); i >= 0 {
			stmts, expr = expr[:i], expr[i+2:]
		}
		n := strconv.Itoa(i)
		src += "zc" + n + "() { " + stmts + " zO(\"" + n + "\", " +
			strings.Replace(probeWrap[kind], "%", strings.TrimSpace(expr), 1) + "); }\n"
		calls += "zc" + n + "(); "
	}
	return src + "default { state_entry() { zU = 1; " + calls + "} }\n"
}

var probeAnswer = regexp.MustCompile(`(?m)^(\d+)=(.*)$`)

// run evaluates the cases in one script, but for those that are refused; what
// comes after a case that halts is run in another.
func (p *probe) run(cases []string) {
	if parseStandard(p.defs, "probe.lsl", p.source(cases)) == nil {
		var good []string
		for _, c := range cases {
			if parseStandard(p.defs, "probe.lsl", p.source([]string{c})) == nil {
				p.res[c] = "REFUSED"
			} else {
				good = append(good, c)
			}
		}
		cases = good
	}
	for len(cases) > 0 {
		limit := time.Minute
		for _, c := range cases {
			if strings.HasPrefix(p.sl[c], "HALT it did not say DONE") {
				limit = 2 * time.Second // it runs for ever in SL
			}
		}
		out, _ := runStandard(p.defs, "probe.lsl", p.source(cases), limit)
		for _, m := range probeAnswer.FindAllStringSubmatch(out, -1) {
			i, _ := strconv.Atoi(m[1])
			p.res[cases[i]] = m[2]
		}
		var left []string
		for _, c := range cases {
			if _, ok := p.res[c]; !ok {
				left = append(left, c)
			}
		}
		if len(left) == 0 {
			return
		}
		p.res[left[0]] = "HALT"
		cases = left[1:]
	}
}

func TestReplayScripts(t *testing.T) {
	defs, known := loadDefs(t), knownDiffs(t)
	files, _ := filepath.Glob(simdiffDir + "/probes/ev/*.lsl.sl")
	if len(files) == 0 {
		t.Fatal("no scripts")
	}
	// What slrun shows: nothing after DONE, and not the debug channel.
	said := func(text string) string {
		text = regexp.MustCompile(`(?m)^\[DEBUG\] .*\n?`).ReplaceAllString(text, "")
		text = regexp.MustCompile(`(?m)^DONE$`).Split(text, 2)[0]
		return strings.TrimRight(text, "\n")
	}
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".sl")
		t.Run(name, func(t *testing.T) {
			got, ok := runStandard(defs, name, readFile(t, strings.TrimSuffix(f, ".sl")), time.Minute)
			if !ok {
				t.Fatal("refused")
			}
			got, want := said(got), said(readFile(t, f))
			_, differs := known["ev/"+name]
			if got != want && !differs {
				t.Errorf("\n--- SL\n%s\n--- simulator\n%s", want, got)
			}
			if got == want && differs {
				t.Error("listed in known.txt, but the simulator agrees with SL")
			}
		})
	}
}
