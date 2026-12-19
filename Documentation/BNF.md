# Enhanced LSL Grammar (BNF)

This document describes the complete grammar of Enhanced LSL as accepted by
elslc. Enhanced LSL is a strict superset of standard LSL; all valid LSL is
valid input. Extended features use `$`-prefixed keywords, or unprefixed aliases
when the `enhanced` pragma (or a specific `#pragma $keyword`) is active.

Notation used in this document:

    ::=       production definition
    |         alternative
    [ X ]     optional (zero or one occurrence)
    { X }     zero or more occurrences
    ( X | Y ) grouping of alternatives
    UPPER     terminal token
    lower     non-terminal
    'x'       literal character or string

---

## 1. Program Structure

```
program       ::= globals states
                | globals
                | states

globals       ::= global { global }

states        ::= default_state { named_state }
```

A file with no `default` state is treated as a library (globals only).

---

## 2. Types

```
typename      ::= 'integer'
                | 'float'
                | 'string'
                | 'key'
                | 'vector'
                | 'quaternion'
                | 'rotation'       (* alias for quaternion *)
                | 'list'
```

With `#pragma $int` or `#pragma enhanced`, `int` is also accepted as an alias
for `integer`.

---

## 3. Global Declarations

```
global        ::= global_variables
                | struct_decl
                | struct_var_decl
                | global_function
                | '$inline' global_function
                | '$no_inline' global_function
                | init_block
                | alias_decl
                | event_type_decl
                | const_stmt
                | consts_block
                | enum_block
                | nosideeffect_decl
                | hassideeffect_decl
                | reference_decl
                | getprims_stmt
                | magic_comment
```

### 3.1 Variable Declarations

```
global_variables
              ::= typename IDENTIFIER ';'
                | typename IDENTIFIER { ',' IDENTIFIER } ';'
                | typename IDENTIFIER '=' expression ';'
```

Multiple names share one type. The initializer form accepts any expression
whose value the optimizer can fold to a constant (e.g., `float sq2 = llSqrt(2);`
is legal).

### 3.2 Function Declarations

```
global_function
              ::= function_decl block
                | function_decl ';'        (* forward declaration *)
                | getprims_stmt

function_decl ::= IDENTIFIER '(' [ function_params ] ')'
                | '$void' IDENTIFIER '(' [ function_params ] ')'
                | typename IDENTIFIER '(' [ function_params ] ')'

function_params
              ::= function_param { ',' function_param }

function_param
              ::= typename IDENTIFIER
                | '$struct' IDENTIFIER IDENTIFIER
                | '$struct' IDENTIFIER '[' ']' IDENTIFIER
```

A function with no leading typename, or one with `$void`, returns no value.
The `$inline` modifier forces the function to be expanded at every call site
(and emits no definition); `$no_inline` forbids inlining, even under the
`auto-inline` pragma.  Both attach to a function DEFINITION: the grammar admits
them in front of any `global_function`, but in front of the forward-declaration
form or `getprims_stmt` -- neither of which has a body -- they are refused
(`E4069`).  Struct parameters are lowered to `list` in the output;
field access and slice syntax work inside the function body exactly as for
local struct variables.

### 3.3 Init Blocks

```
init_block    ::= '$init' IDENTIFIER block
                | '$init' block
```

Init blocks are injected into the `state_entry` event of the `default` state
at script startup. The optional name controls ordering when multiple init blocks
are present.

### 3.4 Alias Declarations

```
alias_decl    ::= '$alias' IDENTIFIER '=' IDENTIFIER ';'
```

Creates a new name for an existing function. Calls to the new name compile as
calls to the original.

### 3.5 Custom Event Declarations

```
event_type_decl
              ::= '$event' IDENTIFIER '(' ')' ';'
                | '$event' IDENTIFIER '(' function_params ')' ';'
```

Declares a custom event name and its parameter signature. Required before
using a user-defined event in a state body.

### 3.6 Constant Declarations

Single constant (valid at global scope and inside function bodies):

```
const_stmt    ::= '$const' IDENTIFIER '=' constant_expr ';'
                | '$const' IDENTIFIER '?=' constant_expr ';'
```

The `?=` form is a conditional define: the name is defined only if it does not
already exist in scope.

Block of constants (global scope only; uses significant newlines):

```
consts_block  ::= '$const' '(' const_entry { NEWLINE const_entry } ')'

const_entry   ::= IDENTIFIER '=' constant_expr
                | IDENTIFIER '?=' constant_expr
```

### 3.7 Enum Declarations

```
enum_block    ::= '$enum' '(' enum_entries ')'
                | '$enum' '(' IDENTIFIER '=' INTEGER_CONSTANT NEWLINE enum_entries ')'

enum_entries  ::= { IDENTIFIER NEWLINE }
```

Without a start value, enum values begin at 0 and increment by 1. With a start
value, the first name receives that value and subsequent names increment from it.
Only the first entry may carry an explicit value.

### 3.8 Side-Effect Pragmas

```
nosideeffect_decl ::= '$noSideEffect' '(' IDENTIFIER ')' ';'
hassideeffect_decl ::= '$hasSideEffect' '(' IDENTIFIER ')' ';'
```

`$noSideEffect` marks a function as pure; the optimizer may remove calls whose
result is unused. `$hasSideEffect` overrides a built-in purity assumption.

### 3.9 Reference Pragma

```
reference_decl ::= '$reference' '(' IDENTIFIER ')' ';'
```

At global scope, prevents the named function from being elided by the optimizer
even if no reachable call exists.  It keeps the function, not its signature:
under `#pragma unused-params` a parameter the body never reads is still removed
(with W9207), from the declaration and from every call.  To keep one parameter,
`$reference` that parameter inside the body (5.4).

### 3.10 Prim Name Lookup

```
getprims_stmt ::= '$getPrimNames' '(' prim_list ')' ';'

prim_list     ::= prim_entry { ',' prim_entry }

prim_entry    ::= STRING_CONSTANT IDENTIFIER
                | '!' STRING_CONSTANT IDENTIFIER
```

Generates `_getPrimNames()` and integer link-number variables. The function
is called automatically at startup via `$init`. A `!` prefix marks a prim as
required; if not found, a warning is emitted at runtime.

### 3.11 Magic Comments

A line comment beginning with `//@` at column 1 is a magic comment. It is
preserved verbatim in the output. Ordinary `//` and `/* */` comments are
discarded.

```
magic_comment ::= "//@" REST_OF_LINE
```

### 3.12 Struct Declarations

`$struct` declares a compile-time record type.  It is a global-only construct
that emits nothing to the generated LSL; the backing storage is a plain `list`.

```
struct_decl   ::= '$struct' IDENTIFIER '{' struct_fields '}'

struct_fields ::= field_entry { NEWLINE field_entry }

field_entry   ::= IDENTIFIER typename_no_list

typename_no_list
              ::= 'integer' | 'float' | 'string' | 'key'
                | 'vector' | 'quaternion' | 'rotation'
```

Field names must be unique within a struct. `list` is not allowed as a field
type (no nested structs either). The body uses significant newlines, like
`$enum` and `$const(...)` blocks.

### 3.13 Struct Variable Declarations

Struct variables are declared at global scope (via `global_variables`) or
local scope (via `statement`).  Both singleton and array forms are supported.

```
struct_var_decl
              ::= '$struct' IDENTIFIER IDENTIFIER ';'
                | '$struct' IDENTIFIER '[' ']' IDENTIFIER ';'
                | '$struct' IDENTIFIER IDENTIFIER '=' struct_literal ';'
                | '$struct' IDENTIFIER '[' ']' IDENTIFIER '='
                      struct_array_init ';'
                | '$struct' IDENTIFIER IDENTIFIER '=' expression ';'
                | '$struct' IDENTIFIER '[' ']' IDENTIFIER '=' expression ';'
                | '$struct' IDENTIFIER '*' IDENTIFIER ';'
                | '$struct' IDENTIFIER '*' IDENTIFIER '=' expression ';'
```

The first `IDENTIFIER` is the struct type name; the second is the variable
name.  `[]` before the variable name declares an array (zero or more elements).
`*` declares a singleton **pointer**: `$struct T *e;` lowers to `list e = [];`
(empty, instead of the full zero-stride entry) and `e != []` is the existence
test. Field reads/writes lower identically to a non-pointer singleton; writing
a field while `e == []` is undefined behaviour (not diagnosed). `*` and `[]`
cannot be combined.

The `expression` forms allow initialisation from another struct variable
(copy), from an array element extraction (`arr[i]`), or from an array slice
(`arr[i:j]`).  When the source is a struct array, the compiler automatically
scales the indices by the field count:

```
$struct Point e   = points[i];    // list e   = llList2List(points, i*2, i*2+1);
$struct Point []s = points[i:j];  // list s   = llList2List(points, i*2, (j+1)*2-1);
$struct Point q   = p;            // list q   = p;
```

```
struct_literal
              ::= '$struct' IDENTIFIER '{' field_inits '}'
                | '{' field_inits '}'           (* short form: type from context *)

struct_named_literal
              ::= '$struct' IDENTIFIER '{' field_inits '}'

field_inits   ::= (* empty *)
                | field_init { ',' field_init }

field_init    ::= IDENTIFIER ':' expression

struct_array_init
              ::= '{' struct_literal { ',' struct_literal } '}'
```

Field initialisers may appear in any order. Omitted fields receive the zero
value for their type (`""`, `0`, `0.0`, `""` for `key`, `ZERO_VECTOR`,
`ZERO_ROTATION`).

The short form `{ field_inits }` (no `$struct NAME` prefix) is valid only on
the right-hand side of a typed struct variable declaration. Use the named form
`$struct NAME{ ... }` in expression context (e.g., with `+=`).

A supplied field value is coerced to the field's declared type when LSL would
implicitly convert it (`integer` -> `float`, `string` <-> `key`), e.g. a `key`
field initialised from a string literal emits `(key)"..."`. **Exception:**
SL's compiler rejects any typecast inside a *global* `list` initializer, so
this coercion is skipped for a global (or global pointer) singleton/array's
own initializer -- a `key` field initialized this way (or defaulted to its
zero value) is stored as a plain `string` in the global's initial value.
`int`/`float` fields are unaffected (those casts fold to a numeric constant
and never appear as a runtime typecast). Consequences:

- A global struct var/array whose `key` field came from its global literal
  initializer (or zero-default) holds a `string`, not a `key`, until the
  field is reassigned at runtime (`e.ID = someKey;`, `arr += $struct T{...}`
  inside a function, etc.) -- those runtime paths *do* get the `(key)` cast.
- A `key`-typed search/find (e.g. `$find(arr, ID: someKey)`, see section
  3.14) will not match an entry whose `ID` field still holds its
  global-literal value, because `llListFindList`/`llListFindStrided` are
  type-sensitive (`key != string`). It will match entries appended or written
  at runtime.

### 3.14 Struct Array Search ($find)

```
struct_find   ::= '$find' '(' IDENTIFIER ',' IDENTIFIER ':' expression ')'

find_target   ::= IDENTIFIER
                | '$_'                          (* or '_' under #pragma $_ *)

find_stmt     ::= find_target ',' find_target '=' struct_find ';'
```

A target BINDS a name, so it is a plain IDENTIFIER and not the full `lvalue`
of section 8.  The parser reads an `lvalue` there and then refuses anything
else (E3030); `v.x, e = $find(...)` used to drop the `v.x` target silently and
compile a search that assigned nothing.

The first `IDENTIFIER` must name a declared `$struct T []` array variable;
the second names a field of `T`. As an **expression**, `struct_find` yields
the matched entry -- an `N`-element slice (`N` = number of fields in `T`),
or `[]` if no entry's field equals `value`:

```
$struct Person *match = $find(people, ID: who);
if (match != []) {
    llOwnerSay(match.Name);
}
```

The two-target **statement** form binds both the matched element's index
(`-1` if not found) and its entry (`[]` if not found) from a single search:

```
integer idx;
$struct Person *e;
idx, e = $find(people, ID: who);
```

Either `find_target` may be `$_` (or bare `_` under `#pragma $_`, mirroring
`range_target` in section on `$range`) to discard that result; if both are
discarded, the statement (and the search itself, which has no side effect)
is eliminated entirely.

The search value is **always** cast to the field's declared type
(`(fieldType)value`), regardless of the value's apparent static type --
this is required for a `key` field search (`$find(arr, ID: someKey)`) to
match `key`-typed entries rather than comparing `key != string` and silently
finding nothing.

Lowering: the expression form calls a single generated helper function
(`__find_entry__`, shared across all `$find` expressions in the script) built
on `llListFindStrided`; the two-target statement form calls
`llListFindStrided` directly, inline, exactly once.

---

## 4. State Declarations

```
default_state ::= 'default' '{' state_body '}'

named_state   ::= 'state' IDENTIFIER '{' state_body '}'

state_body    ::= event_handler { event_handler }

event_handler ::= IDENTIFIER '(' ')' block
                | IDENTIFIER '(' function_params ')' block
                | '%' IDENTIFIER '(' ')' block
                | '%' IDENTIFIER '(' function_params ')' block
```

The optional `%` prefix marks a handler as elidable: if the body is empty
after optimization, the handler is removed from the output entirely.

A state must contain at least one handler -- Second Life refuses `default { }`
and `state two { }` with a syntax error -- and that applies to what is EMITTED,
not only to what is written: eliding the last handler out of a state is an
error, not an empty state.  Any handler satisfies the rule; it need not be
`state_entry`.

---

## 5. Statements

```
statement     ::= ';'
                | expression ';'
                | declaration ';'
                | struct_var_decl
                | infer_decl ';'
                | block
                | state_switch
                | jump_stmt
                | label_stmt
                | return_stmt
                | ireturn_stmt
                | break_stmt
                | continue_stmt
                | error_stmt
                | reference_stmt
                | if_stmt
                | for_stmt
                | do_stmt
                | while_stmt
                | const_stmt
                | switch_stmt
                | range_stmt
```

### 5.1 Local Variable Declaration

```
declaration   ::= typename IDENTIFIER
                | typename IDENTIFIER { ',' IDENTIFIER }
                | typename IDENTIFIER '=' expression
```

`struct_var_decl` (see section 3.13) is a direct statement alternative because
it already includes its own terminating `;`.

### 5.2 Inferred-Type Declaration

```
infer_decl    ::= IDENTIFIER ':=' expression
```

Declares a new local variable whose type is inferred from the right-hand
expression. The name must not already be in scope.

The IDENTIFIER above is exact: the parser reads the full `lvalue` of section 8
there and then refuses anything that is not a plain undeclared name (E3029).
`v.x := 1.0` has nothing to declare -- there is no variable `v.x` to bring into
being -- and used to crash the compiler; `PI := 1.0` names something that
already exists.  Use `=` to assign to a component, a field, or an existing
variable.

### 5.3 Block

```
block         ::= '{' '}'
                | '{' { statement } '}'
                | '${' '}$'
                | '${' { statement } '}$'
```

A block introduces a new scope.  A block written `${ ... }$` is a sealed block:
the same in every way, but the optimizer leaves its statements as written (see
README, "Blocks the Optimizer Leaves Alone").  It is emitted with ordinary
braces.  A `jump`, `$break` or `$continue` inside it may not target a label
outside it (E4080), and `$inline` may not apply to a function whose body is one
(E0021).

### 5.4 Control Flow

```
state_switch  ::= 'state' IDENTIFIER ';'
                | 'state' 'default' ';'

jump_stmt     ::= 'jump' IDENTIFIER ';'
                | 'goto' IDENTIFIER ';'    (* goto is an alias for jump *)

label_stmt    ::= '@' IDENTIFIER ';'       (* preferred Enhanced LSL form *)
                | IDENTIFIER ':'           (* standard LSL form *)

return_stmt   ::= 'return' ';'
                | 'return' expression ';'

ireturn_stmt  ::= '$return' ';'

break_stmt    ::= '$break' ';'

continue_stmt ::= '$continue' ';'

error_stmt    ::= '$error' '(' STRING_CONSTANT ')' ';'

reference_stmt ::= '$reference' '(' IDENTIFIER ')' ';'
```

`$return` is an inline return: it jumps to the end of the nearest enclosing
inlined function body. `$break` and `$continue` apply to the immediately
enclosing LOOP -- `for`, `do` or `while` -- and never to a switch: a `$switch`
does not fall through, so a `$break` written at the end of a case would be
redundant with the end of the case, while capturing it would leave no way to
leave the enclosing loop from inside a switch (eLSL has no labelled break). A
`$break` with no enclosing loop is an error (`E4040`), as is a `$continue`
(`E4007`), whether or not there is a switch around it -- and a `$break` in a
`$case` is diagnosed either way: `E4040` names the switch and the remedy when
there is no loop, `W9208` says which construct is left when there is (5.7).
Unlike `$return`, that
binding is LEXICAL and is resolved BEFORE inlining, so the loop must be in the
same function or event body as the `$break`: a `$break` (or `$continue`) in an
`$inline` function body needs a loop of its own inside that body, and is `E4040`
(`E4007`) even when every call site is inside a loop. `$reference` at statement
scope marks a local identifier as referenced, preventing elision.

### 5.5 If Statement

```
if_stmt       ::= 'if' expression block [ 'else' statement ]
                | 'if' '(' expression ')' statement [ 'else' statement ]
                | 'if' '$(' expression ')' statement [ 'else' statement ]
```

The first form uses a block directly without parentheses around the condition
(an Enhanced LSL convenience). The `$(` form (L2R marker) requests that the
condition be evaluated strictly left-to-right.

### 5.6 For, Do, While

```
for_stmt      ::= 'for' '(' expr_list ';' expression ';' expr_list ')' statement
                | 'for' '(' ')' statement
                | 'for' '(' expression ')' statement

do_stmt       ::= 'do' statement 'while' '(' expression ')' ';'

while_stmt    ::= 'while' '(' expression ')' statement
```

`for()` is an infinite loop. `for(expr)` is a while-style loop with no init
or post expression.

### 5.7 Switch Statement

```
switch_stmt   ::= switch_kw [ '(' expression ')' ] '{' switch_cases '}'

switch_kw     ::= '$switch'
                | '$returnSwitch'
                | '$ifSwitch'

switch_cases  ::= { switch_case }

switch_case   ::= '$case' expr_list ':' { statement }
                | ( 'default' | '$default' ) ':' { statement }
```

`$switch` compiles to an if/else if chain so only the first matching case
executes. Supports `default` as a final fallback.

`$ifSwitch` compiles to a series of independent `if` statements, so multiple
cases can match and all matching bodies execute. Does not support `default`
(there is no "none matched" condition when cases are independent).

`$returnSwitch` also compiles to independent `if` statements, but inserts an
implicit `return` at the end of each case body. Supports `default` as a
fallback return case.

Without an expression, `switch { ... }` is equivalent to `switch (TRUE) { ... }`.

None of the three captures `$break`. There is no fallthrough in any of them, so
a case ends by itself and a `$break` written at the end of one says nothing;
what a `$break` inside a case DOES say is "leave the enclosing loop", exactly as
it would outside the switch (5.4). With no enclosing loop it is `E4040`, whose
text names the switch keyword and the remedy (delete it); with one it compiles
and warns (`W9208`) that the loop, not the switch, is what it leaves --
suppressed like any warning by `#pragma no-warn`, which is how "I meant to leave
the loop" is written. A `$break` inside a loop NESTED in a case belongs to that
loop and does neither.

### 5.8 Range-For Statement

```
range_stmt    ::= 'for' IDENTIFIER '=' range_expr
                | 'for' range_target ',' range_target '=' range_expr

range_target  ::= IDENTIFIER
                | '$_'                          (* or '_' under #pragma $_ *)

range_expr    ::= '$range'  '(' expression ')' block
                | '$range'  '(' expression ',' expression ')' block
                | '$range'  '(' expression ',' expression ',' expression ')' block
                | '$egnar'  '(' expression ')' block
                | '$egnar'  '(' expression ',' expression ')' block
```

Iterates over a list. `$range` iterates forward; `$egnar` iterates in reverse.

Arguments:

    $range(list)                   -- iterate every element
    $range(list, stride)           -- iterate with stride
    $range(list, stride, index)    -- iterate with stride; bind index variable

In `for i, v = $range(...)`, the first target receives the current element
index and the second receives the element value. `$egnar` does not support the
three-argument form.

A target BINDS a name, so it is a plain IDENTIFIER and not the full `lvalue`
of section 8.  The parser reads an `lvalue` there and then refuses anything
else (E3030): `for v.x = $range(L)` crashed the compiler, and the two-target
form dropped such a target silently.  Write the loop over a plain variable and
copy from it in the body.  `$_` is accepted only in the two-target form, where
there is another binding left to make.

The `stride` and `index` arguments describe a flat list. A `$struct` array
already carries its record width, so its loop index is a struct index and the
value target is a whole struct; iterate one only as `$range(array)` /
`$egnar(array)`. Passing an explicit `stride` or `index` to a struct-array range
is a compile error (a stride would silently skip whole structs).

---

## 6. Expressions

```
expression    ::= unary_expr
                | struct_named_literal
                | linkset_data_expr
                | IDENTIFIER slice '=' expression
                | lvalue assign_op expression
                | expression binary_op expression
```

`struct_named_literal` (the `$struct NAME{...}` form, see section 3.13) is
valid wherever an expression is expected. It is commonly used on the right-hand
side of a list `+=` to append a struct to an array variable.

### 6.1 Assignment Operators (right-associative)

```
assign_op     ::= '='
                | '+=' | '-=' | '*=' | '/=' | '%='
                | '|=' | '&=' | '^='
                | '<<=' | '>>='
```

`|=`, `&=`, `^=`, `<<=`, `>>=` are desugared to `lvalue = lvalue OP expr`.

### 6.2 Binary Operators

Listed from lowest to highest precedence (all left-associative):

```
binary_op     ::= '||'              (* boolean or  *)
                | '&&'              (* boolean and *)
                | '|'               (* bitwise or  *)
                | '^'               (* bitwise xor *)
                | '&'               (* bitwise and *)
                | '==' | '!='
                | '<' | '<=' | '>' | '>='
                | '<<' | '>>'
                | '+' | '-'
                | '*' | '/' | '%'
```

### 6.3 Unary Expressions

```
unary_expr    ::= '-' expression
                | '!' expression
                | '~' expression
                | '#' expression           (* sugar for 1 << expression *)
                | '++' lvalue
                | '--' lvalue
                | typecast_expr
                | postfix_expr
                | '(' expression ')'
                | '(' expression ')' slice
```

`# expr` is shorthand for `1 << expr`, useful for building bitmasks.

### 6.4 Typecast Expressions

```
typecast_expr ::= '(' typename ')' lvalue
                | '(' typename ')' constant
                | '(' typename ')' postfix_expr
                | '(' typename ')' '-' FP_CONSTANT
                | '(' typename ')' '-' INTEGER_CONSTANT
                | '(' typename ')' '(' expression ')'
                | typename '(' expression ')'         (* function-call style *)
```

The two `'-'` productions mirror SL's own grammar: a cast binds tighter than a
unary minus, so `(float)-1.5` has to be a rule rather than a cast applied to a
negation.  They are not decoration -- elslc EMITS that form.  A negative float
in a function body is printed `((float)-1.5)`, one Mono byte cheaper than the
bare `-1.5`, and a negative infinity is printed `((float)-1e3000)` for the same
reason and to keep a leading `-` from pasting onto a preceding operator (C71).

### 6.5 Postfix Expressions

```
postfix_expr  ::= vector_lit
                | quaternion_lit
                | list_lit
                | lvalue
                | lvalue '++'
                | lvalue '--'
                | '$len' '(' expression ')'
                | IDENTIFIER '(' [ expr_list ] ')'
                | IDENTIFIER '(' [ expr_list ] ')' slice
                | IDENTIFIER slice
                | constant
```

`$len(expr)` returns the length of a list or string.  Applied to a struct
array it returns the number of struct *elements* -- the underlying list length
divided by the struct's field count -- not the raw list length.

### 6.6 LValues

```
lvalue        ::= IDENTIFIER
                | IDENTIFIER '.' component
                | IDENTIFIER '.' IDENTIFIER           (* struct singleton field *)
                | IDENTIFIER '[' expression ']' '.' IDENTIFIER  (* struct array field *)
                | IDENTIFIER '.' IDENTIFIER '.' component
                | IDENTIFIER '[' expression ']' '.' IDENTIFIER '.' component

component     ::= 'x' | 'y' | 'z' | 's'
```

`.x`, `.y`, `.z` are valid for vector and quaternion values. `.s` is valid for
quaternion only.

`IDENTIFIER '.' IDENTIFIER` is a struct field access when the left-hand
identifier resolves to a singleton struct variable. `IDENTIFIER '[' expr ']' '.'
IDENTIFIER` accesses field `IDENTIFIER` of element `expr` in a struct array
variable. Both forms may appear as lvalues (read or write).

The two three-part forms take a component of a vector or rotation struct field.
They build the same AST shape and are lowered the same way -- through a
synthesized local, because the field read lowers to `llList2Vector(...)` and LSL
will not take a component of a call.  The singleton form is ambiguous with a
stencil instance member (`A.B` may be one flat identifier), so it is parsed as
the member reading and re-read after parsing; the array form is not ambiguous
and is built directly.  A few positions cannot hold the local and are refused --
see the struct section of `README.md`.

### 6.7 Expression List

```
expr_list     ::= expression { ',' expression }
```

### 6.8 Slice Expressions

```
slice         ::= '[' expression ']'
                | '[' expression ':' expression ']'
                | '[' expression ':' ']'
                | '[' ':' expression ']'
```

Slices select elements from a list or characters from a string by index.
`[n]` selects element n. `[a:b]` selects from a to b inclusive. `[a:]`
selects from a to the end (index -1). `[:b]` selects from 0 to b.

Slices can be applied to: identifiers, function call results, parenthesized
expressions, and string constants.

### 6.9 Linkset Data Expressions

Enhanced shorthand for `llLinksetData*` built-in functions:

```
linkset_data_expr
              ::= '$cap'  '(' '$data' ')'
                | '$len'  '(' '$data' ')'
                | '$keys' '(' '$data' ')'
                | '$keys' '(' '$data' ',' expression ')'
                | '$keys' '(' '$data' ',' expression ',' expression ')'
                | '$find' '(' '$data' ',' expression ')'
                | '$find' '(' '$data' ',' expression ',' expression ')'
                | '$find' '(' '$data' ',' expression ',' expression ',' expression ')'
                | '$data' '[' expression ']'
                | '$data' '[' expression ',' expression ']'
                | '$data' '[' expression ']' '=' expression
                | '$data' '[' expression ',' expression ']' '=' expression
                | '$delete' '(' '$data' ')'
                | '$delete' '(' '$data' ',' expression ')'
                | '$delete' '(' '$data' ',' expression ',' expression ')'
                | '$deleteFound' '(' '$data' ',' expression ')'
                | '$deleteFound' '(' '$data' ',' expression ',' expression ')'
```

Mapping to LSL built-ins:

    $cap($data)               -> llLinksetDataAvailable()
    $len($data)               -> llLinksetDataCountKeys()
    $keys($data)              -> llLinksetDataListKeys(0, 65536)
    $keys($data, s)           -> llLinksetDataListKeys(s, 65536)
    $keys($data, s, e)        -> llLinksetDataListKeys(s, e)
    $find($data, p)           -> llLinksetDataFindKeys(p, 0, 65536)
    $find($data, p, s)        -> llLinksetDataFindKeys(p, s, 65536)
    $find($data, p, s, e)     -> llLinksetDataFindKeys(p, s, e)
    $data[k]                  -> llLinksetDataRead(k)
    $data[k, pw]              -> llLinksetDataReadProtected(k, pw)
    $data[k] = v              -> llLinksetDataWrite(k, v)
    $data[k, pw] = v          -> llLinksetDataWriteProtected(k, v, pw)
    $delete($data)            -> llLinksetDataReset()
    $delete($data, k)         -> llLinksetDataDelete(k)
    $delete($data, k, pw)     -> llLinksetDataDeleteProtected(k, pw)
    $deleteFound($data, p)     -> llLinksetDataDeleteFound(p, "")
    $deleteFound($data, p, pw) -> llLinksetDataDeleteFound(p, pw)

---

## 7. Literals and Constants

### 7.1 Integer Constants

```
integer_constant
              ::= DECIMAL_LIT
                | HEX_LIT
                | OCTAL_LIT
                | BINARY_LIT
                | CHAR_LIT
                | '__LINE__'

DECIMAL_LIT   ::= DIGIT { DIGIT | '_' }
HEX_LIT       ::= ( '0x' | '0X' ) HEX_DIGIT { HEX_DIGIT | '_' }
OCTAL_LIT     ::= ( '0o' | '0O' ) OCT_DIGIT { OCT_DIGIT | '_' }
BINARY_LIT    ::= ( '0b' | '0B' ) BIN_DIGIT { BIN_DIGIT | '_' }
CHAR_LIT      ::= "'" UNICODE_CHAR "'"

DIGIT         ::= [0-9]
HEX_DIGIT     ::= [0-9A-Fa-f]
OCT_DIGIT     ::= [0-7]
BIN_DIGIT     ::= [01]
```

Underscores may appear inside numeric literals as visual separators
(`1_000_000`, `0xFF_FF`). `__LINE__` expands to the current source line
number as an integer. `CHAR_LIT` yields the Unicode code point of the
enclosed character.

### 7.2 Float Constants

```
float_constant
              ::= DECIMAL_LIT '.' { DIGIT } [ EXPONENT ]
                | DECIMAL_LIT EXPONENT
                | '.' DIGIT { DIGIT } [ EXPONENT ]
                | '$Inf'
                | '$NaN'

EXPONENT      ::= ( 'e' | 'E' ) [ '+' | '-' ] DECIMAL_LIT
```

`$Inf` and `$NaN` are eLSL spellings for the two float values standard LSL can
hold but cannot write down.  Both are accepted anywhere a float literal is,
including a global initializer, and both are refused in standard mode like every
other `$` keyword.  `-$Inf` is negative infinity and is folded at compile time.

They are not literals in the emitted LSL, which has no spelling for either:

  - `$Inf` becomes `1e3000`, the overflowing decimal literal SL saturates to
    infinity -- in a global initializer, where SL's grammar admits a literal but
    not a cast, and in a function body, where a cast is legal but is a runtime
    conversion where the literal is a constant.  This is the spelling
    `FloatConstant` uses for an infinity arriving any other way.  `-$Inf` is
    `-1e3000` in a global initializer and `((float)-1e3000)` in a body -- see
    the `'(' typename ')' '-' FP_CONSTANT` production in 6.4.

  - `$NaN` becomes a read of a global elslc declares, `__NaN`, assigned
    `(float)"nan"` at the top of `default`'s `state_entry` -- so there is no NaN
    at compile time at all.  The declaration exists only in a script that
    mentions `$NaN`, and is elided with its assignment when every use is.  In
    such a script the name `__NaN` may not be declared or assigned by the
    script itself; elsewhere it is an ordinary identifier.

`#pragma enhanced` does not give either an unprefixed form: `Inf` and `NaN`
stay available as ordinary identifiers.

### 7.3 String Constants

```
string_constant
              ::= '"' { string_char } '"'
                | '`' { raw_char } '`'
                | '__PATH__'
                | '__DATE__'
```

Standard strings (`"..."`) support the escape sequences `\\`, `\"`, `\n`,
`\t`. Literal tab and newline characters inside the string are automatically
converted to `\t` and `\n`. Raw strings (`` `...` ``) treat backslashes
literally; `\`, `"`, tab, and newline are auto-escaped in the output.

`__PATH__` expands to the source file path. `__DATE__` expands to the
compilation timestamp in the form `YYYY:MM:DD-HH:MM:SS`.

### 7.4 Character-Code Constant

```
'$char' '(' INTEGER_CONSTANT ')'
```

Produces a one-character string from a Unicode code point. The argument must
be a compile-time integer constant.

### 7.5 Formatted Strings

```
formatted_string
              ::= '%"' { fmtchar | '%{' expression '}' } '"'
                | '%`' { raw_fmtchar | '%{' expression '}' } '`'
```

`%{expr}` interpolation slots are desugared at the lexer level to
`(string)(expr)` and concatenated with adjacent string fragments. The
backtick variant applies raw-string escaping rules to the surrounding
literal text.

### 7.6 Vector and Quaternion Literals

```
vector_lit      ::= '<' expression ',' expression ',' expression '>'

quaternion_lit  ::= '<' expression ',' expression ',' expression ',' expression '>'
```

### 7.7 List Literals

```
list_lit        ::= '[' [ expr_list [ ',' ] ] ']'
```

Lists may not contain lists.  A trailing comma before the `]` (`[1, 2,]`) is
accepted and dropped; it is an eLSL extension -- Second Life refuses it as a
syntax error -- so standard mode rejects it.

---

## 8. Operator Precedence

From lowest to highest precedence:

```
Level  Operators                                        Associativity
-----  -----------------------------------------------  -------------
 1     = += -= *= /= %= |= &= ^= <<= >>=               right
 2     && ||                                            left
 3     |                                                left
 4     ^                                                left
 5     &                                                left
 6     == !=                                            left
 7     < <= > >=                                        left
 8     << >>                                            left
 9     + -                                              left
10     * / %                                            left
11     # ! ~ ++ --    (prefix)                          right
```

`# expr` is sugar for `1 << expr`.

---

## 9. Lexical Elements

### 9.1 Identifiers

```
IDENTIFIER    ::= ID_START { ID_CONT }

ID_START      ::= [A-Za-z_]
ID_CONT       ::= [A-Za-z0-9_]
```

Identifiers starting with `$` are reserved for built-in Enhanced LSL keywords
and may not be used as user-defined names.

### 9.2 Keywords

Standard LSL keywords (always reserved):

    default   do       else    float    for       if
    integer   jump     goto    key      list      print
    quaternion  return  rotation  state  string  vector  while

Enhanced LSL keywords (the `$` prefix is always valid; the unprefixed form
requires `#pragma enhanced` or a specific `#pragma $keyword`):

    $alias     $break     $cap       $case      $char
    $const     $data      $default   $delete    $egnar
    $enum      $error     $event     $find      $getPrimNames
    $hasSideEffect   $ifSwitch   $init    $inline    $int
    $keys      $len       $no_inline   $noSideEffect   $range
    $reference
    $return    $returnSwitch   $struct   $switch   $void

Enhanced LSL float constants (`$` prefix only; there is no unprefixed form and
`#pragma enhanced` does not create one -- see 7.2):

    $Inf       $NaN

Compile-time expansion identifiers:

    __LINE__   __PATH__   __DATE__

### 9.3 L2R Marker

The two-character sequence `$(` is recognized as the L2R (left-to-right)
token. It opens an `if` condition that requests left-to-right evaluation
order. The matching `)` closes it (no separate token class).

### 9.3a Sealed-Block Markers

`${` is one token (SEALED_OPEN), recognized like `$(`.  `}$` is one token
(SEALED_CLOSE) only when the innermost open brace is a `${`: the lexer keeps a
stack of open braces for exactly this.  After a `}` that closes an ordinary
`{`, a following `$` is not consumed, so `}$switch`, `}$const` and `}${` lex as
`}` and then the `$` token.  A `}` closing a `${` that is not followed by `$` is
an error, as is a `}$` with no `${` open (both E9002).  The `}` that ends a
`%"...%{expr}..."` interpolation never forms `}$`.

### 9.4 Operators and Punctuation

Single-character:

    + - * / % = < > & | ^ ~ ! # @ ? ; , . : [ ] { } ( )

Multi-character:

    ++  --  ==  !=  <=  >=  <<  >>  &&  ||
    +=  -=  *=  /=  %=  |=  &=  ^=  <<=  >>=  :=

The `:=` operator (VAR_ASSIGN) is used in the inferred-type local declaration
form `IDENTIFIER := expression`.

### 9.5 Comments

    // ...       line comment; discarded
    /* ... */    block comment; discarded
    //@ ...      magic comment at column 1; preserved in output

---

## 10. Preprocessor Directives

Preprocessor lines begin with `#` at column 1.

```
directive     ::= '#pragma'   pragma_name { pragma_name }
                | '#define'   IDENTIFIER  rest_of_line
                | '#undef'    IDENTIFIER
                | '#ifdef'    IDENTIFIER
                | '#ifndef'   IDENTIFIER
                | '#else'
                | '#endif'
                | '#include'  '"' path '"'
                | '#import'   '"' path '"'
                | '#line'     DECIMAL_LIT
                | '#path'     '"' name '"'
                | '#error'    rest_of_line
                | '#repeat'   DECIMAL_LIT
                | '#endrepeat'
```

**`#pragma NAME`** - enables a named behavior flag. Multiple names on one
line are each applied. A `-NAME` prefix disables a previously set pragma.

**`#define NAME VALUE`** - defines a text macro. Keywords may not be
shadowed. Macros cannot be redefined.

**`#undef NAME`** - removes a macro definition.

**`#ifdef / #ifndef / #else / #endif`** - conditional compilation based on
whether NAME is defined.

**`#include "path"`** - includes the file verbatim at the current position.

**`#import "path"`** - includes an elslc library file. The preprocessor
defines `IMPORTED` while the file is being processed and undefines it after.

**`#line NUMBER`** - overrides the line number used in error messages.

**`#path "name"`** - overrides the file path used in error messages.

**`#error MESSAGE`** - emits a compile error (only when not in a skipped
`#ifdef` block).


**`#repeat N ... #endrepeat`** - repeats the enclosed token stream N times.
N must be a positive decimal integer.

---

## 11. Pragmas

Applied via `#pragma NAME` or a command-line `-pragma NAME` flag.

| Pragma             | Effect                                                        |
|--------------------|---------------------------------------------------------------|
| `enhanced`         | Enable $ keywords without the $ prefix                        |
| `auto-inline`      | Automatically inline single-call-site functions               |
| `bounds-check`     | Check struct-array indexes at run time and report bad ones (debugging; off by default) |
| `elide-assignments`| Remove assignments whose value is never subsequently read     |
| `hoist`            | Hoist loop-invariant expressions out of loops                 |
| `no-elide`         | Disable dead-variable elision (unreachable code still goes)    |
| `no-optimize`      | Disable the optimizer entirely                                |
| `no-warn`          | Suppress compiler warnings about the code up to `-no-warn` (positional) |
| `shrink-names`      | Shorten identifier names to reduce script byte count          |
| `unused-params`     | Remove unread function parameters, and warn (W9207) for each  |
| `verify-output`     | Re-check the generated code with the front end (off by default; forced on by `pretty-print`) |
| `verify-tree`       | Check the AST invariant after every pass, not only at the coarse points (off by default) |
| `print-call-tree`  | Print the function call tree after optimization               |
| `print-tree-pre`   | Print the AST before optimization                             |
| `print-tree-post`  | Print the AST after optimization                              |
| `show-elides`      | Print elided functions/expressions after optimization         |
| `show-refs`        | Print variable reference counts after optimization            |
| `show-debug`       | Enable verbose debug output during compilation                |
| `show-source`      | Include source locations in output                            |
| `$keyword`         | Enable one $ keyword without its $ prefix                     |
| `-$keyword`        | Disable a previously enabled $ keyword alias                  |
