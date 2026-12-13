package script

import (
	"errors"
	"fmt"
	"strings"
)

// errFatalPrefix is AddLLOwnerSayPrefix's answer for a script that has a fatal
// error, whether it was fatal on entry or became so in the rewrite.
var errFatalPrefix = errors.New("AddLLOwnerSayPrefix: the script has a fatal error; do not emit it")

// AddLLOwnerSayPrefix prepends prefix to the argument of every llOwnerSay call,
// rewriting llOwnerSay(x) as llOwnerSay(prefix + x).  This is used by automated
// systems that need to be able to identify which statements in chat.txt come
// from which script.
//
// prefix is LSL SOURCE text, not a runtime Go string: the caller is writing the
// contents of a string literal in a program, so it is used verbatim and a
// caller wanting a literal backslash in chat writes `\\`, exactly as it would
// in the script being prefixed.  That is the whole treatment bar one: a NUL
// byte is refused.  LSL source has no escape that spells one, so it cannot be
// what the caller meant, and passing it through would put a raw NUL inside the
// emitted literal.
//
// It runs outside Optimize, after the front end has finished, so the one
// lowering a new `+` node needs is applied here rather than being left for a
// pass that will never run again: the operand is cast to string when
// `"..." + operand` is not a legal LSL `+` (an implicit key-to-string concat,
// which the SL compiler rejects -- see coerceStringConcat).
//
// Note that the concatenation is NOT constant-folded: the caller has already
// had its output optimized, so `llOwnerSay("p" + "x")` reaches SL as a runtime
// concat.  That is a size cost, not a correctness one.
//
// It is not idempotent.  Calling it twice gives llOwnerSay(b + (a + x)) and
// chat lines carrying both prefixes; detecting an already-prefixed call would
// be guesswork on a runtime string.  Call it once.
//
// A non-nil error means the script must not be emitted.  It reports that the
// script already carries a fatal diagnostic -- Parse returns a non-nil
// Result.Script even then, so a caller can reach this with a broken tree -- or
// that the compiler's own invariant check rejected the tree afterwards.  Both
// arrive here as bailOnFailure's panic(bail), whose documented contract
// (optimize.go) is that Optimize recovers it; this method is not called from
// Optimize but from outside the package entirely, so it supplies the same
// recover rather than letting an unexported sentinel escape to a caller that
// cannot name, match or report it.
//
// A caller that does not run LSLParse.VerifyOutput over the emitted text has no
// guard on this transform at all: the verify-output pragma runs inside Parse,
// before the caller's rewrite, so a rewrite that emits illegal LSL ships
// silently.
func (s *Script) AddLLOwnerSayPrefix(prefix string) (err error) {
	// Checked before anything is rewritten, so a refused call leaves the
	// tree exactly as it was found.  A script that is already fatal is
	// refused here too: the deferred bail below reports it, but only AFTER
	// the walk has rewritten the tree (G2.8.1).
	if s == nil {
		return errors.New("AddLLOwnerSayPrefix: no script")
	}
	if s.yy.lex != nil && s.yy.lex.fatal {
		return errFatalPrefix
	}
	if i := strings.IndexByte(prefix, 0); i >= 0 {
		return fmt.Errorf("AddLLOwnerSayPrefix: prefix contains a NUL byte at offset %d, "+
			"which LSL source cannot spell", i)
	}
	// Deferred FIRST so it runs LAST, after bailOnFailure below has had its
	// turn to raise.  guardBail is what tells bailOnFailure that this recover
	// exists; without it the raise is the `unrecovered` report instead, which
	// is exactly right for every OTHER external call site and wrong here.
	defer s.guardBail()()
	defer func() {
		switch r := recover(); r {
		case bail:
			err = errFatalPrefix
		case nil:
		default:
			panic(r)
		}
	}()
	defer s.bailOnFailure()
	// Replace() reads t.Parent(), and a tree that never went through Translate
	// has no parent pointers -- #pragma pretty-print skips it entirely, and
	// pretty-print is the closest thing to "no change to the source", so it is
	// the mode a consumer of this method is most likely to be in.  Without this
	// the walk below nil-derefs inside Replace.  Cheap when the pointers are
	// already good: reparentIfNeeded does nothing unless the flag is set.
	s.needsReparent = true
	s.reparentIfNeeded()
	s.Walk(SelfFirst, nil, func(n Node, chain []Node, m int) bool {
		switch t := n.(type) {
		case *Call:
			if t.Name != "llOwnerSay" {
				return false
			}
			// Not a guard against a shape the front end rejects: this
			// function runs on a tree that may already be fatal (a wrong
			// arity is E2008, and the walk still runs), so without it
			// llOwnerSay() with no argument indexes past the end.
			if len(t.Parameters) != 1 {
				return false
			}
			arg := t.Parameters[0]
			// Only a malformed tree holds a nil argument, but this
			// method is called from outside the package on whatever tree
			// it is given; leave such a call alone (G2.8.4).
			if arg == nil {
				return false
			}
			right := arg
			if allowedOps[[3]KeyWord{'+', STRING, arg.GetType()}] == 0 {
				// Same lowering coerceStringConcat performs, and required for
				// the same reason: LSL has no implicit key-to-string
				// conversion, so the cast has to appear in the emitted source.
				right = &Typecast{yy: arg.YY(), Type: STRING, Value: arg}
			}
			Replace(arg, &Binop{
				yy:    t.yy,
				Op:    '+',
				Left:  &StringConstant{yy: t.yy, Val: prefix},
				Right: right,
			})
			return false
		default:
			return true
		}
	})
	return nil
}
