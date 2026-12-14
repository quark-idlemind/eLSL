# eLSL Stencils: Design Document

Status: IMPLEMENTED 2026-07-13 (v1; see "Implementation deviations" below)

## 1. Motivation

LSL has no closures, no references, and no way to create "an instance" of
anything.  Per-instance state plus the functions that manage it can only be
replicated by hand, stamping out the same code with different names:

```
integer magicChan;
integer magicHandle = -1;
integer newMagicChan() {
    magicChan = ((integer)llFrand(0x7000000) + 0x80000);
    if (magicHandle != -1)
        llListenRemove(magicHandle);
    magicHandle = llListen(magicChan, "", llGetOwner(), "");
    return magicChan;
}
closeMagicChan() {
    if (magicHandle != -1) {
        llListenRemove(magicHandle);
        magicHandle = -1;
    }
}
```

Writing a second dialog means writing all of this again with a different
prefix.  A stencil lets the author write the pattern once and stamp it per
instance at compile time, at zero runtime cost: each instantiation compiles
to exactly the code that would have been written by hand.  The name: code is
stamped out through the stencil, once per instance.

This is deliberately NOT generics (no type parameters) and NOT a $struct
extension ($struct is list-backed at runtime; a stencil instance has zero
runtime existence -- it is purely a compile-time naming and stamping
mechanism).  The closest prior art is D's `mixin template`; the closest
in-family precedent is the ExpandAlias/ExpandStructs style of Translate-phase
lowering.

## 2. Concepts and terminology

- **Stencil**: a named, parameterized bundle of top-level declarations,
  written once.  Declared with the new `$stencil` keyword.
- **Instance**: one stamped copy of a stencil, created by an instantiation
  statement at global scope.  An instance has a name (e.g. `Magic`).
- **Member**: a symbol the stencil declares per instance, marked with a
  leading `.` (e.g. `.Chan`).  After instantiation the member is a single
  ordinary flat global symbol whose identifier is `Magic.Chan`.
- **Const formal**: an instantiation parameter.  Const formals are members
  fixed at instantiation time (see 4.3).

## 3. Syntax

### 3.1 Stencil declaration

```
$stencil newDialog(integer .base = 0x80000) {
    integer .Chan;
    integer .Handle = -1;

    integer .NewChan() {
        .Chan = ((integer)llFrand(0x7000000) + .base);
        if (.Handle != -1)
            llListenRemove(.Handle);
        .Handle = llListen(.Chan, "", llGetOwner(), "");
        return .Chan;
    }

    .CloseChan() {
        if (.Handle != -1) {
            llListenRemove(.Handle);
            .Handle = -1;
        }
    }
}
```

- Allowed only at global scope.
- The body contains ordinary eLSL top-level declarations (globals,
  functions, constants) whose names carry the `.` member marker.
- Unmarked names inside the body refer to the enclosing global scope as
  usual: a stencil may freely call shared global helpers, library
  functions, and ll* builtins.  There is no shadowing: a member `.Foo` and
  a global `Foo` are distinct and both remain accessible.

### 3.2 The member marker

`.Name` is the member identifier with the instance slot left blank;
instantiation fills the hole, producing the flat identifier
`<Instance>.Name`.  Declaration syntax, body references, and the
post-expansion symbol all have the same shape.

Rules:

- `.Name` (declaration or reference) is valid ONLY inside a stencil body.
  Anywhere else it is a compile error.
- Inside a member function, locals and parameters are ordinary unmarked
  identifiers.  Declaring a local or parameter with the `.` marker is a
  compile error (a per-instance local has no meaning).
- Members reference each other with the marker (`.NewChan()`, `.Handle`),
  with the same forward-reference rules as globals: a member function may
  reference a member declared later in the body.
- Lexing: a `.` followed by an identifier character starts a marked
  identifier; a `.` followed by a digit still starts a float literal
  (`.5`).  Statement-position `.Foo = 3;` has no existing parse, so there
  is no grammar collision.

### 3.3 Instantiation

```
newDialog(Magic);             // uses .base default 0x80000
newDialog(Wizard, 0x100000);  // overrides .base
```

- Allowed only at global scope.  (The form `IDENT(IDENT, ...);` has no
  existing meaning at global scope, so the grammar is unambiguous.)
- The first argument is the instance name; remaining arguments bind the
  const formals positionally.  Omitted trailing formals take their
  defaults; a formal with no default must be supplied.
- Arguments must be compile-time constant expressions of the formal's
  declared type (same constant rules as `$const`).  The VALUE bound is the
  one the formal's declared type holds: a `float` formal, and every component
  of a `vector`, `rotation` or `list` formal, is a float32 slot, so an
  argument that folds to a wider double narrows there, exactly as SL narrows
  at a store (D46).  That is a real difference from `$const`, which is a name
  for an expression and narrows nowhere -- and it is forced, because the value
  is substituted into the body, where `.col.x` must find a literal vector to
  read from.  The rule applies at EVERY DEPTH, not just to the formal itself:
  a `vector` nested in a `list` formal is materialized as a literal vector with
  narrowed components, so a colour palette --
  `list .cols = [<210.0/255.0, 180.0/255.0, 140.0/255.0>]` -- is a legal default
  and a legal argument.  A constant with no literal form in the formal's type,
  such as `(vector)"<inf,2,3>"` -- a runtime string parse, since no vector
  literal spells an infinity -- is refused (E4058), in a nested position as well
  as a top-level one.  (`(vector)"<1,2,3>"` folds to the literal `<1,2,3>`
  and is accepted; U5.)
- A `key` formal is the one type whose value stays a CAST: `(key)"..."` binds
  as written, because a bare string would drop the tag that type-strict list
  operations read.  Only a cast LSL has qualifies, and LSL casts to `key` from
  `string` and from `key`, and from nothing else -- so `(key)1` and
  `(key)<1,2,3>` are refused (E4068 as an argument, E4067 as a default) rather
  than materialized into every stamp.  A bare string argument is still accepted
  and coerced, as 3.2 says.  The same holds for a `(key)` cast as an ELEMENT of
  a `list` formal -- `[(key)"...", 1]` binds and `[(key)1]` is refused, on the
  same test -- so the two positions admit exactly the same set.
- A constant that SL cannot evaluate is refused, and says so.  `1.0 / 0.0` is a
  compile-time constant, and it is a runtime Math Error in SL; the source form
  is what reproduces that error, so the value cannot be folded, and the refusal
  reports the fault (E4071 as an argument, E4070 as a default) rather than
  claiming the argument is not constant.  A fault in a component or a list
  element reads the same way.
- An arithmetic overflow to infinity (`1e30 * 1e30`) BINDS, and stamps
  `1e3000`.  The refusal was the float folder's, not the stencil's: a formal is
  a float32 slot, that slot is where SL narrows, and an infinity is a value the
  narrowing produces (S21).  A NaN -- `1e3000 - 1e3000` -- is still refused,
  because LSL has no NaN literal in any position to stamp.
- A negated container (`-<1,2,3>`, `-<1,2,3,4>`) BINDS, and stamps the
  componentwise negation.  This was the last constant a `$const` accepted and a
  formal refused, and it was never a stencil question either: unary minus over
  a container folded nowhere in the compiler, because the constant evaluators
  only ever negated a scalar.  `negateContainer` folds it now, so a `$const`, a
  global initializer and a formal all agree.  The sign of zero is kept --
  `-<0,1,2>` stamps a negative-zero x, which SL prints as `-0.00000` and
  `llAtan2` reads as a genuinely negative operand -- so the value stamped is the
  one SL computes.  A container with a non-constant component is still not
  constant, and still reports E4058/E4043.

### 3.4 Member access

```
integer c = Magic.Chan;
Magic.NewChan();
Wizard.CloseChan();
```

`Magic.Chan` is one identifier.  See 4.2 for the resolution rule.

## 4. Semantics

### 4.1 Stamping

Instantiation clones the stencil body once per instance.  Every marked
symbol `.X` becomes the flat symbol `Magic.X`:

- `Magic.X` is an ordinary global variable / function in every respect:
  scope registration, type checking, initialization order (globals keep
  their body order, inserted at the instantiation point), and every
  optimizer pass sees it as a plain global.  It has no runtime
  representation beyond what the equivalent hand-written global would have.
- Two instantiations produce fully independent copies.  Code size behaves
  exactly like the hand-written status quo; the existing passes then apply
  (unused members are reaped by dead-code elision, small members are
  candidates for auto-inline, etc.).

### 4.2 Name resolution and reservation

- **Instance names are fully reserved.**  After `newDialog(Magic)`, the
  bare identifier `Magic` may not be declared or referenced anywhere, at
  any scope (`integer Magic;` in a function is a compile error, as is a
  bare `Magic` in an expression).  Symmetrically, `newDialog(Magic)` is an
  error if `Magic` already names anything (global, function, state, label
  source, another instance, or a stencil).
- **`A.B` resolution**: when the parser sees `A.B`, it first looks up
  whether `A` names an instance.  If so, `A.B` is a single identifier; the
  Binop is replaced with the LValue (or call target) for the flat symbol.
  There is NO fallback: if `B` is not a member of `A`, the error is
  "Magic has no member B", not a downstream type error.  If `A` is not an
  instance, the existing paths (vector/rotation component access, $struct
  field access) apply untouched.
- **Chains** resolve leftmost pair first: `Magic.Pos.x` resolves
  `Magic.Pos` to a flat vector global, then `.x` is ordinary component
  access.  Members themselves cannot contain dots.
- **Ordering**: the `$stencil` declaration must precede its
  instantiations.  Member USES are not order-restricted: stamped members
  are ordinary globals, and LSL globals allow forward references, so an
  event or function textually before the instantiation point may
  reference `Instance.*` (implementation deviation from the original
  draft, which also required instantiation-before-use -- "use position"
  is meaningless for code inside event bodies anyway).  Instance-name
  reservation is order-independent: `integer Magic;` anywhere in the
  file conflicts with `newDialog(Magic)` regardless of which comes
  first.

### 4.3 Const formals are members

A formal `integer .base = 0x80000` declares a per-instance constant member
bound at instantiation.  Inside the body it is referenced as `.base`; after
stamping it behaves as if declared `$const` with the value the formal's type
holds (3.3 -- the narrowing is where the two part company), so it folds away
and costs nothing.  This avoids a third namespace: parameters
cannot shadow globals because they are members, and members never shadow
anything.

External code MAY read a const formal like any other member (`Magic.base`
is the constant `0x80000`).  DECIDED 2026-07-13.

### 4.4 Unmarked declarations in a stencil body

A top-level declaration WITHOUT the marker inside a stencil body is a
**compile error in v1**.

Rationale: with explicit markers, an unmarked `integer counter;` has three
possible meanings (error / ordinary global stamped per instantiation, i.e.
a duplicate-symbol bug / a shared symbol stamped once for all
instantiations).  The shared meaning is genuinely attractive -- it would
formalize the shared-helper pattern (bulky common logic stamped once, with
the enforceable rule that unmarked members may not reference marked ones)
-- but "declared on first instantiation" has real ordering subtleties.  The
error keeps that design space open.  See 8 (deferred work).

### 4.5 Checking

- Parse errors and marker/member-resolution errors (`.X` referenced but
  never declared, marker misuse) are reported once, at the stencil
  definition.
- Type checking runs on the stamped copies through the ordinary pipeline
  (BasicChecks, SetTypes, CheckSideEfects, ...), so instantiated code is
  held to exactly the same standard as hand-written code.  A stencil-body
  type error therefore surfaces once per instantiation, and each message
  carries its provenance: "in stencil newDialog, instantiated as Magic at
  line N".  The provenance is added where a diagnostic is RECORDED, so it
  reaches every check and every lowering pass without any of them knowing
  about stencils.
- Identical errors from additional instantiations are NOT deduplicated
  (2026-08-04, C33; the deduplication this section originally called for
  was never implemented and is now rejected).  The rule would have to be
  "identical in every instance means the mistake is in the stencil TEXT",
  and that reads a whole class of mistake backwards:

  ```
  $stencil st(integer .base = 1) { .Go() { .Chan = 100 / .base; } }
  st(A, 0);
  st(B, 0);
  ```

  Both stamps divide by zero, with the same message at the same position,
  and the stencil body is correct for every argument but these two.  The
  mistake is in the ARGUMENTS and the remedy is two edits at two
  instantiation lines -- which is exactly what the two messages name and
  what one collapsed message could not.  N instances of one typo do cost N
  lines, which is the price; each line says which stamp and where it came
  from, so none of them is a puzzle.

### 4.6 What a stencil body may not contain (v1)

- states, event handlers, or a `default` state;
- another `$stencil` declaration, or an instantiation;
- unmarked top-level declarations (4.4).

## 5. Output mangling

Emitted LSL cannot contain dotted identifiers.  The emitter renames
`Magic.Chan` to `Magic__Chan` (dot -> `__`).

The mangling is a pure emission-time spelling, applied AFTER every pass --
including `shrink-names`, which renames members
like any other global, so under those pragmas the mangled spelling never
appears at all.

**`Magic__Chan` is never a declared identifier.**  The symbol table only
ever contains the dotted form `Magic.Chan`.  Consequently there is NO
compile-time collision detection against user identifiers: a user may
declare their own `Magic__Chan` and the compiler will never see a
conflict.  In plain (non-renaming) output the emitted script would then
contain a duplicate identifier and fail to compile in Second Life -- a
loud failure, but a confusing one.  The README must explicitly state that
`__` in a user identifier remains allowed but may collide with stencil
mangling and cause difficult-to-diagnose errors.

- (`#preserve` accepted the dotted form and pinned the mangled spelling; the
  directive was removed with the obfuscation pass, since it existed only to
  protect a name from it.  `$reference` is the way to keep `shrink-names` from
  renaming a name.)
- Diagnostics, provenance comments, cross-reference output, and
  `show-elides` always print the dotted form, never the mangle.

## 6. Implementation sketch

- **Lexer**: a `.` followed by an identifier character yields a
  marked-identifier token (valid only while inside a stencil body; the
  float-literal path `.5` is unchanged).
- **Grammar**: a `$stencil` declaration node holding formals plus a
  normally-parsed body; an instantiation statement at global scope
  (`IDENT ( IDENT [, const-expr]* ) ;`).
- **New Translate pass `ExpandStencils`**, running before the other
  expansions (ExpandAlias and onward), so stamped code flows through every
  existing lowering and check as if hand-written.  Stencil declaration
  nodes are removed after expansion (never emitted).
- **Stamping = deep Clone + symbol rebinding.**  All the hard-won inliner
  discipline applies: never share a Node across AST slots, clone-purity,
  fresh label names per instantiation (CheckLabels already enforces
  per-body label uniqueness), scope re-registration, and Provenance
  stamping on cloned nodes so `#pragma provenance` and error messages can
  attribute output lines to the stencil and the instantiation site.
- **Symbol table**: `Magic.Chan` is stored verbatim (dot included) as the
  symbol name -- unspellable by ordinary declarations, so instance members
  can never be forged or accidentally shadowed, and duplicate
  instantiations are caught by the existing duplicate-global check.  The
  bare instance name `Magic` is registered as a reserving entry that
  rejects lookup and redeclaration.
- **Resolution**: the instance-first `A.B` rule is one added case in the
  existing deferred `var.field` machinery (ResolveFieldRefs).
- **Emitter**: dot -> `__` respelling at output time only (section 5); no
  symbol-table entry, no collision check.

## 7. Errors (catalog)

At the stencil definition:

- marked local/parameter declaration inside a member function;
- reference to an undeclared member `.X`;
- unmarked top-level declaration in the body;
- state / event / default / nested stencil / instantiation in the body;
- duplicate stencil name, or stencil name colliding with any global.

At the instantiation:

- unknown stencil; instantiation before the stencil's declaration;
- instance name already in use (any kind of symbol), or reused;
- wrong argument count; non-constant argument; argument type mismatch;
- missing argument for a formal with no default.

At use sites:

- `Magic` used bare (declaration or expression);
- `Magic.X` where `X` is not a member;
- `Instance.*` used before the instantiation;
- `.X` marker outside a stencil body.

(Deliberately NOT an error: a user identifier that happens to match a
mangled member spelling such as `Magic__Chan` -- see section 5.)

## 8. Deferred work (explicit non-goals for v1)

- **Shared (unmarked) members**: stamped once across all instantiations;
  may not reference marked members.  The v1 compile error reserves this
  space.
- **Instance-as-parameter**: passing one instance to another stencil's
  instantiation for compile-time composition (e.g. a dialog stencil that
  logs through a given logger instance).  The instantiation syntax should
  not foreclose this.
- **Event/state contribution**: stencils contributing clauses into event
  handlers.  The v1 idiom instead: the stencil exports a consume-style
  member (e.g. `.Consumed(channel, message)` returning whether it handled
  the event) and the user's `listen` handler is one short line per
  instance.
- **Instance name as a string: `string(.)`.**  Inside a stencil body,
  `string(.)` (the function-style cast applied to the bare marker) expands
  to the instance name as a string constant -- `"Magic"` -- for debug
  messages:

  ```
  llOwnerSay(string(.) + ": created new channel");
  ```

  Because it is a string constant it folds into concatenations like any
  literal, and because it is a string it cannot be combined into a symbol
  -- there is no back door to textual name splicing.  It composes with
  formatted strings for free (`%"%{string(.)}: created new channel"`,
  since `%{...}` accepts any expression); whether the shorthand `%{.}` is
  also accepted is a small sugar decision for when this is built.  Bare
  `.` outside these forms remains invalid.
- Relaxing the v1 ordering rules (stencil-before-instantiation,
  instantiation-before-member-use).

## 9. Testing plan

- `test-stencil` OUTPUT cases: single instantiation, two instantiations,
  default and overridden const formals, external read of a const formal
  (`Magic.base`), member chain (`Magic.Pos.x`), members calling members,
  stencil calling an unmarked shared global helper, member/global
  same-name coexistence (`Foo` vs `.Foo`).
- RESULT (dual-run) cases: two instances mutate their state independently;
  const formal folds correctly per instance.
- ERROR cases: one per catalog entry in section 7.
- Interaction cases: dead-code elision reaps an unused member of one
  instance but not the other; `shrink-names` renames members (mangled
  spelling absent from output); a user-declared `Magic__Chan` coexisting
  with instance Magic compiles without complaint (documented hazard, not
  an error); provenance output names the instantiation.

## 9.5 Implementation deviations (2026-07-13)

The v1 implementation (script/optimize-stencil.go and friends) matches this
document with these refinements:

- **The marked-lexing region opens at the `$stencil` keyword**, not at the
  body's '{', so formals lex as marked identifiers uniformly.
- **A ')' does not glue the '.'**: `(string).x` inside a body is a marked
  identifier (no valid construct puts a component-access dot after ')').
  A preceding identifier character or ']' still glues: `v.x` and
  `arr[0].y` keep their component/field reading inside a body.
- **Instantiation-before-use was relaxed** (see 4.2): members forward-
  reference like any global.
- **Instance-name reservation at non-global scopes** (a local
  `integer Magic;`, a label `@Magic`) is enforced by a dedicated check
  (CheckInstanceUses) after field resolution, since the instantiation-time
  lookup only sees globals.
- **Member functions register at the stencil's parse scope** (not the
  global scope) so same-named members of different stencils cannot collide
  at parse time; stamping re-registers each clone globally under its
  instance-qualified name.
- **Each instance gets a fresh copy of the stencil's parse-time scope
  tree** and re-registered Sources for every declaration, so no *Scope or
  *Source is shared between instances (a shared Source would alias their
  locals in variable-tracking passes).
- **#preserve** accepted the dotted form unchanged; removed along with the
  obfuscation pass it served.
- **Diagnostic provenance (4.5) shipped 2026-08-04, not with v1** (C33).
  Until then a fault in a stencil body printed the stencil's position once
  per instance with nothing telling the copies apart.  The deduplication
  4.5 also called for was rejected at the same time; the reason is there.

## 10. Design history (how we got here)

- Textual `{{name}}` splicing (Go-template style) was rejected:
  identifiers should never be cut open (case-transform operators, typos
  surviving until instantiation, errors pointing into generated text).
  The stencil body must be ordinary parseable LSL, checked at definition.
- Automatic prefixing of every top-level symbol was superseded by the
  explicit `.` marker after the shadowing problem was identified: with
  automatic prefixing, a member `Foo` silently captures references to an
  outer global `Foo` inside the body.  The marker keeps both accessible
  and makes per-instance symbols visually distinct.
- Unifying with $struct was rejected: $struct is list-backed at runtime
  (its strength is arrays of records); a stencil instance must have zero
  runtime cost.  Adding methods to $struct was likewise considered and
  REJECTED as part of this feature (2026-07-13) -- it is not deferred
  work, it will not be done here.
- A concatenation surface spelling (`newMagicChan` as sugar for
  `Magic.NewChan`) was considered and REJECTED (2026-07-13) -- not
  deferred, will not be done.  The semantics are "qualified member",
  never "string pasted into identifiers".
- `Magic.Chan` as a single flat identifier (not a runtime structure, not a
  namespace object) is the load-bearing decision: everything downstream of
  expansion sees ordinary globals, so every existing check and optimizer
  pass applies unchanged.
- The keyword `$stencil` was chosen (2026-07-13): code is stamped out
  through a stencil, once per instance.
