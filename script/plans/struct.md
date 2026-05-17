# Plan: Add Structure Types to eLSL

## 0. Branching

All work for this feature happens on a new branch named `struct`,
created from the current tip of `main`:

```
git checkout -b struct
```

This isolates the in-progress feature so unrelated fixes can still land
on `main` without merge contention.  Keep the branch rebased on `main`
periodically.  Merge back to `main` only when sections 6-11 are
complete and all tests pass.

This plan is intended to be handed off to Sonnet 4.6 for
implementation; it should be read top-to-bottom before any code is
written.

## 1. Overview

Add a compile-time-only `struct` feature to eLSL.  A struct collects a
fixed sequence of fields, each of a primitive LSL type (integer, float,
string, key, vector, rotation), and lays them out as a flat LSL `list`
in the generated output.  Two variable forms are supported:

* singleton: one struct per variable -> backed by a list whose elements
  are the struct's fields, in declaration order
* array: a sequence of structs -> backed by a list whose elements are
  the concatenation of every struct's field values

Like every other eLSL extension, structs disappear during translation:
the post-translation tree contains only standard LSL constructs
(lists, `llList2X`, `llListReplaceList`, etc.).

## 2. Language Surface

### 2.1 The `$struct` keyword

Following the project's existing convention for all new keywords (see
`script.go` and `lex.go`: `$alias`, `$break`, `$case`, `$const`,
`$enum`, `$init`, `$inline`, `$switch`, ...), the introduced keyword
is spelled **`$struct`**.  The leading `$` guarantees it cannot
collide with an identifier in any existing user script, since LSL
identifiers cannot start with `$`.

A user who wants the bare `struct` spelling can opt in with the same
mechanism used for every other extension keyword:

```
#pragma $struct
```

This pragma (handled by the existing pragma-keyword machinery in
`lex.go`) makes the identifier `struct` parse as the `STRUCT` token
just like `$struct` does.  Likewise, `#pragma -$struct` would disable
it if needed.

Throughout the rest of this document, the literal token written in
example source is `$struct`; substitute `struct` mentally whenever
the user has the pragma enabled.

### 2.2 Struct declaration (global only)

```
$struct NAME {
    FIELD_NAME TYPE
    ...
}
```

Constraints (enforced at parse time):

* TYPE is one of: `integer`, `float`, `string`, `key`, `vector`,
  `rotation` (`quaternion` accepted as a synonym, as elsewhere).
* TYPE may NOT be `list` or another `$struct`.
* Field names must be unique within the struct.
* Struct names must be unique across all globals (function names,
  states, variables, consts).
* Declarations are global only (no nested struct definitions).
* The body is newline-separated, like `$enum`/`$const ( ... )` blocks
  (see `enum`/`assignments` productions in `grammar.y`).

### 2.3 Singleton variable

```
$struct NAME varName;
$struct NAME varName = { FieldName: Value, ... };
```

Field initializers may be in any order; omitted fields take the
zero-value of the field's type.  Reading or assigning a field uses
`varName.FieldName`.

### 2.4 Array variable

```
$struct NAME []varName;
$struct NAME []varName = {
    { FieldName: Value, ... },
    ...
};
```

`varName += $struct NAME{FieldName: Value, ...}` appends a struct.
`varName[i].FieldName` accesses element `i`.  Element count is
`$len(varName) / Nfields`.

### 2.5 Restrictions (for the first cut)

* No struct-typed function parameters or return values.  (Future work;
  call out in the README as "not yet supported.")
* No nested struct literals as expressions outside of an assignment
  RHS or a `+=` to an array.  (Keeps grammar/optimizer simpler.)
* No `=` between two struct variables of the same type for the first
  cut; users can do it manually if needed.  (Easy follow-up.)

## 3. AST Additions (`script/types.go`)

Add three node types.  Each follows the existing pattern (`parent Node`,
`yy yySymType`, exported fields, a `String()`, and any other interface
methods).  After adding them to `types.go`, run `cd script && make` to
regenerate `types_all.go` and `types_generated.go`.

```go
// A StructField is a single field within a Struct declaration.
type StructField struct {
    Name string
    Type KeyWord
}

// A Struct is a compile-time struct declaration.  It is a global Node
// (appears in Script.Globals) but emits nothing to the generated LSL.
type Struct struct {
    parent Node
    yy     yySymType
    Name   string
    Fields []StructField
}

// A StructLiteral is a `struct NAME { Field: Value, ... }` expression
// used on the RHS of an initializer or `+=`.  It is lowered into a
// concatenated list before code generation.
type StructLiteral struct {
    parent  Node
    yy      yySymType
    Name    string                 // struct type name
    Values  map[string]Expression  // field name -> value
    Struct  *Struct                // resolved during a translate pass
}

// A StructFieldRef represents `var.Field` (singleton) or
// `var[i].Field` (array).  It is lowered into an llList2X call
// (read) or a slice assignment (write) during translation.
type StructFieldRef struct {
    parent   Node
    yy       yySymType
    Var      *LValue      // backing list variable
    Index    Expression   // nil for singleton; integer expression for array
    Field    string
    Struct   *Struct      // resolved during a translate pass
}
```

Required interface methods (the generator handles most; only
`String()`, `GetType()`, and `amStatement()` need hand-writing):

* `Struct`: implement `Skip()` returning `false`; `String()` returns
  `""` so the declaration itself emits nothing.  Implement a `Namer`
  via `GetName() string`.  Mark as `EmptyWalk` (no child Nodes that
  need walking; `StructField` is not a Node).
* `StructLiteral`: implement `GetType() KeyWord` (returns 0; the
  literal has no LSL type — the lowering replaces it with a `*List`).
  `String()` returns the source-form representation for tree dumps
  only; after lowering, no `StructLiteral` survives.
* `StructFieldRef`: implement `GetType() KeyWord` (returns the field's
  resolved type).  Like `StructLiteral`, it is replaced before code
  emission.

After regeneration, add `Struct`, `StructLiteral`, and `StructFieldRef`
to the `AllTypes` struct (auto-handled by `generators/types/types.go`).

### 3.1 Storing the struct table

Add a field to `Script`:

```go
Structs map[string]*Struct  // keyed by struct name
```

Populated as the parser sees each `struct NAME { ... }` global.
Looked up from `StructLiteral.Struct` / `StructFieldRef.Struct` during
the translate pass.

A `*Struct` is registered in the global `Scope.Identifiers` so the
existing redeclaration checks catch name collisions (`yy.addIdentifier`
in `scope.go`).  Use a new `KeyWord` value `STRUCT` so the scope code
can distinguish struct names from variables/functions.

## 4. Lexer Changes (`script/lex.go`)

* Add `"$struct"` to the `identifiers` map, mapping to a new token
  `STRUCT` (defined in `grammar.y`).  This is the primary, always-on
  spelling.  Do NOT also add a bare `"struct"` entry — it would
  collide with existing user identifiers.
* The `#pragma $struct` form is already wired up by the existing
  pragma-keyword machinery: when the user writes `#pragma $struct`,
  the lexer registers `struct` as an alias for the `$struct`
  identifier, so it tokenizes as `STRUCT`.  No additional lexer code
  is needed for that path; verify by re-reading the pragma handling
  alongside how `$switch`/`switch` already works (`script.go` doc
  comments cover this; the implementation is in `lex.go`).
* Consider adding `"$struct"` to `enhancedIdentifiers` so that
  `#pragma enhanced` enables the bare `struct` spelling alongside the
  other extensions.  Decision: include it, consistent with `$switch`,
  `$const`, etc.

## 5. Grammar Changes (`script/grammar.y`)

### 5.1 Tokens / types

```
%token STRUCT
%type <node>          struct_decl
%type <expression>    struct_literal
%type <strings>       struct_fields    // collected as "Name:Type" pairs, or use a new union type
%type <variabledecls> struct_var_decl
```

Probably cleanest to add a new union type `structlit *StructLiteral`
and `structfields []StructField`.

### 5.2 New productions

Hook `struct_decl` into the `global` rule (alongside `enum`, `const`,
etc.) and `struct_var_decl` into both `global_variables` and
`declaration` (the local-scope variable production).

In every production below, the `STRUCT` token is produced by the
lexer for either the spelling `$struct` (always) or the spelling
`struct` (only when `#pragma $struct` is in effect).  The grammar
itself does not care which spelling appeared.

```
struct_decl
    : STRUCT identifier send_newlines '{' maybenl struct_fields maybenl '}'
    {
        s := &Struct{
            yy:     yyDollar[1],
            Name:   $2,
            Fields: $6,
        }
        yyDollar[1].addIdentifier(STRUCT, $2, s)  // adds to scope
        yylex.(*yyLex).addStruct(s)               // also into Script.Structs
        $$ = s
    }
    ;

struct_fields
    : identifier typename
    | identifier typename '\n' struct_fields
    ;
```

Per the requirements, `typename` must NOT be `list` here.  Emit an
error in the action if `$2 == LIST`.

### 5.3 Variable declarations

```
struct_var_decl
    : STRUCT identifier identifier ';'
        // struct NAME var;  -> singleton, no init
    | STRUCT identifier '[' ']' identifier ';'
        // struct NAME []var; -> array, no init
    | STRUCT identifier identifier '=' struct_literal ';'
    | STRUCT identifier '[' ']' identifier '=' struct_array_init ';'
    ;

struct_literal
    : STRUCT identifier '{' field_inits '}'
    | '{' field_inits '}'           // when type is already known by context
    ;

field_inits
    : /* empty */
    | identifier ':' expression
    | identifier ':' expression ',' field_inits
    ;

struct_array_init
    : '{' struct_literal_list '}'
    ;

struct_literal_list
    : struct_literal
    | struct_literal ',' struct_literal_list
    ;
```

Each form emits a `*VariableDecl` whose `Type` is `LIST` (because the
generated LSL backing variable is a list) but whose `Value` carries the
unlowered `*StructLiteral` (singleton) or a `*List` of `*StructLiteral`
(array).  We also need to remember the struct type and array-ness for
later passes; add two fields to `VariableDecl`:

```go
StructType *Struct   // non-nil if this VariableDecl is a struct var
IsArray    bool      // true for `struct N []v` form
```

(These default to nil/false and are inert for non-struct decls.)

### 5.4 Field access (`var.Field` and `var[i].Field`)

The existing `lvalue` rule already handles `identifier PERIOD
identifier` for vector/quaternion components.  Extend that action: if
`lval.Source` resolves to a `*VariableDecl` with non-nil `StructType`,
build a `*StructFieldRef` with `Index: nil`; otherwise fall through to
the existing vector/rotation logic.

For `var[i].Field` we need a new lvalue form.  Add:

```
| identifier '[' expression ']' PERIOD identifier
```

When the identifier resolves to an array struct var, produce a
`*StructFieldRef` with `Index: $3`, `Field: $6`.  Otherwise emit an
error (LSL has no other `[]` indexing for non-slice lvalues).

### 5.5 `+=` on array struct vars

Already covered: `lvalue ADD_ASSIGN expression` exists.  The expression
side carries a `*StructLiteral` (the `struct NAME{...}` literal).  No
new grammar rule is needed; the translate pass handles the lowering.

## 6. Translate Pass: Lowering Structs

Add a new pass `ExpandStructs` to `script/optimize-expand.go`, called
from `(s *Script).Translate` *before* `BasicChecks` and `SetTypes`
(those passes need the lowered list operations to type-check
correctly).

`ExpandStructs` walks the tree (DepthFirst) and performs the following
rewrites.  Use `Replace(old, new)` (defined in `types_util.go`) for
each substitution and set `s.changed = true` so the optimizer
re-evaluates.

### 6.1 Resolve struct types

First sub-pass: for every `*VariableDecl` with a non-nil `StructType`,
every `*StructLiteral`, and every `*StructFieldRef`, fill in `Struct`
by name lookup via `Script.Structs[name]`.  Error if missing.

For struct-typed `*VariableDecl`s also rewrite `Type` to `LIST` if not
already so, so subsequent passes treat the variable as a list.

### 6.2 Lower struct literals (singleton init)

For a singleton initializer like:

```
struct MyStruct ms = { Name: "Claude", Value: 42 };
```

replace the `*StructLiteral` value with a `*List` whose `Exprs` are the
field values in declaration order; missing fields become the zero value
for the field's type (`""`, `0`, `0.0`, `NULL_KEY`, `ZERO_VECTOR`,
`ZERO_ROTATION`).  The owning `VariableDecl` already has `Type = LIST`,
so the output is just `list ms = ["Claude", 42];`.

For an uninitialized singleton:

```
struct MyStruct ms;
```

synthesize the zero-valued list as the initializer.  This matches the
example in the task description:

```
list ms = (list)"" + 0;
```

(Field-by-field cast/concatenation, mirroring the type promotion rules
LSL already applies to mixed list construction.)

### 6.3 Lower struct literals (array element)

```
ms += struct MyStruct{Name: "Claude", Value: 42};
```

becomes

```
ms += (list)"Claude" + 42;
```

The LHS of the `+=` is the backing `LIST` lvalue; the RHS is the same
field-by-field list construction as above.  Implemented by replacing
the `*StructLiteral` on the RHS with the concatenated list expression.

### 6.4 Lower struct array initializers

```
struct MyStruct []ms = {
    { Name: "Claude", Value: 42 },
    { Name: "Grok",   Value: 17 },
};
```

becomes a single flat `*List` initializer:

```
list ms = ["Claude", 42, "Grok", 17];
```

### 6.5 Lower field reads (`var.Field`, `var[i].Field`)

Replace each `*StructFieldRef` with an `llList2X` call selecting the
right offset.  Let `S = ref.Struct`, `i = index_of(ref.Field, S.Fields)`,
`N = len(S.Fields)`, and `T = S.Fields[i].Type`.

* Singleton (`Index == nil`): offset is the constant `i`.
* Array (`Index != nil`): offset is `N*Index + i`.  When `Index` is a
  constant the optimizer will fold the multiplication; otherwise emit
  the multiplication directly (the existing optimizer handles it).

The function name comes from the field type using the same mapping
already in `Slice.Expand` (`STRING -> llList2String`, etc.).  Emit:

```go
&Call{
    Return:     T,
    Name:       llList2Name(T),
    Parameters: []Expression{ref.Var, offsetExpr},
}
```

### 6.6 Lower field writes (`var.Field = expr`, `var[i].Field = expr`)

Look for `*Binop{Op:'='}` whose `Left` is a `*StructFieldRef`.  Lower
to `llListReplaceList`:

```go
&Binop{
    Op:   '=',
    Left: ref.Var,
    Right: &Call{
        Return:     LIST,
        Name:       "llListReplaceList",
        Parameters: []Expression{
            ref.Var,
            &List{Exprs: []Expression{rhs}},
            offsetExpr,
            offsetExpr,
        },
    },
}
```

Same offset rule as the read case.  After this pass, no
`*StructFieldRef` survives.

### 6.7 Compound assigns (`var.Field += expr`)

Handle by rewriting `lvalue OP= expr` to `lvalue = lvalue OP expr`
before invoking the field-write lowering.  The existing grammar
actions for `ADD_ASSIGN` etc. already produce `Binop{Op: ADD_ASSIGN,
Left, Right}`; rewrite that to `Binop{Op:'=', Left, Right:
Binop{Op:'+', Left, Right}}` when `Left` is a `*StructFieldRef`.  Then
fall through to 6.6.

## 7. Scope / Identifier Plumbing

`scope.go` already supports adding arbitrary nodes via
`yy.addIdentifier(kind, name, node)`.  Two changes:

1. Add `KEYWORD STRUCT` to the type-validation switch in
   `Scope.add()` so a `*Struct` node gets stored without the "ignore"
   debug print.
2. Extend `newLValue` so that when an identifier resolves to a
   struct-typed `*VariableDecl`, the returned `*LValue` carries
   `Type = LIST` (so existing slice/list machinery works) and a new
   field `StructType *Struct` for downstream lowering.

## 8. Type Checking

Most existing checks (`BasicChecks`, `CheckSources`, `CheckVars`)
operate on the lowered tree, so they need no change once
`ExpandStructs` has run.  Add a small struct-specific verifier in the
new pass:

* Every field name in a `*StructLiteral` must be defined on the
  resolved struct.
* Every initializer value's type must be assignable to the field type
  (use the same `allowedOps` / `Typecast` rules as elsewhere).
* `var[i].Field` requires `var` to be an array struct var; `var.Field`
  requires `var` to be a singleton.
* `var += struct N{...}` requires `var` to be an array struct var of
  the same type `N`.

Report errors via `yy.Errorf(...)`, the standard pattern.

## 9. Output and Debug

* `Struct.String()` returns `""` (declaration emits nothing).  Add a
  `TreeData()` method returning `fmt.Sprintf(" (%s)", s.Name)` so
  `print-tree-pre` shows it usefully.
* `StructLiteral.String()` / `StructFieldRef.String()` are only used
  for tree dumps; print the source form (e.g.
  `struct MyStruct{Name: "Claude", Value: 42}`,
  `ms.Name`, `ms[1].Name`).  After lowering, neither node survives.

## 10. Tests

The project uses a single text-format file per test category under
`script/test_cases/`.  Add `test_cases/test-struct` modeled on
`test-decl`, exercising:

1. Parse-time errors
   * `list` field rejected
   * struct field rejected (no nested structs)
   * duplicate field name
   * duplicate struct name
   * unknown struct in `struct NAME var;`
   * unknown field in literal
   * mismatched field type in literal
   * `var.Field` when var is array (and vice versa)

2. Lowering correctness
   * singleton declaration without init -> zero-valued list
   * singleton declaration with full init
   * singleton declaration with partial init (missing fields zeroed)
   * singleton read: `llOwnerSay(ms.Name)` -> `llList2String(ms, 0)`
   * singleton write: `ms.Value = 42` -> `llListReplaceList(ms, [42],
     1, 1)`
   * array declaration with array literal init
   * array `+=` of struct literal
   * array read with constant index: `ms[1].Name` -> `llList2String(ms,
     2)` (after constant fold of `2*1 + 0`)
   * array read with variable index: `ms[i].Value` -> `llList2Integer(
     ms, 2*i + 1)`
   * compound assign: `ms.Value += 1` -> the expanded read/replace pair

3. Interaction with existing optimizations
   * Unused struct variable is elided.
   * `$len(ms) / 2` (with `Nfields = 2`) folds to a constant when `ms`
     is a constant array literal.
   * Obfuscation renames the struct backing var like any other list.

4. Keyword spelling
   * Bare `struct` is rejected at parse time without `#pragma $struct`
     (it remains a legal identifier in user code, e.g. a function
     named `struct` continues to compile).
   * With `#pragma $struct`, `struct NAME { ... }` and `$struct NAME
     { ... }` produce identical lowered output.
   * A user script that names a variable or function `struct` still
     compiles when the pragma is NOT enabled — this is the central
     reason for the `$` prefix.

Add a unit test in `script/types_test.go` (or a new
`struct_test.go`) constructing `*Struct`, `*StructLiteral`, and
`*StructFieldRef` directly and asserting that `Clone`, `Walk`,
`Replace`, and `SetParent` behave (the same checks the generator's
`TestGenerated` runs).

## 11. Documentation

Update `script/script.go`'s doc comment (the big package-level block)
and `lslparse/README.md` with a "Structures" section.  Include the two
worked examples from the task description verbatim, plus the
limitations list from section 2.5.

## 12. Build / Regen Steps

0. Confirm you are on the `struct` branch (`git status` /
   `git branch --show-current`).  If not, create or switch to it
   before making any edits (see section 0).  Commit incrementally on
   this branch; do not push directly to `main`.
1. Edit `script/types.go`: add `Struct`, `StructLiteral`,
   `StructFieldRef`; add `StructType`/`IsArray` to `VariableDecl`; add
   `Structs map[string]*Struct` to `Script`.
2. Edit `script/lex.go`: register the `$struct` keyword (and enable
   the `#pragma $struct` alias path as described in section 4).
3. Edit `script/grammar.y`: add token, types, productions described in
   section 5.
4. Edit `script/scope.go`: handle `STRUCT` kind; extend `newLValue` for
   struct decls.
5. Add `script/optimize-expand.go`: new `ExpandStructs` pass; wire into
   `script/optimize.go::Translate` after `ExpandLen` and before
   `BasicChecks`.
6. Add the new `KeyWord` constant `STRUCT` to whichever existing token
   declaration file already enumerates them (so grammar.y emits the
   right value).
7. From `script/`, run `make` to regenerate `grammar.go`,
   `types_all.go`, and `types_generated.go`.
8. From `lslparse/`, run `make install`.
9. From `script/`, run `go test ./...`.
10. Sanity-check by running one of the new test cases through the
    installed `lslparse` binary on a `.lsl` sample (try both with and
    without `#pragma $struct` in the sample, to exercise both
    spellings).
11. When the branch is feature-complete and green, merge or rebase
    onto `main`.  Do not delete the `struct` branch until after the
    merge is confirmed on `main`.

## 13. Risks / Open Questions

* **Variable index in array reads** generates an `llList2X(var, N*i +
  k)` call.  For non-constant `i`, the multiplication runs at script
  evaluation time.  Document this so users understand structs of small
  field counts are cheap, but wide structs in tight loops are not.
* **No struct-typed parameters** in this cut.  Adding them later
  requires either passing the backing list and re-resolving offsets on
  the callee side, or expanding into multiple parameters.  Either is
  feasible; both are out of scope here.
* **Memory layout assumes single-element slots.**  All allowed field
  types occupy one list element, so the offset arithmetic is just `N*i
  + k`.  If we ever allow nested structs, that invariant changes; this
  plan deliberately keeps the field-type whitelist tight.
* **Field initializer order in literals.**  The plan reorders user
  field values to declaration order during lowering.  This is fine for
  pure values but evaluates the user-written expressions in
  declaration order, not source order.  Document this; if it bites,
  switch the lowering to bind each initializer to a temporary in
  source order, then assemble the list.
