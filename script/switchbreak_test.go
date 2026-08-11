package script

import (
	"strings"
	"testing"
)

// W9208 -- "this $break is in a case of the $switch around it, so it leaves the
// enclosing loop" -- is the half of C65 that has no compile error behind it: the
// $break binds to a loop, the script compiles, and it does something other than
// what a C programmer wrote it to do.  The case file (test-switch-break-label)
// asserts that it FIRES, which is a subset match and can see neither of the two
// things that decide whether the warning is worth having:
//
//   - that it stays silent on the shapes it must not claim -- a $break in a loop
//     nested inside a case, which belongs to that loop and is not a surprise;
//   - that it fires ONCE per $break, which a subset match cannot count, and
//     which a $switch nested in a $switch would otherwise report twice (both
//     lowerings walk the same $break).
//
// countCaseBreakWarns is the whole apparatus: W9208's code, not its prose, so a
// reworded message does not silently stop being counted.
func countCaseBreakWarns(warns []string) int {
	n := 0
	for _, w := range warns {
		if strings.HasPrefix(w, "W9208: ") {
			n++
		}
	}
	return n
}

// A $break inside a loop nested in a case belongs to that loop.  It is not the C
// idiom, nothing about it is surprising, and warning on it would make the
// warning useless in exactly the code that uses $break on purpose.  Both loop
// nestings that test-switch-break-label runs as RESULT cases are repeated here
// for the count, since the case file can only assert presence.
func TestCaseBreakSilentInsideNestedLoop(t *testing.T) {
	for _, c := range []struct{ name, src string }{
		{"for inside a case", `#pragma enhanced
check(integer x) {
    integer j;
    $switch (x) {
    $case 1:
        {
            for (j = 0; j < 3; ++j) {
                if (j == 1) $break;
                llOwnerSay("j");
            }
        }
    }
}
default { state_entry() { check(1); } }`},
		{"do inside a case inside a while", `#pragma enhanced
check(integer x) {
    integer i;
    integer j;
    while (i < 2) {
        ++i;
        $switch (x) {
        $case 1:
            {
                do {
                    ++j;
                    if (j == 2) $break;
                } while (j < 4);
            }
        }
    }
}
default { state_entry() { check(1); } }`},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := parseWarn(t, c.src)
			if n := countCaseBreakWarns(r.Warnings); n != 0 {
				t.Errorf("W9208 fired %d times on a $break that belongs to the "+
					"nested loop: %q", n, r.Warnings)
			}
		})
	}
}

// One warning per $break.  A $switch inside a $switch lowers twice -- the inner
// one first (ExpandSwitchAndSlice walks DepthFirst), then the outer one over the
// If/Block the inner became -- and both walks reach the same *Break.  The mark
// is what stops the second one saying it again, and the message names the INNER
// switch, which is the case the $break appears to end and the keyword the author
// is looking at.
func TestCaseBreakWarnsOncePerBreak(t *testing.T) {
	src := `#pragma enhanced
check(integer n) {
    integer i;
    for (i = 0; i < n; ++i) {
        $switch (i) {
        $case 1:
            $ifSwitch (i) {
            $case 1:
                $break;
            }
        }
        llOwnerSay("tail");
    }
}
default { state_entry() { check(3); } }`
	r := parseWarn(t, src)
	if n := countCaseBreakWarns(r.Warnings); n != 1 {
		t.Fatalf("W9208 fired %d times for one $break: %q", n, r.Warnings)
	}
	if !strings.Contains(r.Warnings[0], "not the $ifSwitch") {
		t.Errorf("warning names the wrong switch; the $break is in an $ifSwitch "+
			"case: %q", r.Warnings[0])
	}
}

// The keyword in the message is the one in the source, in all three modes.  A
// $ifSwitch author told that "$switch" does something is being pointed at a
// keyword they did not write, which is the misdirection C65 is about.
func TestCaseBreakWarnNamesTheMode(t *testing.T) {
	for _, kw := range []string{"$switch", "$ifSwitch", "$returnSwitch"} {
		t.Run(kw, func(t *testing.T) {
			src := `#pragma enhanced
check(integer n) {
    integer i;
    for (i = 0; i < n; ++i) {
        ` + kw + ` (i) {
        $case 1:
            $break;
        }
        llOwnerSay("tail");
    }
}
default { state_entry() { check(3); } }`
			r := parseWarn(t, src)
			if n := countCaseBreakWarns(r.Warnings); n != 1 {
				t.Fatalf("W9208 fired %d times: %q", n, r.Warnings)
			}
			if !strings.Contains(r.Warnings[0], "not the "+kw+" ") {
				t.Errorf("warning does not name %s: %q", kw, r.Warnings[0])
			}
		})
	}
}

// A $break meant to leave the loop is legal eLSL and has no other spelling --
// there is no labelled break -- so "I meant that" has to be expressible.
// #pragma no-warn is how, in both its forms, exactly as it is for every other
// warning.
func TestCaseBreakRespectsNoWarn(t *testing.T) {
	const body = `check(integer n) {
    integer i;
    for (i = 0; i < n; ++i) {
        $switch (i) {
        $case 1:
            $break;
        }
        llOwnerSay("tail");
    }
}
default { state_entry() { check(3); } }`
	region := "#pragma enhanced\n#pragma no-warn\n" + body + "\n#pragma -no-warn\n"
	if r := parseWarn(t, region); countCaseBreakWarns(r.Warnings) != 0 {
		t.Errorf("#pragma no-warn did not silence W9208: %q", r.Warnings)
	}
	if r := parseWarn(t, "#pragma enhanced\n"+body, "no-warn"); countCaseBreakWarns(r.Warnings) != 0 {
		t.Errorf("--pragma no-warn did not silence W9208: %q", r.Warnings)
	}
}

// FixBreaks runs in Translate, not in the optimize loop, so the warning does not
// depend on optimization -- and must not: #pragma no-optimize changes what is
// emitted, never what the source means.  The E4040 half is pinned the same way
// by the case file, which runs every ERROR case under both.
func TestCaseBreakWarnsUnderNoOptimize(t *testing.T) {
	src := `#pragma enhanced
check(integer n) {
    integer i;
    for (i = 0; i < n; ++i) {
        $switch (i) {
        $case 1:
            $break;
        }
        llOwnerSay("tail");
    }
}
default { state_entry() { check(3); } }`
	for _, pragmas := range [][]string{nil, {"no-optimize"}} {
		r := parseWarn(t, src, pragmas...)
		if n := countCaseBreakWarns(r.Warnings); n != 1 {
			t.Errorf("pragmas %v: W9208 fired %d times, want 1: %q",
				pragmas, n, r.Warnings)
		}
	}
}
