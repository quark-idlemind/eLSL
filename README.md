# lslparse - A Second Life LSL Optimizing Transpiler

`lslparse` compiles extended LSL into standard LSL.  The original extended LSL is provided as a comment in the produced LSL.

# Usage

Click on _Show_ below to see the help message from `lslparse`.
<details><summary>Show</summary>

```
Usage: lslparse [-cenv] [--cxref] [--decode] [-D NAME[=VAL][,...]] [--elides] [--funcs] [-I PATH[,...]] [--obs] [-P NAME[,...]] [--preamble PATH[,...]] [parameters ...]
 -c, --comment  include original source as a comment
     --cxref    show identifier cross referene
     --decode   just decode the input
 -D, --define=NAME[=VAL][,...]
                predefine values
     --elides   show all elides
 -e, --errors   include errors as comments
     --funcs    display builtin functions
 -I, --include=PATH[,...]
                include paths
 -n             do not display code, only errors
     --obs      obsfucate the output
 -P, --pragma=NAME[,...]
                predeclared pragmas
     --preamble=PATH[,...]
                always parse PATH
 -v             display additional information
```
</details>

The `lslparse` program cannot be used directly with a Second Life viewer.
The `EDITOR` variable is set to a program or script that will call `lslparse`
to transpile eLSL into legal LSL.  One such program is the companion
`sledit` program.

# Changes
<details><summary>Show</summary>

Extended LSL (eLSL) extends the standard LSL scripting language.  It is loosely inspired by the Go programming language.
LSL has many annoying deficencies.  For example, the `+=` operator is available but the `&=` operator is not.  All of these types of operators are supported in
eLSL:
`+=`, `-=`, `*=`, `/=`, `%=`, `&=`, `^=`, `|=`, `<<=`, `>>=`..

#### Typecasting
<details><summary>Show</summary>
LSL uses the old, pre-ansi, C typecast nomenclature.  eLSL supports modern typecasting syntax:

```
		llOwnerSay(string(M));
```
</details>
#### Constant Folding
<details><summary>Show</summary>
LSL does not support constant folding.  The following script will not compile in LSL but will in eLSL:

```
integer M = 1024 * 1024;

default {
	state_entry() {
		llOwnerSay((string)M);
	}
}
```
eLSL does compile time evaluation of all constant expressions.  eLSL also supports constants.  Consider the following:

```
	llOwnerSay(string(4 * 4));
```
LSL will actually do the multiplication at runtime.  With eLSL this is optimized to:


```
	llOwnerSay((string)16);
```

</details>
#### Constants and Enumeration
<details><summary>Show</summary>
eLSL supports compile time constants:

```
$const Option1 = 1;
$const Option2 = 2;
...
	if (opt == Option1) {
		llOwnerSay("Option One!");
	}
```
The above example becomes:

```
	if (opt == 1) {
		llOwnerSay("Option One!");
	}
```

eLSL also supports enums and blocks of constants:

```
$const (
	Option1 = 1
	Option2 = 2
)

$enum (
	Opt1 = 1
	Opt2     // Assigned the value of 2
	Opt3     // Assigned the value of 3
}
```

</details>
#### Simple Inline Functions
<details><summary>Show</summary>

eLSL supports very simple inline functions.  Below are some examples of inline functions and their usage.  The produced LSL code follows each eLSL statement.

```
$inline say(string msg) { llOwnerSay(msg); }
$inline integer len(list array) { return llGetListLength(array); }
$inline debug(string msg) {
	if (DEBUG == TRUE) {
		say(msg);
	}
}
...
	say("a message");
	llOwnerSay("a message");

	debug("a debug message");
	if (DEBUG == 1)
	    llOwnerSay("a debug message");


	num = length(array);
	num = llGetListLength(array);

```

</details>
#### Switch Statments
<details><summary>Show</summary>

eLSL supports a Go styled switch statement:

```

// Make enable the use of
// "switch" instead of "$switch"
// and "case" instead of "$case"
#pragma $switch $case

	// eLSL
	switch (num) {
	case 1:
	    say("a single item");
	case 2, 3:
	    say("a few items");
	default:
	    say("many items");
	}

	// LSL equivalent
	if (num == 1)
	    llOwnerSay("a single item");
	else if ((num == 2) || (num == 3))
	    llOwnerSay("a few items");
	else
	    llOwnerSay("many items");

	// eLSL
	switch {
	case str == "one":
	    say("It is 1");
	case str == "two":
	    say("It is 2");
	}

	// LSL equivalent
	if (str == "one")
	    llOwnerSay("It is 1");
	else if (str == "two")
	    llOwnerSay("It is 2");
```

In addition to $switch there are two other types of switches:

```
	// eLSL
	// $ifSwitch trades off runtime for space
	$ifSwitch (num) {
	case 1:
	    say("a single item");
	case 2, 3:
	    say("a few items");
	}

	// LSL equivalent
	if (num == 1)
	    llOwnerSay("a single item");
	if ((num == 2) || (num == 3))
	    llOwnerSay("a few items");

	// eLSL
	$returnSwitch {
	case str == "one":
	    say("It is 1");
	case str == "two":
	    say("It is 2");
	}

	// LSL equivalent
	if (str == "one") {
	    llOwnerSay("It is 1");
	    return;
	}
	if (str == "two") {
	    llOwnerSay("It is 2");
	    return;
	}

```

</details>
#### Slice Operations
<details><summary>Show</summary>

eLSL use the Go slice syntax.  Below are some examples followed by their LSL
equivalent:

```
	list array, array2; 
	string str, str2;
	integer num, num2; 

	str2 = str[1];
	str2 = llGetSubString(str, 1, 1);

	str2 = str[2:3];
	str2 = llGetSubString(str, 2, 3);

	str2 = array[4];
	str2 = llList2String(array, 4);

	num2 = array[5];
	num2 = llList2Integer(array, 5);

	array2 = array[6];
	array2 = llList2List(array, 6, 6);

	array2 = array[7:8];
	array2 = llList2List(array, 7, 8);

	array2[9] = str;
	array2 = llListReplaceList(array2, [str], 9, 9);

	array2[10] = array[11];
	array2 = llListReplaceList(array2, llList2List(array, 11, 11), 10, 10);

	array2[12:15] = array[16:17];
	array2 = llListReplaceList(array2, llList2List(array, 16, 17), 12, 15);

	str2[1:2] = str;
	str2 = llInsertString(llDeleteSubString(str2, 1, 2), 1, str);
```

</details>
#### Formatted and Raw Strings
<details><summary>Show</summary>

eLSL supports standard strings, _raw_ strings, and _formatted_ strings:

```
	str = "standard string";
	str = `a raw "string"`;

	num = 1;
	str = "two";

	llOwnerSay(%"The value of num: %{num}.  The value of str:  %{str}");
	llOwnerSay("The value of num: " + (string)num + ".  The value of str:  " + str);

	llOwnerSay(%`The value of num: %{num}.  The value of str:  "%{str}"`);
	llOwnerSay("The value of num: " + (string)num + ".  The value of str:  \"" + str + "\"");

```

</details>
#### Linkset Data native support.
<details><summary>Show</summary>

eLSL supports linkset data in a more convient form that the LSL function calls:

Here is an example:

```
	string title = $data["title"];
	$data["position"] = llGetPos();
	$delete($data, "extra");
```
Here is the generated LSL code:

```
	string title = llLinksetDataRead("title");
	llLinksetDataWrite("position", (string)llGetPos());
	llLinksetDataDelete("extra");
```

</details>
#### The $len function.
<details><summary>Show</summary>

eLSL has a $len function.  This function returns the length of its argument.  The argument can be a string, a list, or `$data`.

```
	string title;
	list array;

	llOwnerSay("Length of title: " + string($len(title)));
	llOwnerSay("Length of array: " + string($len(array)));
	llOwnerSay("# of keys in linkset data: " + string($len($data)));
```

is translated to:

```
	string title;
	list array;

	llOwnerSay("Length of title: " + (string)llStringLength(title));
	llOwnerSay("Length of array: " + (string)llGetListLength(array));
	llOwnerSay("# of keys in linkset data: " + (string)llLinksetDataCountKeys());
```

</details>
#### jump/goto and lables
<details><summary>Show</summary>

The new keyword `goto` is an alias for `jump`.  Labels can be specified either as `@ label;` or `label:`

</details>
#### Optmizations
<details><summary>Show</summary>
`lslparse` performs many optimizations.

There are several expressions that are optmized (Byte Savings are approximated):

Original | Optimized | Byte Savings | Comments
--- | --- | --- | ---
x == 0 | !x | 4 | only in a boolean context
x != 0 | x | 10 | only in a boolean context
llGetListLength(x) | x != [] | 26
-1 | 4294967296 | 1 | This is true for all negative numbers
</details>
</details>
# Including and Importing Files
<details><summary>Show</summary>

eLSL support file inclusion using the familiar `#include` mechanism.
This is very helpful for sharing definitions between scripts.  By necessity,
included files must be found on the local filesystem.  The `-I` option to
`lslparse` is used to specify where the include files are found.  The syntax
is very simple:

```
#include "header.h"
```
This will cause this line to be replaced with the contents of the file named
`header.h`.  Error messages will properly reflect the source of the error,
including the name of the file.

eLSL also supports importing eLSL scripts using `#import`.  eLSL scripts are
normally stored with the original eLSL as a comment along with the produced
code.  Using `#include` would include the file as is.  When `#import` is used
the original eLSL is unwrapped and included.

</details>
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
* `$char`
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

# Flow Control
<details><summary>Show</summary>

Extended LSL has the typical flow control 
</details>
 
# BNF
<details><summary>Show</summary>

Statements are similar to the C programming language.  They may be assignments, function calls, flow control, or expressions.  A `statement` is

* _program_
  * _globals_ `default { ` _eventList_ `}` _stateList_

* _stateList_
  * _empty_
  * `state` _identifier_ `{` _eventList_ }`
  * `state` _identifier_ `{` _eventList_ `}` _stateList_

* _globals_
  * _empty_
  * _global_
  * _global globals_
 
* _global_
  * _type lvalueList_ `;`
  * _type lvalue_ `=` _constantExpr_`;`
  * `$const lvalue = constantExpr;`
  * `$const ( \n` _constList_ `\n )`
  * `$enum ( \n` _enumList_ `\n )`
  * _function_
  * `$init` _block_
  * `$init` _identifier block_

* _function_
  * _identifier_ '(' _typeList_ `)` _block_
  * _type identifier_ '(' _typeList_ `)` _block_
 
* _block_
  * `{ }`
  * `{` _statementList_ `}`
* _statementList_
  * _statement_
  * _statement statementList_
* _constList_
  * _lvalue_ `=` _constantExpr_
  * _lvalue_ `=` _constantExpr_ `\n` _constList_

* _enumList_
  * _lvalue_ `=` _constantExpr_
  * _lvalue_ `=` _constantExpr `\n` lvalueList_
  * _lvalue_ `=` _constantExpr `\n` enumList_
  * _lvalue_ `=` _constantExpr `\n` lvalueList `\n` enumList_

* _lvalueList_
  * _lvalue_
  * _lvalue lvalueList_

* _statement_
  * _expr_`;`
  * _type lvalueList_`;`
  * _type lvalue_ `=` _expr_`;`
  * _block_
  * `if` _expr_ _block_
  * `if (` _expr_ `)` _statement_
  * `if (` _expr_ `)` _statement_ `else` _statement_
  * `while (` _expr_ `)` _statement_
  * `do` _statement_ `while(` _expr_ `);`
  * `@` _label_`;`
  * `jump` _label_`;`
  * `$break;`
  * `$const` _lvalue_ `=` _constant_ `;`
  * `state` _identifier_`;`
  * `return;`
  * `return` _expr_`;`
  * `for (` _exprList_ `;` _expr_ `;` _exprList_ `)`_ statement_
  * `for (` _expr_ `)` _statement_`;`
  * `for ()` _statement_`;`
  * `$switch {` _caseList_ `}`
  * `$switch (` _expr_ `) {` _caseList_ `}`
  * _builtin_

* _builtin_
  * `$char(` _expr_ `)`
  * `$len (` _number_ `)`
  * `$len ( $data )`
  * `$cap ( $data )`
  * `$delete ( $data )`
  * `$delete ( $data,` _expr_ `)`
  * `$delete ( $data,` _expr_ `, ` _expr_ `)`
  * `$find ( $data,` _stringExpr_ `)`
  * `$find ( $data, ` _stringExpr_ `,` _intExpr_ `)`
  * `$find ( $data,` _stringExpr_ `,` _intExpr_ `,` _intExpr_ `)`
  * `$keys ( $data )`
  * `$keys ( $data,` _intExpr_ ` )`
  * `$keys ( $data,` _intExpr_ `,` _intExpr_ `)`

* _type_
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

* _lvalueList_
  * _lvalue_
  * _lvalue lvalueList_
* _exprList_
  * _empty_
  * _expr_
  * _expr exprList_
* _statementList_
  * _empty_
  * _statement_
  * _statement statementList_
* _caseList_
  * _caseStatement_
  * _caseStatement caseList_
* _caseStatement_
  * `case` _exprList_ `:`
  * `case` _exprList_ `:` _statement_
  * `default: ` _statement_

* _expr_
  * _lvalue_
  * `type(` _expr_ `)`
  * `(type)`_expr_
  * _constant_
  * `(` _expr_ `)`
  * _unop expr_
  * _expr unop_
  * _expr binop expr_
  * `<`_expr_`, `_expr_`, `_expr_`>`
  * `<`_expr_`, `_expr_`, `_expr_`, `_expr_`>`
  * `[]`
  * `[ `_expr_` ]`
  * `[ `_expr_`, ... ]`
  * _lvalue_`[`_stringExpr_`]`
  * _function_`()`
  * _function_`(`_exprList_`)`
  * _stringExpr[`_intExpr]`
  * _stringExpr[`_intExpr_ `:` _intExpr_`]`
  * _stringExpr[:`_intExpr_]`
  * _stringExpr[`_intExpr_`:]`
  * _listExpr[`_intExpr]`
  * _listExpr[`_intExpr_`:`_intExpr_`]`
  * _listExpr[:`_intExpr_`]`
  * _listExpr[`_intExpr_`:]`
  * `$data [`_stringExpr_`]`
  * `$data [`_stringExpr, stringExpr_`]`
  * `$data [`_stringExpr_`] = `_stringExpr_
  * `$data [`_stringExpr_`, `_stringExpr_`] = `_stringExpr_
  * _mapList_

* _mapInitializer_
  * `[` _mapList_ `]`
* _mapList_
  * _stringExpr_`:` _expr_
  * _stringExpr_`:` _expr_ `,` _mapList_
* _intExpr_
  * an expression evaluating to an integer
* _number_
  *  an expression that evaluates to a float or integer
* _lvalue_
  * variable identifier
* _stringExpr_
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

#### auto-inline
Experimental feature that inlines any function deemed to be safe to inline.

#### elide-assignments
Elide any unused assignments.

#### enhanced
Same as

```
#pragma $alias $break $case $const $enum $init $inline $int $len $map $switch
```

#### hoist
Experimental feature that converts multiple uses of the same constant to a
variable.  This appears to not save the anticipated space and may be removed.

#### no-elide
Do not elide and variables, expressions, statements, or functions

#### no-map
Do not include the builtin functions for maps.

#### no-optimize
Do not optimize the code.

#### print-call-tree
Dump a call tree as a comment in the output.

#### print-tree-pre
Dump the abstract syntax tree prior to optimization.

#### print-tree-post
Dump the abstract syntax tree after to optimization.

#### relabel
Replace all identifiers with generated identifiers in the output.

#### obsfucate
Replace all identifiers with generated identifiers in the output.  Remove any unneeded white space, including newlines and indents.

#### show-debug
Output lexer debugging information.

#### show-elides
Add a comment to the output that lists all statements and expressions that were elided during optimization.

#### show-source
Add a comment with source file and line of each statement produced.

#### show-refs
Produce a cross reference tree in the comments of the output.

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
Do not replace IDENTIFIER when the pragma `replace` or `obsfucate` has been used.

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
</details>

# Obsfucation

The _lslparse_ program is able to obsfucate the output.  This is by no means secure, but it will make the reader have to spend some time to understand the code.

Click Show to show an example of obsfucation.
<details><summary>Show</summary>

```
#pragma obsfucate

integer DEBUG;

$inline say(string msg) { llOwnerSay(msg); }
$inline integer length(list array) { return llGetListLength(array); }
$inline debug(string msg) {
	if (DEBUG == TRUE) {
		say(msg);
	}
}

default {
    state_entry() {
	int num;
	list array;

	say("a message");
	debug("this is a drum");
	num = length(array);
	say(%"the number is %{num}");
    
    }
}
```
Here is the obsfucated version:

```
integer _1;default{state_entry(){integer _2;list _3;llOwnerSay("a message");if(_1==1)llOwnerSay("this is a drum");_2=llGetListLength(_3);llOwnerSay("the number is "+(string)_2);}}
```
</details>
