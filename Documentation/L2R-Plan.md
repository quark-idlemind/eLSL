# Left-to-Right If Expansion: Implementation Plan

## Background

Standard LSL evaluates expressions right-to-left with no short-circuit evaluation.
This project adds a `$(` ... `)` syntax that tells the compiler to evaluate the
condition of an `if` statement left-to-right with short-circuit semantics.

Example:
```lsl
if $( foo() && bar() ) {
    foobar();
}
```
is treated as:
```lsl
if foo() {
    if bar() {
        foobar();
    }
}
```

## What Already Exists

- **Lexer** (`script/lex.go`): The `$(` token is already lexed as the `L2R` token
  (see line 1534: `return &token{kind: L2R}`).

- **Parser** (`script/grammar.y`): The grammar already handles the two rules:
  ```
  | IF L2R expression ')' one_statement              %prec LOWER_THAN_ELSE
  | IF L2R expression ')' one_statement ELSE one_statement %prec ELSE
  ```
  Both rules create an `*If` node with `LeftToRight: true`.

- **AST node** (`script/types.go`): The `If` struct already has the `LeftToRight bool`
  field:
  ```go
  type If struct {
      parent      Node
      yy          yySymType
      Expr        Expression
      Body        Node
      LeftToRight bool
      Else        Node
  }
  ```

## What Needs to Be Implemented

1. `func (i *If) Expand() Statement` in `script/types.go`
2. `func (s *Script) ExpandLeftToRight()` in `script/optimize-expand.go`
3. A call to `ExpandLeftToRight()` in `script/optimize.go:Translate()`
4. `negateComparison` helper and changes to `fixNotPrefix` in `script/optimize-rewrite.go`
5. Test cases in `script/test_cases/test-l2r`

---

## CompoundExpression and Unwrapping

The parser wraps any parenthesized sub-expression in a `*CompoundExpression`
node (see `grammar.y`, the `'(' expression ')'` rule).  So `(b == 2 && c == 3)`
in source becomes `CompoundExpression{Expr: Binop{AND, ...}}` in the AST.

All recursive helpers in this plan must strip those wrappers before inspecting
the operator, otherwise:

- `isOrOnly` sees `CE{AND(...)}` as a non-`*Binop` leaf and returns `true`,
  causing `genOrDeMorgan` to be used for a mixed expression — wrong.
- `isAndOnly` sees `CE{OR(...)}` as a leaf and returns `true`, causing
  `expandL2RAnd` to treat a parenthesized OR as a plain if-condition that LSL
  then evaluates right-to-left — exactly the bug we are fixing.
- `expandL2RAnd` does not recurse into `CE{AND(...)}`, leaving
  `(b == 2 && c == 3)` as a single if-condition evaluated right-to-left.

Define one shared helper and call it at the top of every recursive function:

```go
// unwrapExpr strips any chain of CompoundExpression wrappers from expr.
func unwrapExpr(expr Expression) Expression {
    for {
        ce, ok := expr.(*CompoundExpression)
        if !ok {
            return expr
        }
        expr = ce.Expr
    }
}
```

Every recursive function below calls `expr = unwrapExpr(expr)` as its first
statement.  When building a `Prefix{Op: '!', Right: ...}` node, always pass
the unwrapped expression so that `fixNotPrefix` can see the underlying `*Binop`
directly without needing its own unwrap logic.

## Key Utilities Available

- `nextLabel() string` -- generates a fresh unique label name like `"L_00042"`
  (defined in `script/optimize-labels.go`).
- `Replace(old, new Node) bool` -- replaces a node in the tree in-place
  (defined in `script/types_util.go`).
- `reparent(n Node)` -- fixes parent pointers after structural changes
  (defined in `script/types_util.go`).
- `n.yy.scope.Add(&n.yy, type, name, node) *Source` -- registers an identifier
  (label) in the current scope. Pattern from `Switch.Expand()`:
  ```go
  lbl := &Label{yy: s.yy, Name: s.Label}
  src := s.yy.scope.Add(&s.yy, 0, s.Label, lbl)
  lbl.Source = src
  ```
- `BOOLEAN_AND`, `BOOLEAN_OR`, `EQ`, `NEQ`, `GEQ`, `LEQ` -- KeyWord constants
  already defined in the grammar.

---

## Part 1: `func (i *If) Expand() Statement`

Add this method to `script/types.go`, after the existing `If.variableStatus` method
(around line 981).

### Return value

Returns a `Statement` that replaces the `*If` node in the tree.  Returns `nil`
when `LeftToRight == false` (caller must check).

### Algorithm

The method uses two package-local recursive helpers:

#### Helper A: `expandL2RAnd`

Handles pure AND chains by building nested `*If` nodes with no jumps or labels.

```go
// expandL2RAnd converts an AND-rooted expression into nested if statements.
// For non-AND expressions it wraps them in a single If.
func expandL2RAnd(expr Expression, body Statement, yy yySymType) Statement {
    expr = unwrapExpr(expr)
    if b, ok := expr.(*Binop); ok && b.Op == BOOLEAN_AND {
        // Build inside-out: right side becomes inner if, then wrap with left.
        inner := expandL2RAnd(b.Right, body, yy)
        return expandL2RAnd(b.Left, inner, yy)
    }
    return &If{yy: yy, Expr: expr, Body: body}
}
```

Without `unwrapExpr`, `$(a == 1 && (b == 2 && c == 3))` would leave
`(b == 2 && c == 3)` as a single if-condition (LSL evaluates it
right-to-left).  With the unwrap the inner AND is seen and fully expanded to
`if (b == 2) { if (c == 3) { ... } }`.

Trace for `(a&&b)&&c` (left-associative tree `AND(AND(a,b),c)`):
```
expandL2RAnd(AND(AND(a,b), c), body)
  inner = expandL2RAnd(c, body)       = If{c, body}
  return expandL2RAnd(AND(a,b), If{c,body})
    inner = expandL2RAnd(b, If{c,body}) = If{b, If{c,body}}
    return expandL2RAnd(a, If{b,If{c,body}}) = If{a, If{b, If{c, body}}}
```
Result: `if (a) { if (b) { if (c) { body } } }` -- no jumps, no labels.

#### Helper B: `genFalseJump` and `genTrueJump`

These handle arbitrary mixed AND/OR expressions using a label-based approach.
They are used for the OR case and for the else case.

```go
// genFalseJump returns statements that fall through when expr is true,
// and jump to falseLabel when expr is false.
func genFalseJump(expr Expression, falseLabel string, yy yySymType) []Statement

// genTrueJump returns statements that jump to trueLabel when expr is true,
// and fall through when expr is false.
func genTrueJump(expr Expression, trueLabel string, yy yySymType) []Statement
```

Rules:

Each rule starts by calling `unwrapExpr` on its input.  When constructing a
`Prefix{'!', expr}` node, `expr` must already be unwrapped so that
`fixNotPrefix` can see the underlying `*Binop` and fold the negation into the
operator (e.g. `!(a < 2)` -> `a >= 2`).

```
genFalseJump(expr, falseLabel, yy):
    expr = unwrapExpr(expr)
    if not Binop: // leaf
        return [If{Prefix{'!', expr}, Jump{falseLabel}}]

    if AND(A, B):
        // Both must be true; if either false, jump.
        return genFalseJump(A, falseLabel, yy) + genFalseJump(B, falseLabel, yy)

    if OR(A, B):
        // Only jump if both false; if A is true, skip checking B.
        trueLabel = nextLabel()  // register in scope
        trueLbl = &Label{yy, trueLabel, registered-source}
        return genTrueJump(A, trueLabel, yy)
             + genFalseJump(B, falseLabel, yy)
             + [trueLbl]

genTrueJump(expr, trueLabel, yy):
    expr = unwrapExpr(expr)
    if not Binop: // leaf
        return [If{expr, Jump{trueLabel}}]

    if OR(A, B):
        // Either being true is enough.
        return genTrueJump(A, trueLabel, yy) + genTrueJump(B, trueLabel, yy)

    if AND(A, B):
        // Only jump if both true; if A is false, bail out without jumping.
        falseLabel = nextLabel()  // register in scope
        falseLbl = &Label{yy, falseLabel, registered-source}
        return genFalseJump(A, falseLabel, yy)
             + genTrueJump(B, trueLabel, yy)
             + [falseLbl]
```

**Important**: every label created by `genFalseJump` / `genTrueJump` must be
registered in scope with `yy.scope.Add(&yy, 0, name, lbl)` and have its
`Source` field set, exactly as `Switch.Expand()` does.

#### The `Expand()` method body

```go
func (i *If) Expand() Statement {
    if !i.LeftToRight {
        return nil
    }

    // --- No-else case: use efficient nested expansion ---
    if i.Else == nil {
        // AND-only tree: zero jumps, zero labels.
        if isAndOnly(i.Expr) {
            return expandL2RAnd(i.Expr, i.Body, i.yy)
        }

        // General case (includes OR): genFalseJump to one end label.
        endLabel := nextLabel()
        endLbl := &Label{yy: i.yy, Name: endLabel}
        endLbl.Source = i.yy.scope.Add(&i.yy, 0, endLabel, endLbl)

        cond := genFalseJump(i.Expr, endLabel, i.yy)
        stmts := append(cond, i.Body, endLbl)
        return &Block{yy: i.yy, Statements: stmts}
    }

    // --- Else case: genFalseJump to else block, then jump past it ---
    elseLabel := nextLabel()
    elseLbl := &Label{yy: i.yy, Name: elseLabel}
    elseLbl.Source = i.yy.scope.Add(&i.yy, 0, elseLabel, elseLbl)

    endLabel := nextLabel()
    endLbl := &Label{yy: i.yy, Name: endLabel}
    endLbl.Source = i.yy.scope.Add(&i.yy, 0, endLabel, endLbl)

    cond := genFalseJump(i.Expr, elseLabel, i.yy)
    var stmts []Statement
    stmts = append(stmts, cond...)
    stmts = append(stmts, i.Body)
    stmts = append(stmts, &Jump{yy: i.yy, Name: endLabel})
    stmts = append(stmts, elseLbl)
    stmts = append(stmts, i.Else)
    stmts = append(stmts, endLbl)
    return &Block{yy: i.yy, Statements: stmts}
}
```

The helper `isAndOnly` is a simple recursive predicate.  Only `BOOLEAN_AND`
and `BOOLEAN_OR` are structural boolean operators; comparison and arithmetic
`Binop` nodes (e.g. `EQ`, `<`) are atoms and must be treated as leaves,
otherwise `$(a == 1 && b == 2)` would incorrectly return `false`.

`unwrapExpr` is called first so that a parenthesized sub-expression such as
`(b == 2 && c == 3)` — which the parser wraps in `CompoundExpression` — is
seen as the `AND` binop it contains rather than as an opaque leaf.  Without
the unwrap, `$(a && (b || c))` would pass `isAndOnly` (the `CE{OR(...)}` looks
like a leaf), and `expandL2RAnd` would leave `(b || c)` as a plain if-condition
that LSL evaluates right-to-left.

```go
// isAndOnly returns true when expr contains no BOOLEAN_OR node.
// CompoundExpression wrappers are stripped before inspection.
// Comparison and arithmetic Binops are treated as leaves.
func isAndOnly(expr Expression) bool {
    expr = unwrapExpr(expr)
    b, ok := expr.(*Binop)
    if !ok {
        return true // non-Binop leaf (LValue, Call, Prefix, ...)
    }
    if b.Op == BOOLEAN_OR {
        return false
    }
    if b.Op == BOOLEAN_AND {
        return isAndOnly(b.Left) && isAndOnly(b.Right)
    }
    return true // comparison or arithmetic Binop: treat as leaf
}
```

---

## Part 2: OR Optimization -- De Morgan Approach

### Why this is better for pure OR chains

The `genFalseJump(OR(A,B), endLabel)` produced by the general algorithm generates:
```lsl
if (A) jump @L1;      // ~5 bytes
if (!B) jump @endLabel;  // ~5 bytes
@ L1;                    // ~2 bytes (label table entry)
body;
@ endLabel;              // ~2 bytes
```
Total overhead above a plain `if`: ~14 bytes.

An alternative using De Morgan's law `!(A || B) = !A && !B`:
```lsl
if (!A) {
    if (!B) jump @endLabel;
}
body;
@ endLabel;
```
Overhead: ~7 bytes (1 jump + 1 label table entry).  Saves ~7 bytes.

For a three-term OR `a || b || c`, the De Morgan version needs exactly 1 jump
regardless of term count:
```lsl
if (!a) {
    if (!b) {
        if (!c) jump @endLabel;
    }
}
body;
@ endLabel;
```

### Implementation

Add a third helper alongside `genFalseJump`/`genTrueJump`:

```go
// genOrDeMorgan generates the De Morgan negation shell for an OR chain.
// It returns statements that fall through to body when expr is true,
// and jump to endLabel when expr is false.
// Requires that expr is OR-only (no AND nodes); use genFalseJump for
// mixed expressions.
func genOrDeMorgan(expr Expression, endLabel string, yy yySymType) []Statement
```

Rules (each case calls `unwrapExpr` first; the unwrapped value is used when
building `Prefix{'!', ...}` nodes so that `fixNotPrefix` can fold them):

```
genOrDeMorgan(expr, endLabel, yy):
    expr = unwrapExpr(expr)
    if not a BOOLEAN_OR Binop:  // leaf
        // if (!expr) jump @endLabel
        return [If{Prefix{'!', expr}, Jump{endLabel}}]

    // OR(A, B): !(A || B) = !A && !B
    // Wrap the B check inside an "if (!A)" block.
    // Use unwrapExpr(A) for the Prefix so fixNotPrefix can see any Binop inside.
    inner = genOrDeMorgan(B, endLabel, yy)  // unwrapping happens on next recursion
    return [If{Prefix{'!', unwrapExpr(A)}, Block{inner}}]
    // When A is true the outer if is skipped; control falls through to body.
```

Update `Expand()` to use De Morgan for pure OR chains:

```go
// Replace the general-case block in Expand() (no-else path) with:
if isAndOnly(i.Expr) {
    return expandL2RAnd(i.Expr, i.Body, i.yy)
}

endLabel := nextLabel()
endLbl := &Label{yy: i.yy, Name: endLabel}
endLbl.Source = i.yy.scope.Add(&i.yy, 0, endLabel, endLbl)

var cond []Statement
if isOrOnly(i.Expr) {
    cond = genOrDeMorgan(i.Expr, endLabel, i.yy)
} else {
    cond = genFalseJump(i.Expr, endLabel, i.yy)
}
```

Add the `isOrOnly` predicate, with the same unwrap-then-inspect rule:

```go
// isOrOnly returns true when expr contains no BOOLEAN_AND node.
// CompoundExpression wrappers are stripped before inspection.
// Comparison and arithmetic Binops are treated as leaves.
func isOrOnly(expr Expression) bool {
    expr = unwrapExpr(expr)
    b, ok := expr.(*Binop)
    if !ok {
        return true // non-Binop leaf
    }
    if b.Op == BOOLEAN_AND {
        return false
    }
    if b.Op == BOOLEAN_OR {
        return isOrOnly(b.Left) && isOrOnly(b.Right)
    }
    return true // comparison or arithmetic Binop: treat as leaf
}
```

The else case always uses `genFalseJump` since De Morgan with an else requires
more complex label management that does not reduce byte count further.

---

## Part 3: `!(comparison)` -> Negated Operator

### Problem

`genOrDeMorgan` and the else path of `genFalseJump` generate `Prefix{Op:'!', Right: expr}`
nodes.  When `expr` is a comparison (`<`, `>`, `<=`, `>=`, `==`, `!=`), the
bytecode contains a comparison instruction followed by a boolean-NOT instruction,
when a single inverted-comparison instruction would suffice.

The same problem exists in user-written code: `if (!(k < 2)) foo();` should
emit `if (k >= 2) foo();`.

### Where to implement

Extend `fixNotPrefix` in `script/optimize-rewrite.go` (currently handles `!` on
non-integer types; leaves integer-type `!` untouched).

Add a check at the **top** of `fixNotPrefix`, before the existing `switch`:

```go
func fixNotPrefix(t *Prefix) bool {
    // Fold !(comparison) into the negated comparison operator.
    if b, ok := t.Right.(*Binop); ok {
        if neg, ok := negateComparison(b.Op); ok {
            b.Op = neg
            return Replace(t, b)
        }
    }
    // ... existing switch t.Right.GetType() ...
}
```

Add the helper in the same file:

```go
// negateComparison returns the logical complement of op, i.e. the operator N
// such that !(A op B) == (A N B) for all A, B.  Returns ok=false for
// operators that have no simple complement (&&, ||, arithmetic, etc.).
func negateComparison(op KeyWord) (KeyWord, bool) {
    switch op {
    case '<':  return GEQ, true
    case '>':  return LEQ, true
    case LEQ:  return '>', true
    case GEQ:  return '<', true
    case EQ:   return NEQ, true
    case NEQ:  return EQ,  true
    }
    return 0, false
}
```

**Excluded operators**: `BOOLEAN_AND`, `BOOLEAN_OR`, arithmetic ops, and
assignment ops.  These do not have simple complements that preserve LSL
semantics for all operand types.

### Interaction with L2R expansion

`ExpandLeftToRight()` runs in `Translate()` (before `Optimize()`).  The first
call to `Rewrite()` inside the `Optimize()` loop will fire `fixNotPrefix` on
every `Prefix{!}` node generated by the L2R expansion.  For comparison operands:

| Generated by L2R helpers | After first Rewrite() |
|--------------------------|-----------------------|
| `!(k < 2)` | `k >= 2` |
| `!(a == b)` | `a != b` |
| `!(x >= 0)` | `x < 0` |

Non-comparison operands (function calls, arithmetic) remain as `!expr`.

---

## Part 4: Pipeline Integration

### `script/optimize-expand.go`

Add the new pass at the bottom of the file:

```go
func (s *Script) ExpandLeftToRight() {
    defer s.TraceIn()()
    defer s.bailOnFailure()
    s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
        t, ok := n.(*If)
        if !ok || !t.LeftToRight {
            return true
        }
        ex := t.Expand()
        if ex != nil {
            s.changed = true
            if !Replace(t, ex) {
                t.yy.Errorf("failed to replace if l2r")
            }
        }
        return true
    })
    s.reparentIfNeeded()
}
```

### `script/optimize.go`

In `Translate()`, add after `s.ExpandSwitchAndSlice()` and before `s.CheckSources()`:

```go
s.ExpandLeftToRight()
```

The full relevant section becomes:
```go
s.ExpandSwitchAndSlice() // Expand all switch and slice statements
s.ExpandLeftToRight()    // Expand all $(...) if conditions
s.CheckSources()         // Make sure relevant Source fields are filled
```

Placing it here ensures:
- Switch/slice expansion has already run (the body of an L2R if may contain a switch)
- `FixBreaks()` and `FixContinues()` run after, so any `break`/`continue` inside
  the body is still handled
- The `Optimize()` loop's `Rewrite()` pass fires afterwards to clean up generated
  `Prefix{!}` nodes

---

## Part 5: Test Cases

Create the file `script/test_cases/test-l2r`.

The test format used by all other test files is:

```
NAME:   <name>
INPUT:  <lsl source>
OUTPUT: <expected lsl output>
```

Use `ERROR:` instead of `OUTPUT:` when a parse/compile error is expected.
Multiple tests are separated by blank lines between sections.
An `INPUT:` that begins with a function call (like `foo("")`) on the first line
provides the entry-point pragma; otherwise the input is treated as a library.

### L2R AND tests

```
NAME:   and-simple
INPUT:
    integer a;
    integer b;
    foo() {
        if $( a && b ) {
            llOwnerSay("yes");
        }
    }
OUTPUT:
    integer a;
    integer b;
    foo() {
        if (a)
            if (b)
                llOwnerSay("yes");
    }

NAME:   and-three
INPUT:
    integer a;
    integer b;
    integer c;
    foo() {
        if $( a && b && c ) {
            llOwnerSay("yes");
        }
    }
OUTPUT:
    integer a;
    integer b;
    integer c;
    foo() {
        if (a)
            if (b)
                if (c)
                    llOwnerSay("yes");
    }

NAME:   and-calls
INPUT:
    integer foo() { return 1; }
    integer bar() { return 0; }
    baz() {
        if $( foo() && bar() ) {
            llOwnerSay("yes");
        }
    }
OUTPUT:
    integer foo() { return 1; }
    integer bar() { return 0; }
    baz() {
        if (foo())
            if (bar())
                llOwnerSay("yes");
    }

NAME:   and-else
INPUT:
    integer a;
    integer b;
    foo() {
        if $( a && b ) {
            llOwnerSay("yes");
        } else {
            llOwnerSay("no");
        }
    }
OUTPUT:
    integer a;
    integer b;
    foo() {
        if (a)
            if (b) {
                llOwnerSay("yes");
                jump L_00002;
            }
        @ L_00001;
        llOwnerSay("no");
        @ L_00002;
    }
```

*(Label numbers in OUTPUT blocks may vary; the test runner uses `trim()` and
a semantic comparison that tolerates label renaming via `Compare()`.  Verify
the exact label format against other tests like `test-break` before finalising.)*

### L2R OR tests

```
NAME:   or-simple
INPUT:
    integer a;
    integer b;
    foo() {
        if $( a || b ) {
            llOwnerSay("yes");
        }
    }
OUTPUT:
    integer a;
    integer b;
    foo() {
        if (!a)
            if (!b)
                jump L_00001;
        llOwnerSay("yes");
        @ L_00001;
    }

NAME:   or-three
INPUT:
    integer a;
    integer b;
    integer c;
    foo() {
        if $( a || b || c ) {
            llOwnerSay("yes");
        }
    }
OUTPUT:
    integer a;
    integer b;
    integer c;
    foo() {
        if (!a)
            if (!b)
                if (!c)
                    jump L_00001;
        llOwnerSay("yes");
        @ L_00001;
    }

NAME:   or-calls
INPUT:
    integer foo() { return 1; }
    integer bar() { return 0; }
    baz() {
        if $( foo() || bar() ) {
            llOwnerSay("yes");
        }
    }
OUTPUT:
    integer foo() { return 1; }
    integer bar() { return 0; }
    baz() {
        if (!foo())
            if (!bar())
                jump L_00001;
        llOwnerSay("yes");
        @ L_00001;
    }

NAME:   or-else
INPUT:
    integer a;
    integer b;
    foo() {
        if $( a || b ) {
            llOwnerSay("yes");
        } else {
            llOwnerSay("no");
        }
    }
OUTPUT:
    integer a;
    integer b;
    foo() {
        if (a)
            jump L_00002;
        if (!b)
            jump L_00001;
        @ L_00002;
        llOwnerSay("yes");
        jump L_00003;
        @ L_00001;
        llOwnerSay("no");
        @ L_00003;
    }
```

*(The else case uses `genFalseJump` which emits the two-jump pattern.
Adjust the expected label numbers and structure once the implementation
is running and the output is confirmed correct.)*

### Single-expression (no-op) test

```
NAME:   single-expr
INPUT:
    integer a;
    foo() {
        if $( a ) {
            llOwnerSay("yes");
        }
    }
OUTPUT:
    integer a;
    foo() {
        if (a)
            llOwnerSay("yes");
    }
```

### Mixed AND/OR test

```
NAME:   mixed-and-or
INPUT:
    integer a;
    integer b;
    integer c;
    foo() {
        if $( a && b || c ) {
            llOwnerSay("yes");
        }
    }
OUTPUT:
    integer a;
    integer b;
    integer c;
    foo() {
        if (a && b)
            jump L_00001;
        if (!c)
            jump L_00002;
        @ L_00001;
        llOwnerSay("yes");
        @ L_00002;
    }
```

*(The expression `a && b || c` parses as `(a&&b)||c` due to precedence.
The isOrOnly check will be false (left child is AND), so genFalseJump is used.
Confirm exact output after implementation.)*

### Compound (parenthesized) sub-expression tests

```
NAME:   and-compound
INPUT:
    integer a;
    integer b;
    integer c;
    foo() {
        if $( a == 1 && (b == 2 && c == 3) ) {
            llOwnerSay("yes");
        }
    }
OUTPUT:
    integer a;
    integer b;
    integer c;
    foo() {
        if (a == 1)
            if (b == 2)
                if (c == 3)
                    llOwnerSay("yes");
    }

NAME:   or-compound
INPUT:
    integer a;
    integer b;
    integer c;
    foo() {
        if $( a == 1 || (b == 2 || c == 3) ) {
            llOwnerSay("yes");
        }
    }
OUTPUT:
    integer a;
    integer b;
    integer c;
    foo() {
        if (a != 1)
            if (b != 2)
                if (c != 3)
                    jump L_00001;
        llOwnerSay("yes");
        @ L_00001;
    }

NAME:   mixed-compound
INPUT:
    integer a;
    integer b;
    integer c;
    foo() {
        if $( a == 1 && (b == 2 || c == 3) ) {
            llOwnerSay("yes");
        }
    }
OUTPUT:
    integer a;
    integer b;
    integer c;
    foo() {
        if (a != 1)
            jump L_00002;
        if (b == 2)
            jump L_00001;
        if (c != 3)
            jump L_00002;
        @ L_00001;
        llOwnerSay("yes");
        @ L_00002;
    }
```

*(The mixed case uses `genFalseJump` since `isAndOnly` returns false when it
unwraps the `CompoundExpression` and finds a `BOOLEAN_OR` inside.  Verify
exact label numbers and structure after implementation.)*

### Unchanged regular if test

```
NAME:   regular-if-unchanged
INPUT:
    integer a;
    integer b;
    foo() {
        if (a && b) {
            llOwnerSay("yes");
        }
    }
OUTPUT:
    integer a;
    integer b;
    foo() {
        if (a && b)
            llOwnerSay("yes");
    }
```

### `!(comparison)` folding tests

These can go in a separate file `script/test_cases/test-not-fold` or appended
to `test-l2r`.

```
NAME:   not-lt
INPUT:
    integer k;
    foo() {
        if (!(k < 2))
            llOwnerSay("x");
    }
OUTPUT:
    integer k;
    foo() {
        if (k >= 2)
            llOwnerSay("x");
    }

NAME:   not-gt
INPUT:
    integer k;
    foo() {
        if (!(k > 2))
            llOwnerSay("x");
    }
OUTPUT:
    integer k;
    foo() {
        if (k <= 2)
            llOwnerSay("x");
    }

NAME:   not-leq
INPUT:
    integer k;
    foo() {
        if (!(k <= 2))
            llOwnerSay("x");
    }
OUTPUT:
    integer k;
    foo() {
        if (k > 2)
            llOwnerSay("x");
    }

NAME:   not-geq
INPUT:
    integer k;
    foo() {
        if (!(k >= 2))
            llOwnerSay("x");
    }
OUTPUT:
    integer k;
    foo() {
        if (k < 2)
            llOwnerSay("x");
    }

NAME:   not-eq
INPUT:
    integer k;
    foo() {
        if (!(k == 2))
            llOwnerSay("x");
    }
OUTPUT:
    integer k;
    foo() {
        if (k != 2)
            llOwnerSay("x");
    }

NAME:   not-neq
INPUT:
    integer k;
    foo() {
        if (!(k != 2))
            llOwnerSay("x");
    }
OUTPUT:
    integer k;
    foo() {
        if (k == 2)
            llOwnerSay("x");
    }

NAME:   not-call-unchanged
INPUT:
    integer foo() { return 1; }
    bar() {
        if (!foo())
            llOwnerSay("x");
    }
OUTPUT:
    integer foo() { return 1; }
    bar() {
        if (!foo())
            llOwnerSay("x");
    }

NAME:   l2r-not-fold-synergy
INPUT:
    integer a;
    integer b;
    foo() {
        if $( !(a < 2) && !(b > 5) ) {
            llOwnerSay("yes");
        }
    }
OUTPUT:
    integer a;
    integer b;
    foo() {
        if (a >= 2)
            if (b <= 5)
                llOwnerSay("yes");
    }
```

---

## Summary of Files to Modify

| File | Change |
|------|--------|
| `script/types.go` | Add `If.Expand()`, `unwrapExpr()`, `expandL2RAnd()`, `genFalseJump()`, `genTrueJump()`, `genOrDeMorgan()`, `isAndOnly()`, `isOrOnly()` |
| `script/optimize-expand.go` | Add `Script.ExpandLeftToRight()` |
| `script/optimize.go` | Call `s.ExpandLeftToRight()` in `Translate()` |
| `script/optimize-rewrite.go` | Add `negateComparison()`, extend `fixNotPrefix()` |
| `script/test_cases/test-l2r` | New test file (all L2R tests) |
| `script/test_cases/test-not-fold` | New test file (or append to test-l2r) |
