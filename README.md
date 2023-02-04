lparse
Enhanced LSL Parser

# Types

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

# Identifiers

Identifiers are used for variable names, function names, and keywords.  An identifier begins with an ascii upper or lower case letter, or an underscore (`_`).  The remaining characters can be any of the aforementioned characters as well as the decimal digits.  This can be described by the following regular expression:
```
[\_A-Za-z][\_A-Za-z0-9]*
```
In addition to these standard identifiers, there are enhanced LSL specific keywords that begin with `$`.

## Predefined Identifiers

Identifier | Value
--- | ---
`FALSE` | `0`
`TRUE` | `1`
\_\_LINE__ | integer constant of the current line number
\_\_PATH__ | string constant of the current file's path name
\_\_DATE__ | string of the date processed formatted as `YYY:MM:DD-HH:MM:SS` in the current timezone using 24 hour notation.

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

In addition to standard keywords there are additional extended keywords. These keywords start with a `$` but are aliased to the names without the `$`.

* `alias`
* `break`
* `case`
* `const`
* `enum`
* `init`
* `inline`
* `int`
* `len`
* `map`
* `switch`

There are also the following keywords with no aliases:

* `$error`
* `$event`
* `$getPrimNames`
* `$ifSwitch`
* `$returnSwitch`
* `$void`

Enhanced keywords can be aliased/unaliased to/from their name without the `$` by using a `#pragma` statement:

```
#pragma $keyword // make keyword an alias for $keyword
#pragma -$keyword // remove keyword as an alias for $keyword
```
For example, to build existing LSL code that uses `int` the pragma `#pragma -$int` would be used.

# BNF

Statements are similar to the C programming language.  They may be assignments, function calls, flow control, or expressions.  A `statement` is

* `program`
 * `globals default { eventList } stateList`

* `stateList`
 * `/*empty*/`
 * `state identifier { eventList }`
 * `state identifier { eventList } stateList`

* globals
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

# Predefined Constants
The following constants are predefined:

Constant | Meaning
--- | ---
__LINE__ | integer constant of the current line number
__PATH__ | string constant of the current file's path name
__DATE__ | string of the date processed formatted as `YYY:MM:DD-HH:MM:SS` in the current timezone using 24 hour notation.

# Expressions

## types of expressions
Word | Meaning
--- | ---
expr | an expression
int | an expression evaluating to an integer
number | an expression that evaluates to a float or integer
lvalue | variable identifier
string | an expression evaluating to a string
any | any type (except `list`)


Expressions (`expr`) have the following forms:

* `lvalue`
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
* `lvalue[string]`
* `function()`
* `function(exprList)`
* `string[int]`
* `string[int:int]`
* `string[:int]`
* `string[int:]`
* `list[int]`
* `list[int:int]`
* `list[:int]`
* `list[int:]`

# Operators

The following operators are supported using the following notations:


# Operators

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
