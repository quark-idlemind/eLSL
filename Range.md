# The $range Statement

LSL has no struct type.  Structured data is typically stored in strided lists,
where each group of N consecutive elements represents one record.  Writing the
iteration boilerplate by hand is tedious and error-prone.  The `$range`
statement generates it automatically.

## Syntax

```
for index, target = $range(list, stride, start) { body }
```

All variables must be declared before the `$range` statement.  `index` must be
an `integer`.  The type of `target` determines which `llList2X` function is
used to extract the value, so declaring it with the correct type is important.

`index`, `stride`, and `start` are optional, though `start` requires `stride` to also be specified.
`stride` must be a positive integer and `start` should be a non-negative integer less than `stride`;
if `stride` is not positive the loop will effectively not terminate.

| Parameter | Default | Meaning |
|-----------|---------|---------|
| `stride`  | 1       | Number of elements per record |
| `start`   | 0       | Offset within each record to bind to `target` (should be less than `stride`) |

The `index` variable, when present, holds the list index of the current
`target` value.  This lets the loop body access other fields in the same
record via `list[index+1]`, `list[index+2]`, etc.

## Example

A list of records with three fields each: a string name, an integer age, and a
float height.  Iterating over the names and accessing the other fields via
`index`:

```
list people;   // [..., name, age, height, ...]
integer index;
string name;

for index, name = $range(people, 3) {
    integer age    = llList2Integer(people, index + 1);
    float   height = llList2Float  (people, index + 2);
    llOwnerSay(name + " is " + (string)age);
}
```

This expands to:

```
list people;
integer index;
string name;
{
    integer __n__ = llGetListLength(people);
    for (index = 0; index < __n__; index += 3) {
        name = llList2String(people, index);
        integer age    = llList2Integer(people, index + 1);
        float   height = llList2Float  (people, index + 2);
        llOwnerSay(name + " is " + (string)age);
    }
}
```

## Starting part-way through a list

To begin iteration at element `n`, slice the list before passing it.  Note
that if `n` is not aligned to the stride the offset arithmetic within the body
will be wrong.

```
for name = $range(people[n:], 3) { ... }
```

## Simple iteration

For a flat list (`stride` omitted or 1), `$range` reduces to a plain counted
loop with automatic extraction:

```
string item;
for item = $range(words) {
    llOwnerSay(item);
}
```
