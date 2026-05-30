# Plan: Local Variable Slot Merging (`MergeVars`)

This plan is self-contained.  Read it top to bottom before writing any code.
It is intended for Sonnet 4.6 to implement without further input.

---

## Status (as of 2026-05-23)

**COMPLETE.**  Both phases are implemented, tested, and committed.

| Section | Status | Notes |
|---------|--------|-------|
| §3 Algorithm Overview | DONE | Implemented as specified |
| §4.1 Pragma gate | DONE | `#pragma merge-vars` gates the pass |
| §4.2 New file | DONE | `script/optimize-varmerge.go` created; `script/lex.go` also needed a `case "merge-vars":` line in the pragma whitelist (plan said only `optimize.go` would be touched -- this was an omission in the plan) |
| §4.3 `hasJump` | DONE | Implemented as specified |
| §4.4 `zeroExprForType` | DONE | Implemented as specified |
| §4.5 Data structures | DONE | `localVar` struct as specified |
| §4.6 Full `MergeVars` | DONE | See deviations below |
| §4.7 Pipeline insertion | DONE | Inserted in `optimize.go` as specified |
| §5 Edge cases | DONE | All handled |
| §6 Test cases | DONE | 7 phase-1 tests; used `_new_integer()` instead of constants or forward-declared `condition()` -- see §6 deviation note |
| §7 Approach validation | DONE | Confirmed before coding |
| §8.1–8.6 Parameter slot reuse | DONE | Implemented; see §8 deviation notes |
| §8.7 Parameter reuse tests | DONE | 4 tests added (2 regular-local, 2 `_sl*`-synthetic) |

### Implementation deviations from the plan

**§4.6 / §8.3 -- `lastReadIdx` algorithm:**
The plan describes a tail-block backward scan using `Block.VariableStatus(uid)`.
The actual implementation uses a **forward scan of single-statement blocks** instead:
```go
lastReadIdx := -1
for i, stmt := range body.Statements {
    b := &Block{Statements: []Statement{stmt}}
    if b.VariableStatus(param.Source.Uid) == VReferenced {
        lastReadIdx = i
    }
}
```
Reason: `Block.variableStatus` returns on the **first** non-`VIgnored` result,
not the last.  A backward tail-block scan would find the last i where the tail
has ANY read, but because the tail may contain multiple reads, it can't
distinguish which statement contains the last read.  The forward
single-statement scan is correct and equivalent.

**§8.5 -- `_sl*` absorption: no extra `p = zero_or_init` insertion needed:**
The plan says to insert `p = zero_or_init` at the former `_sl*` declaration
site.  In practice, phase 1 already inserts zero-init assignments inside the
branches (e.g., `_sl0 = 0;`) for every member that lacked an initializer.
After renaming those to `p`, the zero-inits (`p = 0;`) are already in place
and can be elided by the subsequent `CheckVars` pass if they are overwritten
before any read.  No extra insertion is needed.

**§6 -- Test cases use `_new_integer()` not constants:**
The plan's example inputs used integer constants (`5`, `7`) and a
forward-declared `condition()` function.  Integer constants get constant-folded
and `if (constant)` gets simplified, obscuring the merge.  Forward declarations
print as `// integer condition();` (commented out) in the output, breaking the
OUTPUT comparison.  The actual tests use `_new_integer(integer v)`, a built-in
test helper (declared in `scope.go`'s `initScope`) that has a side effect and
prevents folding.

**§6.5 -- Zero-init cleanup:**
The plan claimed `CheckVars` would always clean up zero-init assignments left
by `MergeVars`.  In practice, `ElideUnusedAssignments` (which does the cleanup)
only runs inside the main optimization loop, **not** after `MergeVars`.  The
extra `CheckVars` call added in §4.7 handles only the case where `CheckVars`
itself can prove the zero-init is overwritten before any read.  The test case
`zero-init-insertion` reflects the actual output (zero-inits remain when the
variable IS read later).

---

## 0. Background

In LSL/Mono all local variables are allocated when a function is entered,
regardless of their lexical scope.  Two variables that live in non-overlapping
(sibling) scopes therefore occupy distinct slots for the entire duration of the
call, even though at most one of them is ever "live" at any point in time.

This pass finds such sibling-scope variables of the same type within one
function and merges them into a single slot, reducing the per-call memory
footprint.

---

## 1. Correctness of the Scope-Path Observation

The user proposed a naming scheme `v_1_4_1_3_x` where the number sequence
encodes the path from the function body down through child-scope indices to the
scope containing `x`.

**The key claim is correct:** two variables are in non-overlapping scopes if
and only if neither scope path is a prefix of the other.

Proof sketch:
- If path(S_a) is a proper prefix of path(S_b), then S_b is nested inside S_a.
  Any execution that enters S_b must have already entered S_a, so both variables
  are live simultaneously.  They CONFLICT.
- If neither path is a prefix of the other, the paths diverge at some depth d,
  meaning they are children of the same ancestor scope but entered through
  different branches.  Only one branch executes per path through the function,
  so the two variables are never simultaneously live.  They are COMPATIBLE.

**However**, for the implementation we do not need to build path-encoded names.
The `Scope` objects already form a tree via their `parent *Scope` pointers.
Ancestry can be checked directly:

```go
// isAncestorScope returns true if candidate is ancestor-or-equal to s.
func isAncestorScope(candidate, s *Scope) bool {
    for s != nil {
        if s == candidate { return true }
        s = s.parent
    }
    return false
}

// scopesOverlap returns true when a and b can both be active at the same time.
func scopesOverlap(a, b *Scope) bool {
    return isAncestorScope(a, b) || isAncestorScope(b, a)
}
```

The path-encoded naming is a correct mental model but is not the mechanism used
in the implementation.

**Caveat -- `jump` statements:** If a `jump` transfers control from outside
scope S_n to a `@ label` inside S_n, skipping the variable's declaration /
zero-init assignment, the merged variable could hold a stale value.  To avoid
this the first implementation simply skips any function that contains a `Jump`
node.  This is conservative; a later version could do label-scope analysis.

---

## 2. Bytes Saved

Each local variable slot costs bytes regardless of whether it is ever
simultaneously live with another.  Exact costs depend on type and storage class
(see `sl_bench/results.md`).  The savings from merging one pair of sibling-
scope variables of the same type equal the cost of one slot of that type.  The
optimization is most valuable for STRING, VECTOR, and QUATERNION (large type
taxes) and for functions with many small lexical scopes (guard clauses, chains
of if/else-if, etc.).

---

## 3. Algorithm Overview  ✓ DONE

Per function/event body:

1. **Gate:** skip if function has no body, has `$reference` marker, or contains
   any `Jump` node.
2. **Collect:** gather all `VariableDecl` nodes together with their `*Scope`.
   Exclude parameters (`Source.IsParameter`), struct-backed variables
   (`StructName != ""`), and `$reference`-pinned sources (`Source.Referenced`).
3. **Partition by type:** only variables of the same LSL type can share a slot.
4. **Build conflict graph:** for each pair within the same type, add a conflict
   edge when `scopesOverlap(a.scope, b.scope)` is true.
5. **Greedy coloring:** assign "colors" (slot indices) so no two conflicting
   variables share a color.  Variables with the same color will share a slot.
   Skip groups of size 1 (nothing to merge).
6. **Transform AST:** for each multi-variable color group:
   a. Create a synthetic slot declaration at the start of the function body.
   b. Replace every member variable's `VariableDecl` with an assignment to the
      slot (or a zero-init assignment when the variable had no initializer).
   c. Rewrite every `LValue` that referenced a group member to reference the
      slot instead.
7. **Reparent** the function body.

After the pass, `CheckVars` runs again.  It will elide any zero-init assignment
whose value is never read before being overwritten.

---

## 4. Detailed Implementation  ✓ DONE

### 4.1 Pragma Gate  ✓

Gate on `#pragma merge-vars`.  Add the check at the top of `MergeVars()`:

```go
if !s.lexer.pragmas["merge-vars"] {
    return
}
```

Pattern identical to `ShrinkNames`, `HoistConstants`, `UnusedParams`.

### 4.2 New File: `script/optimize-varmerge.go`  ✓ (also added `case "merge-vars":` to `lex.go` pragma whitelist -- plan omission)

Create this file in the `script` package.  It contains:

- `isAncestorScope(candidate, s *Scope) bool`
- `scopesOverlap(a, b *Scope) bool`
- `hasJump(n Node) bool`
- `zeroExprForType(t KeyWord, yy yySymType) Expression`
- `(s *Script) MergeVars()`

Do NOT add anything to existing files except the two call sites in `optimize.go`
(section 4.7 below).

### 4.3 Helper: `hasJump`  ✓

```go
// hasJump returns true if any Jump node exists anywhere under n.
func hasJump(n Node) bool {
    found := false
    n.Walk(DepthFirst, nil, func(node Node, _ []Node, _ int) bool {
        if _, ok := node.(*Jump); ok {
            found = true
        }
        return !found
    })
    return found
}
```

### 4.4 Helper: `zeroExprForType`  ✓

The existing `zeroExprFor` in `optimize-expand-struct.go` does not handle
LIST.  Provide a version that does:

```go
func zeroExprForType(t KeyWord, yy yySymType) Expression {
    if t == LIST {
        return &List{yy: yy}
    }
    return zeroExprFor(t, yy)
}
```

### 4.5 Data Structures Inside `MergeVars`  ✓

```go
type localVar struct {
    decl  *VariableDecl
    stmt  *AStatement  // the AStatement wrapping the decl in its block
    block *Block       // block that directly owns stmt
    scope *Scope       // vd.yy.scope at declaration time
    src   *Source
}
```

### 4.6 Full `MergeVars` Function  ✓ (see §8 deviation notes for lastReadIdx algorithm and _sl* absorption)

Below is a pseudocode-annotated sketch; implement this literally in Go.

```go
func (s *Script) MergeVars() {
    defer s.TraceIn()()
    defer s.bailOnFailure()

    if !s.lexer.pragmas["merge-vars"] {
        return
    }

    changed := false
    defer func() {
        if changed {
            s.changed = true
        }
    }()

    slotCounter := 0 // used to generate unique slot names

    // Walk every function/event body.
    s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
        fn, ok := n.(*Function)
        if !ok || fn.Body == nil {
            return true
        }
        // Skip functions that contain jump statements.
        if hasJump(fn.Body) {
            return true
        }

        // --- Step 1: Collect all local VariableDecl nodes ---
        var vars []localVar
        fn.Body.Walk(DepthFirst, nil, func(inner Node, innerChain []Node, _ int) bool {
            vd, ok := inner.(*VariableDecl)
            if !ok {
                return true
            }
            src := vd.Source
            if src == nil || src.IsParameter || src.Referenced {
                return true
            }
            if vd.StructName != "" {
                return true
            }
            // Find the AStatement and Block that directly own this decl.
            // innerChain is [fn.Body, ..., Block, AStatement].
            var ownerStmt *AStatement
            var ownerBlock *Block
            for i := len(innerChain) - 1; i >= 0; i-- {
                if as, ok := innerChain[i].(*AStatement); ok {
                    ownerStmt = as
                } else if b, ok := innerChain[i].(*Block); ok && ownerStmt != nil {
                    ownerBlock = b
                    break
                }
            }
            if ownerStmt == nil || ownerBlock == nil {
                return true
            }
            vars = append(vars, localVar{
                decl:  vd,
                stmt:  ownerStmt,
                block: ownerBlock,
                scope: vd.yy.scope,
                src:   src,
            })
            return true
        })

        if len(vars) < 2 {
            return true
        }

        // --- Step 2: Partition by type ---
        byType := map[KeyWord][]int{} // type -> indices into vars[]
        for i, v := range vars {
            byType[v.decl.Type] = append(byType[v.decl.Type], i)
        }

        for _, indices := range byType {
            if len(indices) < 2 {
                continue
            }

            // --- Step 3: Build conflict graph (index -> set of conflicting indices) ---
            conflicts := make([]map[int]bool, len(indices))
            for i := range conflicts {
                conflicts[i] = map[int]bool{}
            }
            for i := 0; i < len(indices); i++ {
                for j := i + 1; j < len(indices); j++ {
                    ia, ib := indices[i], indices[j]
                    if scopesOverlap(vars[ia].scope, vars[ib].scope) {
                        conflicts[i][j] = true
                        conflicts[j][i] = true
                    }
                }
            }

            // --- Step 4: Greedy coloring ---
            color := make([]int, len(indices))
            for i := range color {
                color[i] = -1
            }
            for i := range indices {
                used := map[int]bool{}
                for j := range conflicts[i] {
                    if color[j] >= 0 {
                        used[color[j]] = true
                    }
                }
                c := 0
                for used[c] {
                    c++
                }
                color[i] = c
            }

            // Group by color; only process colors with >= 2 members.
            colorGroups := map[int][]int{}
            for i, c := range color {
                colorGroups[c] = append(colorGroups[c], i)
            }

            for _, members := range colorGroups {
                if len(members) < 2 {
                    continue
                }

                // --- Step 5: Create slot declaration at function body top ---
                typ := vars[indices[members[0]]].decl.Type
                slotName := fmt.Sprintf("_sl%d", slotCounter)
                slotCounter++

                // Register the new identifier in the function body's scope.
                // fn.Body.yy.scope is the outermost local scope of the function.
                yy := fn.Body.yy
                slotDecl := &VariableDecl{
                    yy:   yy,
                    Type: typ,
                    Name: slotName,
                }
                slotSrc := yy.scope.Add(&yy, typ, slotName, slotDecl)
                s.lexer.uid2source[slotSrc.Uid] = slotSrc

                // Prepend to function body.
                fn.Body.Statements = append(
                    []Statement{&AStatement{yy: yy, Node: slotDecl}},
                    fn.Body.Statements...,
                )

                // --- Step 6: Transform each member variable ---
                for _, mi := range members {
                    v := vars[indices[mi]]
                    vd := v.decl
                    vdYY := vd.yy

                    // Build an LValue that references the slot.
                    slotLV := &LValue{
                        yy:     vdYY,
                        Type:   typ,
                        Name:   slotName,
                        Source: slotSrc,
                    }

                    // Determine the replacement for the VariableDecl statement.
                    var initExpr Expression
                    if vd.Value != nil {
                        initExpr = vd.Value
                    } else {
                        initExpr = zeroExprForType(typ, vdYY)
                    }

                    // Replace VariableDecl with: slotName = initExpr
                    assign := &Binop{
                        yy:    vdYY,
                        Op:    '=',
                        Left:  slotLV,
                        Right: initExpr,
                    }
                    v.stmt.Node = assign

                    // Rename all LValue references from v.src to slotSrc.
                    fn.Body.Walk(DepthFirst, nil, func(inner Node, _ []Node, _ int) bool {
                        lv, ok := inner.(*LValue)
                        if !ok || lv.Source != v.src {
                            return true
                        }
                        lv.Name = slotName
                        lv.Source = slotSrc
                        return true
                    })
                }

                changed = true
            }
        }

        s.needsReparent = true
        return true
    })
}
```

**Important implementation notes:**

1. The `Walk` used to collect `vars` must be `DepthFirst` so parent chain
   (`innerChain`) is populated correctly.

2. `fn.Body.yy.scope` is the correct scope for the slot declaration.  The
   `Scope.Add` signature is:
   ```go
   func (s *Scope) Add(yy *yySymType, kind KeyWord, name string, node Expression) *Source
   ```
   Pass `&yy` (address of the local `yy` copy).

3. After prepending the slot `AStatement` to `fn.Body.Statements`, call
   `reparent(fn.Body)` at the end of processing this function (or set
   `s.needsReparent = true` as shown).

4. The `Binop` for `'='` assignment: `Op: '='` is the single-rune assignment.
   Check that `assignment['=']` is `true` in the optimizer's `assignment` map
   before relying on it; the map is defined in `optimize-vars.go` / `grammar.go`.

5. When `initExpr` is taken from `vd.Value`, it must be cloned if `vd.Value`
   might appear elsewhere in the tree.  Use `vd.Value.Clone().(Expression)`.
   Since we are replacing the `VariableDecl` (removing it from the tree),
   its `Value` subtree is being moved to the new `Binop`, which is fine
   *only* if no other tree node shares that pointer.  After optimizer passes
   values should not be shared, but to be safe: always clone with
   `vd.Value.Clone().(Expression)`.

6. After all transformations, `CheckVars` (called by the pipeline) will
   remove zero-init assignments that are overwritten before their first read,
   keeping the output clean.

7. The `uid2source` map on the lexer must be updated for the new slot:
   ```go
   s.lexer.uid2source[slotSrc.Uid] = slotSrc
   ```
   Failure to do this causes `CheckSources` / `CheckUndefined` to complain
   about unknown identifiers.

8. Slot names (`_sl0`, `_sl1`, ...) use a counter that persists across all
   functions in one script to guarantee uniqueness.  Since each function has
   its own scope, the same name in two different function scopes is fine (they
   have different `Scope.id`), but it is simpler to just keep the counter
   monotonically increasing.

### 4.7 Pipeline Insertion in `optimize.go`  ✓

In the `Optimize()` function, after the second optimization loop ends and
`CheckVars` has run, add:

```go
s.CheckVars()       // already there
s.MergeVars()       // NEW: merge sibling-scope variables of the same type
if s.changed {      // NEW: if MergeVars changed anything, re-run CheckVars
    s.changed = false
    s.CheckVars()   // cleans up any now-unnecessary zero-init assignments
}
s.HoistConstants()  // already there
```

The `s.changed` flag will have been set to `true` inside `MergeVars` if any
merges happened; reset it before the extra `CheckVars` call so the pipeline
flag is clean for subsequent passes.

The exact insertion point (showing context from `optimize.go`):

```go
    s.CheckErrors()
    s.WalkStates(nil)
    s.CheckVars()
    s.MergeVars()          // <-- ADD
    if s.changed {         // <-- ADD
        s.changed = false  // <-- ADD
        s.CheckVars()      // <-- ADD
    }                      // <-- ADD
    s.HoistConstants()
    s.RewriteListAppends()
```

---

## 5. Edge Cases  ✓ DONE

| Situation | Handling |
|-----------|----------|
| Function contains a `Jump` | Skip the entire function |
| Variable is `$reference`-pinned | Excluded by `src.Referenced` check |
| Struct-backed variable | Excluded by `vd.StructName != ""` check |
| Parameter | Excluded by `src.IsParameter` check |
| Variable with side-effectful init | Clone the init expr; it becomes an assignment -- the assignment stays |
| LIST type | Use `&List{yy: yy}` as zero value (empty list).  Merging lists is valid but note the list zero-value is `[]`, not `0`. |
| Variable used in field-write `v.x = 1` | The `LValue` rename changes `lv.Source`; the field access is the parent `Binop` whose `Left` is the LValue -- this renames correctly since we rename the LValue, not the Binop |
| `ShrinkNames` also runs | No conflict: ShrinkNames will rename the synthetic `_sl*` names along with everything else |
| Two variables in the same scope (same block) | `scopesOverlap` returns true (they share scope, which is its own ancestor), so they get a conflict edge and are NOT merged |
| Single-variable color group | Skipped (`len(members) < 2`) |
| Zero-init for a variable of type KEY | `zeroExprFor` returns `Typecast{KEY, StringConstant{""}}` which is correct |

---

## 6. Test Cases  ✓ DONE

> **Deviation:** Tests use `_new_integer(integer v)` (a built-in test helper
> in `initScope`) rather than integer constants or `condition()`.  Integer
> constants get constant-folded.  Forward declarations print as
> `// integer condition();` (commented out), breaking OUTPUT comparisons.
> `_new_integer` has a side effect that prevents folding and is always available
> in the test environment.

Add a new test case file `script/test_cases/test-merge-vars`.  Use the same
format as `test-shrink-names` (NAME/INPUT/OUTPUT blocks).

### 6.1 Basic integer merge

```
NAME:   basic-int-merge
INPUT:
    #pragma merge-vars
    myFunc() {
        if (1) {
            integer a = 5;
            llOwnerSay((string)a);
        } else {
            integer b = 7;
            llOwnerSay((string)b);
        }
    }
    default { state_entry() { myFunc(); } }
OUTPUT:
    myFunc() {
        integer _sl0;
        if (1) {
            _sl0 = 5;
            llOwnerSay((string)_sl0);
        } else {
            _sl0 = 7;
            llOwnerSay((string)_sl0);
        }
    }
    default { state_entry() { myFunc(); } }
```

Note: the optimizer will fold `if (1)` and simplify further if other pragmas
are in effect; for the test use `#pragma merge-vars` alone so that folding does
not obscure the merge.  If the constant-folding optimizer runs unconditionally
(not pragma-gated), choose a non-constant condition such as `if (llGetAgentCount() > 0)`.

### 6.2 Nested scope (no merge)

Two variables where one is nested inside the other must NOT be merged.

```
NAME:   nested-no-merge
INPUT:
    #pragma merge-vars
    myFunc() {
        integer outer = 1;
        {
            integer inner = 2;
            llOwnerSay((string)(outer + inner));
        }
    }
    default { state_entry() { myFunc(); } }
OUTPUT:
    myFunc() {
        integer outer = 1;
        { integer inner = 2; llOwnerSay((string)(outer + inner)); }
    }
    default { state_entry() { myFunc(); } }
```

### 6.3 Jump skips function

```
NAME:   jump-no-merge
INPUT:
    #pragma merge-vars
    myFunc() {
        if (1) {
            integer a = 5;
            jump done;
            llOwnerSay((string)a);
        } else {
            integer b = 7;
            llOwnerSay((string)b);
        }
        @ done;
    }
    default { state_entry() { myFunc(); } }
OUTPUT:
    myFunc() {
        if (1) {
            integer a = 5;
            jump done;
            llOwnerSay((string)a);
        } else {
            integer b = 7;
            llOwnerSay((string)b);
        }
        @ done;
    }
    default { state_entry() { myFunc(); } }
```

### 6.4 Type mismatch (no merge)

```
NAME:   type-mismatch-no-merge
INPUT:
    #pragma merge-vars
    myFunc() {
        if (1) {
            integer a = 5;
            llOwnerSay((string)a);
        } else {
            float b = 7.0;
            llOwnerSay((string)b);
        }
    }
    default { state_entry() { myFunc(); } }
OUTPUT:
    myFunc() {
        if (1) {
            integer a = 5;
            llOwnerSay((string)a);
        } else {
            float b = 7.0;
            llOwnerSay((string)b);
        }
    }
    default { state_entry() { myFunc(); } }
```

### 6.5 Zero-init insertion and cleanup

> **Deviation:** The plan claimed `CheckVars` would clean up zero-init
> assignments.  In practice `ElideUnusedAssignments` (which does this) only
> runs inside the main optimisation loop, not after `MergeVars`.  The extra
> `CheckVars` call in §4.7 handles only the narrow case where the zero-init is
> provably overwritten before any read.  The real test (`zero-init-insertion`)
> checks that zero-inits **remain** when the merged slot IS read later.

When a variable has no initializer, a zero-init is inserted.  If the variable
is immediately assigned before any read, `CheckVars` (run after `MergeVars`)
should elide the zero-init.

```
NAME:   zero-init-cleanup
INPUT:
    #pragma merge-vars
    myFunc() {
        integer result;
        if (llGetAgentCount() > 0) {
            integer x;
            x = llGetAgentCount();
            result = result + x;
        } else {
            integer y;
            y = 42;
            result = result + y;
        }
        llOwnerSay((string)result);
    }
    default { state_entry() { myFunc(); } }
```

The `x` and `y` variables are in sibling scopes and have no initializers.
After merging into `_sl0`, zero-inits `_sl0 = 0` are inserted.  Because `x`
and `y` are immediately assigned (`_sl0 = llGetAgentCount()` / `_sl0 = 42`)
before any read of `_sl0`, `ElideUnusedAssignments` / `CheckVars` will remove
the zero-init assignments, leaving just the real assignments.

### 6.6 Three-way merge (else-if chain)

Three sibling branches each declaring one integer should all collapse to one
slot.

```
NAME:   three-way-merge
INPUT:
    #pragma merge-vars
    integer condition();
    myFunc() {
        integer r;
        if (condition() == 1) {
            integer a = 10;
            r = a;
        } else if (condition() == 2) {
            integer b = 20;
            r = b;
        } else {
            integer c = 30;
            r = c;
        }
        llOwnerSay((string)r);
    }
    default { state_entry() { myFunc(); } }
```

Expected: `a`, `b`, `c` all merge into `_sl0`.  `r` is at function-body scope
and conflicts with all three (it is an ancestor); it is NOT merged with them.

### 6.7 No-pragma (pass skipped)

```
NAME:   no-pragma
INPUT:
    myFunc() {
        if (llGetAgentCount() > 0) {
            integer a = 5;
            llOwnerSay((string)a);
        } else {
            integer b = 7;
            llOwnerSay((string)b);
        }
    }
    default { state_entry() { myFunc(); } }
OUTPUT:
    myFunc() {
        if (llGetAgentCount() > 0) {
            integer a = 5;
            llOwnerSay((string)a);
        } else {
            integer b = 7;
            llOwnerSay((string)b);
        }
    }
    default { state_entry() { myFunc(); } }
```

---

## 7. Approach Validation Before Coding  ✓ DONE

Before writing `optimize-varmerge.go`, verify the following by reading the
relevant existing optimizer code:

1. **`Scope.Add` signature** -- in `scope.go`: confirm it accepts
   `(yy *yySymType, kind KeyWord, name string, node Expression)`.
2. **`assignment` map** -- confirm `assignment['=']` is true (should be in
   `grammar.go` or `optimize-vars.go`).
3. **`AStatement.Node` field** -- confirm it can hold a `*Binop` (it holds a
   `Node`, so yes; `String()` on `AStatement` appends `;` for non-`Statement`
   nodes, which is what we want for an assignment expression).
4. **`Block.Statements` prepend** -- confirm that prepending to a `[]Statement`
   slice and then calling `s.needsReparent = true` is the correct idiom (see
   `optimize-autoinline.go` line 246 for a working example of prepending to
   `body.Statements`).
5. **`isAncestorScope` ceiling** -- do NOT stop the walk at the function body
   scope; walking all the way to `nil` is correct and safe.  The function body
   scope is always a shared ancestor for all in-function scopes, so two
   in-function variables always share at least the function body as ancestor --
   but for DIFFERENT variables in the same function, we only care whether one's
   scope is a *proper* prefix of the other's.  Two variables declared at the
   same scope level (same `*Scope` pointer) get `scopesOverlap` = true (the
   scope is its own ancestor) so they are NOT merged, which is correct.

---

## 8. Extension: Parameter Slot Reuse  ✓ DONE

This section describes an extension to `MergeVars` that reuses parameter slots
for local variables once the parameter value is no longer needed.  It is more
complex than the sibling-scope pass and should be implemented separately, after
the basic pass is working and tested.

### 8.1 Motivation

Function parameters occupy the lowest-numbered slots in the frame (slot 1, 2,
..., K for K parameters).  These are the cheapest slots (14 bytes/access for
slots 1–4).  Once a parameter's value has been fully consumed, its slot sits
idle for the rest of the call.  A local variable declared later in the function
could reuse that slot instead of taking a new (potentially more expensive) one.

Example (user-written LSL pattern):

```lsl
link_message(integer sender, integer num, string str, key id) {
    if (num == MSG_OPEN)      { ... }
    else if (num == MSG_CLOSE){ ... }
    // num is never read again after the switch -- reuse its slot:
    integer count = llGetListLength(parse(str));
    ...
}
```

The optimizer can detect that `num` is dead after the if/else chain and merge
`count` into `num`'s slot automatically, saving one integer slot declaration.

### 8.2 Difference from Sibling-Scope Merging

| Aspect | Sibling-scope (`MergeVars` phase 1) | Parameter reuse (phase 2) |
|--------|--------------------------------------|---------------------------|
| Overlap detection | Scope tree ancestry | Liveness: last read of parameter |
| Canonical slot | New synthetic `_sl*` declaration | Existing parameter variable |
| New decl needed | Yes (hoisted to function top) | No (parameter IS the slot) |
| Zero-init needed | Yes (slot may be dirty from prior merge group member) | Depends: if merged local has no init, insert `param = zero_value`; if it has an init, insert `param = init_expr` |

The AST transformation is otherwise identical: replace the local's
`VariableDecl` with a `Binop` assignment to the parameter, rename all
`LValue` references from the local's `Source` to the parameter's `Source`.

### 8.3 Liveness Check: "Is the parameter dead after point X?"  ✓ (implemented differently -- see status deviation note)

Use the existing `VariableStatus` infrastructure.  Given the function body and
a split index `i` (the statement after which we claim the parameter is dead):

```go
// Build a fake block from statements[i+1:] and check parameter status.
tail := &Block{Statements: fn.Body.Statements[i+1:]}
if tail.VariableStatus(param.Source.Uid) == VReferenced {
    // param still has reads after statement i; cannot reuse yet
}
```

`VReferenced` means the parameter is read.  `VAssigned` (written but not read)
or `VIgnored` (not mentioned) both indicate the parameter value is no longer
needed after index `i`.

Walk backwards through `fn.Body.Statements` to find the largest `i` (latest
statement) such that the tail block does NOT reference the parameter.  That `i`
is the "last live statement" for the parameter.

**Caution:** This analysis only works correctly on the flat function body
statements.  For parameters that are read inside nested blocks (inside an `if`,
`while`, etc.), the `VariableStatus` call on the tail will return `VReferenced`
as long as the nested block is in the tail, even if the nested block is the
last reference.  This is conservative and safe: we may miss some merge
opportunities, but we will never incorrectly merge a parameter that is still
live.

### 8.4 Finding Compatible Local Variables  ✓

After establishing that parameter `p` (type T) is dead after statement index
`i`, collect all `VariableDecl` nodes in the function whose:

1. Type is T.
2. Declaring scope is contained within `fn.Body.Statements[i+1:]` OR the
   variable is declared at the function body level at index > i.
3. `Source.Referenced` is false.
4. `StructName` is empty.

These locals are candidates for merging into `p`.  They may themselves have
sibling-scope conflicts with each other (handled by the existing conflict graph
from phase 1).  The parameter slot counts as an additional "color" in the
graph coloring: assign `p`'s color to the highest-frequency eligible local,
and let the remaining locals continue through phase 1's coloring.

### 8.5 Interaction with Phase 1  ✓ (see status deviation note re: no extra insertion needed)

Run parameter reuse AFTER the sibling-scope pass within the same `MergeVars`
function.  The phase 1 pass may have already merged some locals together.
Phase 2 then looks at the merged slot variables (the synthetic `_sl*` decls)
and also the remaining unmerged locals, and checks whether any of them can
absorb a parameter slot.

If a synthetic `_sl*` declaration (created by phase 1) can be merged into a
parameter slot:
1. Remove the `_sl*` `VariableDecl` from the function body top.
2. Rename all `LValue` references from `_sl*`'s `Source` to `p`'s `Source`.
3. Insert `p = zero_or_init` at the point where `_sl*` was declared
   (i.e., the first statement that now references `p` in its new local-variable
   role; this is actually the first merged local's original declaration point).

### 8.6 Gate  ✓

Parameter reuse is part of `#pragma merge-vars` — no separate pragma needed.
It is simply an additional sub-pass that runs if the basic pass is enabled.

### 8.7 Test Cases for Parameter Reuse  ✓ (4 tests: 2 regular-local, 2 _sl*-synthetic)

Add to `script/test_cases/test-merge-vars`:

```
NAME:   param-slot-reuse-basic
INPUT:
    #pragma merge-vars
    integer condition();
    myFunc(integer p) {
        if (p == 1) { llOwnerSay("one"); }
        else        { llOwnerSay("other"); }
        integer local = condition();
        llOwnerSay((string)local);
    }
    default { state_entry() { myFunc(1); } }
OUTPUT:
    integer condition();
    myFunc(integer p) {
        if (p == 1) { llOwnerSay("one"); }
        else        { llOwnerSay("other"); }
        p = condition();
        llOwnerSay((string)p);
    }
    default { state_entry() { myFunc(1); } }
```

`local` is merged into `p` because `p` is not read after the if/else.
The declaration `integer local = condition();` becomes `p = condition();`.

```
NAME:   param-still-live-no-merge
INPUT:
    #pragma merge-vars
    integer condition();
    myFunc(integer p) {
        if (p == 1) { llOwnerSay("one"); }
        integer local = condition();
        llOwnerSay((string)(local + p));
    }
    default { state_entry() { myFunc(1); } }
OUTPUT:
    integer condition();
    myFunc(integer p) {
        if (p == 1) { llOwnerSay("one"); }
        integer local = condition();
        llOwnerSay((string)(local + p));
    }
    default { state_entry() { myFunc(1); } }
```

`p` is still read in the final `llOwnerSay`; no merge.

---

## 9. Files Modified  ✓ DONE

| File | Change | Status |
|------|--------|--------|
| `script/optimize-varmerge.go` | **Create (new file)** -- all new code | ✓ created |
| `script/optimize.go` | Add 5 lines after `s.CheckVars()` (section 4.7) | ✓ done |
| `script/lex.go` | Add `case "merge-vars":` to pragma whitelist | ✓ done (plan omission) |
| `script/test_cases/test-merge-vars` | **Create (new file)** -- 11 test cases | ✓ created |

---

## 10. Build and Test  ✓ DONE

```
cd ~/lsl/lslparse/script
go build ./...
go test -run TestBasic/test-merge-vars ./...
go test ./...          # all tests must still pass
```
