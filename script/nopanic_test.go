package script_test

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	script "github.com/quark-idlemind/elsl/script"
)

// TestLValuePositionsNeverPanic is a PROPERTY test, not an example test: for
// every spelling the `lvalue` rule accepts, in every position that consumes an
// lvalue, the compiler must produce a diagnostic or a script -- never a Go
// stack trace.
//
// It exists because C27 was a panic that no test could have caught.  The suite
// checks what a case says the compiler should print, so a shape nobody wrote a
// case for is unreached, and an unchecked type assertion in a grammar action is
// exactly the defect that hides there: `lvalue` has five productions and only
// one yields an *LValue, so four fifths of this matrix reached an action that
// had only ever been given the fifth.  Six live panics were found this way --
// `:=`, `for %s = $range(...)`, both targets of the two-target `$range` and
// `$find` forms, and the five compound bit-assignments on a nil lvalue.
//
// The assertion is deliberately weak.  It does NOT say which cell is legal;
// most of this matrix is nonsense, and pinning the message of every cell would
// make the table a specification of the diagnostics rather than a guard on the
// crash.  What it says is the one thing that is true of every cell: the
// compiler returns.  Cells whose behaviour is worth pinning get a real case in
// test_cases/test-plain-name-target.
//
// Adding a production to `lvalue`, or a rule that consumes one, means adding a
// row or a column here.  That is the point: the cost of the new combination is
// paid once, in this table, instead of being discovered by a user.
func TestLValuePositionsNeverPanic(t *testing.T) {
	t.Parallel()

	// Every shape `lvalue` accepts, plus the two that reach an action by an
	// ERROR path: a field of a plain list (whose action reports E0017 and
	// leaves the value nil) and a name that resolves to a constant (whose
	// action replaces it with the constant node).
	lvalues := []string{
		"n",          // the plain name -- the only *LValue
		"v.x",        // vector component: a *Binop
		"r.s",        // rotation component: a *Binop
		"s.V",        // struct singleton field: a *StructFieldRef
		"s.V.x",      // component of a struct field: a *Binop over a ref
		"arr[0].V",   // struct ARRAY field: a *StructFieldRef with an index
		"arr[0].V.x", // component of one: a *Binop over that
		"L.foo",      // a field of a plain list: nil, after E0017
		"PI",         // a constant name: an *IntConstant/*FloatConstant
		"undecl.x",   // a component of something never declared
	}

	// Every rule whose right-hand side contains `lvalue`.  %s is where the
	// lvalue goes; the loop bodies and second targets are there to make the
	// surrounding construct well formed so the lvalue is what is under test.
	positions := []string{
		"%s := 1;",
		"%s = 1;",
		"%s += 1;",
		"%s -= 1;",
		"%s *= 1;",
		"%s /= 1;",
		"%s %%= 1;",
		"%s &= 1;",
		"%s |= 1;",
		"%s ^= 1;",
		"%s <<= 1;",
		"%s >>= 1;",
		"++%s;",
		"--%s;",
		"%s++;",
		"%s--;",
		"llOwnerSay((string)%s);",
		"for %s = $range([1, 2]) { }",
		"for %s = $egnar([1, 2]) { }",
		"for %s, n = $range([1, 2]) { }",
		"for n, %s = $range([1, 2]) { }",
		"%s, e = $find(arr, N: 1);",
		"e, %s = $find(arr, N: 1);",
	}

	const shell = `$struct S {
    V vector
    N integer
}
$struct S s;
$struct S []arr = {
    $struct S{V: <1.0, 2.0, 3.0>, N: 1}
};
default {
    state_entry() {
        integer n;
        vector v;
        rotation r;
        list L;
        list e;
        %s
    }
}
`

	for _, lv := range lvalues {
		for _, pos := range positions {
			stmt := fmt.Sprintf(pos, lv)
			name := strings.NewReplacer(" ", "_", "\t", "_").Replace(stmt)
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				src := fmt.Sprintf(shell, stmt)
				defer func() {
					if r := recover(); r != nil {
						t.Fatalf("panic on\n%s\n%v", src, r)
					}
				}()
				var out bytes.Buffer
				// The result is not inspected: errors are the expected
				// outcome for most of this matrix.  Returning at all is
				// the property.
				script.New(nil).Parse(&out, "nopanic.lsl", []byte(src))
			})
		}
	}
}
