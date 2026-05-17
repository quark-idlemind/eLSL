# Add Left to Right evaluation

Standard LSL evaluates expressions from right to left with no short circuits.  The task is to
add a new mechnaism the programmer can use to say that a specific expression should be evaluated
from left to right and should honor short circuits.  Initially this type of expression is only
valid as an expression to an `if` statement.  This is identified by using `$(` and `)` to group
the expression.  For example:

```
if $( foo() && bar() ) {
	foobar();
}
```

should be treated as if it were

```
if foo() {
	if bar() {
		foobar();
	}
}
```

This actually reduced the number of bytes in the mono byte code by 5 bytes.

The parser (in `grammar.y` and `lex.go`) already understand the new `$(` keyword.  The `If` type
in `types.go` has a field named `LeftToRight` that is set to true if the if statement's expression
uses the `$(` *expression*  `)` syntax.  There will need to be a new method on If:

	`func (i *If) Expand()`

that expands the If statement to be the appropriate set of nested IF statements.

The boolean AND case is relatively easy.  The boolean OR case is more invovled.

```
if $( foo() || bar() ) {
	foobar();
}
```

should be treated as if it were

```
if foo() {
	jump @L1;
}
if !bar() {
	jump @L2;
}
@ L1;
	foobar();
@ L2;
```

Unfortunately this increases the size of the bytecode by 14 bytes.

You have two tasks:

## Task 1

Write a detailed plan to implement the `func (i *If) Expand()` method and what tests should be added.

## Task 2

Try to find a more clever way to implement boolean OR, if possible.
