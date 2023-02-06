# lslparse - A Second Life LSL Optimizing Transpiler

The `lslprogram` compiles extended LSL into standard LSL.  The original extended LSL is provided as a comment in the produced LSL.

# Types
<details><summary>Show</summary>

Type | Zero Value | Description
--- | --- | ---
`string` | `""` | unicode string
`key` | | `""` | similar to string, typically a UUID
`int, integer` | `0` | 32 bit signed integer
`float` | `0.0` | 32 bit floating point
`vector` | `<0, 0, 0>` | \<X, Y, Z>; elements are floats
`quaternion, rotation` | `<0, 0, 0, 1>` | \<X, Y, Z, S>; elements are floats
`list` | `[]` | Array of elements.  Each element can be of any type other than list.
`map` | `[]` | Key value pair built on top of lists

In boolean operations, the zero value is false.  All other values are true.
</details>
 
# Identifiers
<details><summary>Show</summary>
 
Identifiers are used for variable names, function names, and keywords.  An identifier begins with an ascii upper or lower case letter, or an underscore (`_`).  The remaining characters can be any of the aforementioned characters as well as the decimal digits.  This can be described by the following regular expression:
```
[\_A-Za-z][\_A-Za-z0-9]*
```
In addition to these standard identifiers, there are enhanced LSL specific keywords that begin with `$`.


## Keywords

The following identifiers are standard LSL keywords:

* `default`
* `do`
* `else`
* `event`
* `float`
* `for`
* `if`
* `integer`
* `jump`
* `key`
* `list`
* `print`
* `quaternion`
* `return`
* `rotation`
* `state`
* `string`
* `vector`

In addition to standard keywords there are additional extended keywords. These keywords start with a `$` but an alias from the name sans-`$` can be added using a `#pragma` directive

* `$alias`
* `$break`
* `$cap`
* `$case`
* `$const`
* `$data`
* `$delete`
* `$enum`
* `$error`
* `$event`
* `$find`
* `$getPrimNames`
* `$ifSwitch`
* `$init`
* `$inline`
* `$int`
* `$keys`
* `$len`
* `$map`
* `$returnSwitch`
* `$switch`
* `$void`

</details>

## Predefined Identifiers
<details><summary>Show</summary>

Identifier | Value
--- | ---
`FALSE` | `0`
`TRUE` | `1`
\_\_LINE__ | integer constant of the current line number
\_\_PATH__ | string constant of the current file's path name
\_\_DATE__ | string of the date processed formatted as `YYY:MM:DD-HH:MM:SS` in the current timezone using 24 hour notation.

</details>
 
# BNF
<details><summary>Show</summary>

Statements are similar to the C programming language.  They may be assignments, function calls, flow control, or expressions.  A `statement` is

* `program`
  * `globals default { eventList } stateList`

* `stateList`
  * `/*empty*/`
  * `state identifier { eventList }`
  * `state identifier { eventList } stateList`

* `globals`
  * `/*empty*/`
  * `global`
  * `global globals`
 
* `global`
  * `type lvalueList;`
  * `type lvalue = constantExpr;`
  * `const lvalue = constantExpr;`
  * `const ( \n constList \n )`
  * `enum ( \n enumList \n )`
  * `function`

* `function`
  * `identifier ( typeList ) block`
  * `type identifier ( typeList ) block`
 
* `block`
  * `{ }`
  * `{ statementList }`
* `statementList`
  * `statement`
  * `statement statementList`
* `constList`
  * `lvalue = constantExpr`
  * `lvalue = constantExpr \n constList`

* `enumList`
  * `lvalue = constantExpr`
  * `lvalue = constantExpr \n lvalueList`
  * `lvalue = constantExpr \n enumList`
  * `lvalue = constantExpr \n lvalueList \n enumList`

* `lvalueList`
  * `lvalue`
  * `lvalue lvalueList`

* `statement`
  * `expr;`
  * `type lvalueList;`
  * `type lvalue = expr;`
  * `block`
  * `if (expr) statement;`
  * `if (expr) statement else statement;`
  * `while (expr) statement;`
  * `do statement while(expr);`
  * `@ label;`
  * `jump label;`
  * `break;`
  * `const lvalue = constant;`
  * `state identifier;`
  * `return;`
  * `return expr;`
  * `for (exprList; expr; exprList) statement;`
  * `for (expr) statement;`
  * `for () statement;`
  * `switch { caseList }`
  * `switch (expr) { caseList }`
  * `builtin`

* `builtin`
  * `$len ( expr )`
  * `$len ( $data )`
  * `$cap ( $data )`
  * `$delete ( $data )`
  * `$delete ( $data, expr )`
  * `$delete ( $data, expr, expr )`
  * `$find ( $data, stringExpr )`
  * `$find ( $data, stringExpr, intExpr )`
  * `$find ( $data, stringExpr, intExpr, intExpr )`
  * `$keys ( $data )`
  * `$keys ( $data, intExpr )`
  * `$keys ( $data, intExpr, intExpr )`

* `type`
  * `string`
  * `key`
  * `int`
  * `integer`
  * `float`
  * `vector`
  * `rotation`
  * `quaternion`
  * `list`
  * `$map`

* `lvalueList`
  * `lvalue`
  * `lvalue lvalueList`
* `exprList`
  * `/*empty*/`
  * `expr`
  * `expr exprList`
* `statementList`
  * `/*empty*/`
  * `statement`
  * `statement statementList`
* `caseList`
  * `caseStatement`
  * `caseStatement caseList`
* `caseStatement`
  * `case exprList:`
  * `case exprList: statement`
  * `default: statement`

* `expr`
  * `lvalue`
  * `type(expr)`
  * `(type)expr`
  * `constant`
  * `(expr)`
  * `unop expr`
  * `expr unop`
  * `expr binop expr`
  * `<expr, expr, expr>`
  * `<expr, expr, expr, expr>`
  * `[]`
  * `[ expr ]`
  * `[ expr, ... ]`
  * `lvalue[stringExpr]`
  * `function()`
  * `function(exprList)`
  * `stringExpr[intExpr]`
  * `stringExpr[intExpr:intExpr]`
  * `stringExpr[:intExpr]`
  * `stringExpr[intExpr:]`
  * `listExpr[intExpr]`
  * `listExpr[intExpr:intExpr]`
  * `listExpr[:intExpr]`
  * `listExpr[intExpr:]`
  * `$data [ stringExpr ]`
  * `$data [ stringExpr, stringExpr ]`
  * `$data [ stringExpr ] = stringExpr`
  * `$data [ stringExpr, stringExpr ] = stringExpr`

* `intExpr`
  * an expression evaluating to an integer
* `number`
  *  an expression that evaluates to a float or integer
* `lvalue`
  * variable identifier
  * `$data [ expr ]`
  * `$data [ expr, expr ]`
* `stringExpr`
  * an expression evaluating to a string

</details>

## Link Set Data
<details><summary>Show</summary>
Extended LSL has native suppport for Link Set Data.

Expression | Translation
---|---
`$data[k, p] = expr` | `llLinksetDataWriteProtected(k, expr, p)`
`$data[k, p]` | `llLinksetDataReadProtected(s, p)`
`$data[k] = expr` | `llLinksetDataWrite(k, expr)`
`$data[k]` | `llLinksetDataRead(k)`
`$delete($data, k)` | `llLinksetDataDelete(k)`
`$delete($data, k, p)` | `llLinksetDataDeleteProtected(k, p)`
`$find($data, pat)` | `llLinksetDataFindKeys(pat, 0, 65536)`
`$find($data, pat, s)` | `llLinksetDataFindKeys(pat, s, 65536)`
`$find($data, pat, s, c)` | `llLinksetDataFindKeys(pat, s, c)`
`$keys($data)` | `llLinksetDataListKeys(0, 65536)`
`$keys($data, s)` | `llLinksetDataListKeys(s, 65536)`
`$keys($data, s, c)` | `llLinksetDataListKeys(s, c)`
`$cap($data)` | `llLinksetDataAvailable()`
`$len($data)` | `llLinksetDataCountKeys()`


</details>

## slices
<details><summary>Show</summary>
Slices in Extended LSL are inspired by slices in the Go programming language.  A slice is considered an lvalue so the following is legitimate:

```
string str = "abcdef";
str[2:3] = "CCC";
// str is now "abCCCef";
```

Operation | Example | Translation 
--- | --- | ---
`stringExpr[intExpr]` | `str[i]` | `llGetSubString(s, i, i)`
`stringExpr[intExpr:intExpr]` | `str[i:j]` | `llGetSubString(s, i, j)`
`stringExpr[:intExpr]` | `str[:j]` | `llGetSubString(s, 0, j)`
`stringExpr[intExpr:]` | `str[i:]` | `llGetSubString(s, i, -1)`
`listExpr[intExpr]` | `array[i]` | `llList2String(s, i)`
 | `Type(array[i])` | `llList2Type(s, i)`
`listExpr[intExpr:intExpr]` | `array[i:j]` | `llList2List(s, i, j)`
`listExpr[:intExpr]` | `array[:j]` | `llList2List(s, 0, j)`
`listExpr[intExpr:]` | `array[i:]` | `llList2List(s, i, -1)`
</details>

 
# Operators
<details><summary>Show</summary>
All operators under the same subheading are of the same precedence.  The subheads are in order of precedence from high to low.


## right

Operator | Meaning
--- | ---
`# int`  | evaluates to `1 << int`
`! expr` | boolean negation
`~ int` | bitwise negation
`++lvalue` | pre-op increment
`lvalue++` | post-op increment
`--lvalue` | pre-op decrement
`lvalue--` | post-op decrement
`?lvalue[stringExpr]` | existence check of map element

## left

Operator | Meaning
--- | ---
`number * number` | multiplication
`number / number` | division
`number % number` | modulus

## left

Operator | Meaning
--- | ---
`expr + expr` | addition
`number - number` | subraction

## left

Operator | Meaning
--- | ---
`int << int`| left shift
`int >> int`| right shift

## left

Operator | Meaning
--- | ---
`number < number`| less than
`number <= number`| less than or equal
`number > number`| greater than
`number >= number`| greater than or equal

## left

Operator | Meaning
--- | ---
`expr == expr`| equality
`expr != expr`| inequality

## left

Operator | Meaning
--- | ---
`int & int`| bitwise and

## left

Operator | Meaning
--- | ---
`int ^ int`| bitwise exclusive or

## left

Operator | Meaning
--- | ---
`int \| int`| bitwise or


## left

Operator | Meaning
--- | ---
`expr && expr`| boolean and
`expr \|\| expr`| boolean or


## assignment operators (right)

Operator | Meaning
--- | ---
`lvalue = expr`| assignment
`lvalue += expr` | addition and assignment
`lvalue -= number` |  subtraction and assignment
`lvalue *= number` | multiplication and assignment
`lvalue /= number` |  division and assignment
`lvalue %= int` |  modulus and assignment
`lvalue &= int` |  bitwise and and assignment
`lvalue ^= int` |  bitwise xor and assignment
`lvalue \|= int` |  bitwise or and assignment
`lvalue <<= int` |  shift lvalue right by int and assignment
`lvalue >>= int` |  shift lvalue left by int and assignment
`lvalue := expr` | short hand for `any lvalue = expr`
`const lvalue ?= constant` | assign constant lvalue to constant if not already assigned
</details>
 
# Pre-Processor Statements
<details><summary>Show</summary>
Extended LSL has a number of pre-processor inspired by the C language pre-processor.  Pre-processor statements begin with a `#` in column 0.

### #pragma directive ...

The pragma directive is used to alter the operation of `lslparse`.  The various directives are

#### relabel
Replace all identifiers with generated identifiers in the output.

#### obsfucate
Replace all identifiers with generated identifiers in the output.  Remove any unneeded white space, including newlines and indents.

#### show-elides
Add a comment to the output that lists all statements and expressions that were elided during optimization.

#### show-source
Add a comment with source file and line of each statement produced.

#### no-elide
Do not elide and variables, expressions, statements, or functions

#### no-map
Do not include the builtin functions for maps.

#### show-refs
Produce a cross reference tree in the comments of the output.

#### print-tree-pre
Dump the abstract syntax tree prior to optimization.

#### print-tree-post
Dump the abstract syntax tree after to optimization.

#### print-call-tree
Dump a call tree as a comment in the output.

#### elide-assignments
Elide any unused assignments.

#### show-debug
Output lexer debugging information.

#### enhanced
Same as

```
##pragma $alias $break $case $const $enum $init $inline $int $len $map $switch
```

#### $identifier
Make `identifier` an alias for `$identifier`.

#### -$identifier
Remove the alias of `identifier` for `$identifier`

### #path "PATH"
Set the value of __FILE__ to be PATH.

### #line NUMBER
Set the current line number to NUMBER.

### #include "PATH"
Include the file specified by PATH as if it were input.

### #import "PATH"
Similar to `#include` but decodes the original extended LSL from the file referenced by PATH.  Use `#import` when including a file that has already been processed by `lslparse`.

### #preserve IDENTIFIER
Do not replace IDENTIFIER when `#replace` or `#obsfucate` have been used.

### #define IDENTIFIER [VALUE]
Set the identifier as defined [and associated with the optional VALUE].  The IDENTIFIER will be replaced with VALUE when it occurs in the program.

### #undef IDENTIFIER
Remove the definition of IDENTIFIER, if any.

### #ifdef IDENTIfiER
Only include the following code, up to the matching `#endif`, if IDENTIFIER has been defined.

### #ifndef IDENTIfiER
Similar to `#ifdef` but include the following code when IDENTIFIER has not been defined.

### #else
Used between a `#ifdef` or `#ifndef` and the closing `#endif` to provide code that should be included when the initial condition is not met.

### #endif
Close the most recent unclosed `#ifdef` or `#endif`.

### #error MESSAGE
Produce an error with the supplied MESSAGE

### #repeat N
Repeat the code following up to `#endrepeat` N times.  `#repeat` blocks cannot be nested.

### #endrepeat
Terminate a `#repeat` block.
<details>
