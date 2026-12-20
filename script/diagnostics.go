package script

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
)

// Code generated from the diagnostic origins survey; see
// LOCAL/Diagnostic-origins.md.  DO NOT renumber and DO NOT reuse: a code names
// one origin forever, and a retired code stays retired.  A duplicate constant
// name is a compile error, and TestDiagnosticCodes checks that every code is
// declared, used exactly once, and matches its category.
//
// Categories are the leading digit.  9 is subdivided into ten sub-buckets of
// 100 for small categories, of which 99xx is reserved for messages the compiler
// RELAYS rather than raises, and 92xx for WARNINGS -- see that heading.
//
// File names are the original origin of the diagnostic.  They may be out of date.
// Line numbers are not provided as they can quickly become out of date.

const (
	// ENone marks a diagnostic with no code: goyacc's own syntax errors,
	// which come from one generated site and are deliberately exempt.
	ENone = 0
)

// 0xxx  syntax / grammar
const (
	E0001 = 1  // grammar.y  invalid idempotent type: %q
	E0002 = 2  // grammar.y  $event is not allowed in a stencil body
	E0003 = 3  // grammar.y  $event is not allowed in a stencil body
	E0004 = 4  // grammar.y  $getPrimNames is not allowed in a stencil body
	E0005 = 5  // grammar.y  expecting a statement
	E0006 = 6  // grammar.y  expecting a statement
	E0007 = 7  // grammar.y  must be a single statement
	E0008 = 8  // grammar.y  consts must be constants: %v is %s%s
	E0009 = 9  // grammar.y  consts must be constants: %v is %s%s
	E0010 = 10 // grammar.y  enums must be constant integers
	E0011 = 11 // grammar.y  stencil formals must be marked members (.%s)
	E0012 = 12 // grammar.y  stencil formals must be marked members (.%s)
	E0013 = 13 // grammar.y  struct fields cannot be of type list
	E0014 = 14 // grammar.y  struct fields cannot be of type list
	E0015 = 15 // grammar.y  $len takes exactly 1 argument
	E0016 = 16 // grammar.y  lists must not contain lists
	E0017 = 17 // grammar.y  invalid type %v in %s.%s\\n
	E0018 = 18 // grammar.y  vector element must be x, y, or z, not %s
	E0019 = 19 // grammar.y  rotation element must be x, y, z, or s, not %s
	E0020 = 20 // grammar.y  invalid type %v in %s.%s\\n
	E0021 = 21 // grammar.y  $inline cannot apply to %s(), whose body is written `${ ... }$`
)

// 1xxx  names & scope
const (
	E1001 = 1001 // grammar.y  $reference: unknown identifier %s
	E1002 = 1002 // grammar.y  duplicate stencil formal %s
	E1003 = 1003 // grammar.y  duplicate field name %s in struct
	E1004 = 1004 // optimize-check.go  %s: not a variable, is %s%s
	E1005 = 1005 // optimize-check.go  %s: undefined
	E1006 = 1006 // optimize-check.go  %s: undefined
	E1007 = 1007 // optimize-check.go  call of non-function %s
	E1008 = 1008 // optimize-check.go  %s: undefined
	E1009 = 1009 // optimize-check.go  call of non-function %s
	E1010 = 1010 // optimize-states.go  %s declares %s more than once%s; SL accepts one handler per event
	E1011 = 1011 // optimize-expand-struct.go  %s: undefined
	E1012 = 1012 // optimize-expand-struct.go  %s: undefined
	E1013 = 1013 // optimize-expand-struct.go  %s has no member .%s
	E1014 = 1014 // optimize-expand-struct.go  %s is a function; it must be called
	E1015 = 1015 // optimize-expand-struct.go  %s: not a variable, is %s%s
	// 1016 is RETIRED and stays retired -- do not reuse it.  It was
	// "%s: not a variable %v", ResolveFieldRefs' refusal of a component access
	// on a $const it met as an LValue: a forward-declared $const or a stencil
	// instance's const formal (`Inst.v.y`).  Both now substitute the value and
	// resolve the component on it, as a $const declared first always did
	// (G5.17), so no input reaches it.
	E1017 = 1017 // optimize-expand-struct.go  %s: not a variable, is %s%s
	E1018 = 1018 // optimize-expand.go  %s already aliased
	E1019 = 1019 // optimize-expand.go  $noSideEffect: unknown identifier %s
	E1020 = 1020 // optimize-expand.go  $hasSideEffect: unknown identifier %s
	E1021 = 1021 // optimize-expand.go  $deprecated: unknown identifier %s
	E1022 = 1022 // optimize-expand.go  $reference: unknown identifier %s
	E1023 = 1023 // optimize-expand.go  $idempotent: unknown identifier %s
	E1024 = 1024 // optimize-labels.go  duplicate label %s in one event or function
	E1025 = 1025 // optimize-states.go  state %s is not defined
	E1026 = 1026 // optimize-stencil.go  %s is a stencil instance; it cannot be redeclared
	E1027 = 1027 // optimize-stencil.go  %s is a stencil instance; it cannot be redeclared
	E1028 = 1028 // optimize-stencil.go  %s is a stencil instance; it cannot be a label
	E1029 = 1029 // optimize-stencil.go  %s is a stencil instance, not a variable
	E1030 = 1030 // optimize-stencil.go  %s is a stencil instance, not a function
	E1031 = 1031 // optimize-stencil.go  %s has no member %s
	E1032 = 1032 // optimize-stencil.go  %s is not a function
	E1033 = 1033 // optimize-stencil.go  stencil member %s redeclares the formal of the same name
	E1034 = 1034 // optimize-stencil.go  stencil %s has no member %s
	E1035 = 1035 // optimize-stencil.go  stencil %s has no member %s
	E1036 = 1036 // optimize-stencil.go  cannot instantiate %s as %s: %s is already declared%s
	E1037 = 1037 // optimize-types.go  %s: undefined
	E1038 = 1038 // optimize-types.go  call of non-function %s
	E1039 = 1039 // optimize-types.go  unknown event %s
	E1040 = 1040 // scope.go  const %s changed value from %v to %v%s
	E1041 = 1041 // scope.go  const %s changed value from %v %v to %v %v%s
	E1042 = 1042 // scope.go  %s: reserved word
	E1043 = 1043 // scope.go  redeclaration of %v %s%s
	E1044 = 1044 // scope.go  redeclaration of %v %s as %v %s%s
	E1045 = 1045 // scope.go  %s: reserved word
	E1046 = 1046 // scope.go  redeclaration of state %s%s
	E1047 = 1047 // scope.go  redeclaration of %s%s
	E1048 = 1048 // scope.go  redeclaration of %v %s as %v %s%s
	E1049 = 1049 // scope.go  redeclaration of %v %s as %v %s()%s
	E1050 = 1050 // scope.go  redeclaration of event %s with different signature
	E1051 = 1051 // scope.go  %s: undefined
	E1052 = 1052 // scope.go  %s: not a variable %v
	E1053 = 1053 // scope.go  %s: not a variable, is %s%s
	E1054 = 1054 // types.go  %s: not a variable, is %s%s
	E1055 = 1055 // optimize-expand.go  $alias %s = %s cannot rename the declaration of %s: %s is de...
	E1056 = 1056 // optimize-expand.go  $alias %s = %s: %s is aliased to %s as well%s, so both decl...
	E1057 = 1057 // scope.go  %s: Second Life provides a function of this name; rename this one
	E1058 = 1058 // nonfinite.go  __NaN is reserved: it is the global $NaN reads, so declaring it w...
	E1059 = 1059 // scope.go  redeclaration of %s as event %s%s
	E1060 = 1060 // optimize-stencil.go  %s is a stencil instance; it cannot be redeclared
)

// 2xxx  types
const (
	E2002 = 2002 // optimize-check.go  %s takes %d parameters, passed %d
	E2003 = 2003 // optimize-check.go  %s parameter `%v %s' passed %v %v
	E2004 = 2004 // optimize-check.go  %v initialized with %v: type mismatch
	E2005 = 2005 // optimize-check.go  %v %v %v: invalid type combination\\n%v
	E2006 = 2006 // optimize-expand-struct.go  invalid type %v in %s.%s
	E2007 = 2007 // optimize-expand-struct.go  invalid type %v in %s.%s
	E2008 = 2008 // optimize-types.go  %s takes %d parameters, passed %d
	E2009 = 2009 // optimize-types.go  invalid event %s
	E2010 = 2010 // optimize-types.go  event %s requires %d parameters, got %d
	E2011 = 2011 // optimize-types.go  event %s parameter %d must be `%v', not `%v'; the s...
	E2012 = 2012 // types.go  Unuspported type %v
	E2013 = 2013 // types.go  indicies must be integers, not %v (%v)
	E2014 = 2014 // types.go  indicies must be integers, not %v (%v)
	E2015 = 2015 // types.go  invalid member assignment: %v
	E2016 = 2016 // types.go  invalid string assignment: %v
	E2017 = 2017 // types.go  list slice assignment index has potential side effects; hoist it t...
	E2018 = 2018 // types.go  invalid member assignment: %v
	E2019 = 2019 // types.go  only a single index value allowed %v[%v:%v]
	E2020 = 2020 // types.go  string slice assignment index has potential side effects; hoist it...
	E2021 = 2021 // types.go  unexpected slice combination of %v and %v
	E2022 = 2022 // types.go  default statement in ifSwitch
	E2023 = 2023 // types_util.go  indicies must be integers: %v
	E2024 = 2024 // types_util.go  indicies must be integers: %v
	E2025 = 2025 // types_util.go  index out of range
	E2026 = 2026 // types_util.go  index out of order
	E2027 = 2027 // types_util.go  index out of range
	E2028 = 2028 // types_util.go  index out of order
	E2029 = 2029 // types_util.go  slices must be of type string or list
	E2030 = 2030 // types_util.go  can only assign to list or string slice
	E2031 = 2031 // optimize-check.go  (%v) cast of %v: type mismatch
)

// 3xxx  semantic / control flow
const (
	E3001 = 3001 // optimize-check.go  %s := %v may not be used as an expression
	E3002 = 3002 // optimize-check.go  void expression %v has no value to return
	E3003 = 3003 // optimize-check.go  event handler %s has a %v return
	E3004 = 3004 // optimize-check.go  %v %s() has %v return
	E3005 = 3005 // optimize-check.go  two default cases
	E3006 = 3006 // optimize-check.go  %s: missing return statement
	E3007 = 3007 // optimize-check.go  %s not assigned constant value
	E3008 = 3008 // optimize-check.go  implicit conversion of %v to string is an eLSL extension:
	E3009 = 3009 // optimize-check.go  cannot assign to a constant
	E3010 = 3010 // optimize-check.go  cannot %s a constant
	E3011 = 3011 // optimize-check.go  cannot %s a constant
	E3012 = 3012 // optimize-expand-struct.go  vector element must be x, y, or z, not %s
	E3013 = 3013 // optimize-expand-struct.go  rotation element must be x, y, z, or s, not %s
	E3014 = 3014 // optimize-init.go  global initializer for %s reads %s, which is declared later; move ...
	E3015 = 3015 // optimize-init.go  global initializer for %s is part of a dependency cycle
	E3016 = 3016 // optimize-labels.go  jump target %s not found in this or an enclosing scope
	E3017 = 3017 // optimize-labels.go  jump target %s is not a label
	E3018 = 3018 // optimize-rewrite.go  %v with a %v operand is an eLSL extension:
	// 3019, 3020 and 3021 are RETIRED and stay retired -- do not reuse them.
	// They were foldConstSlice's three "%s called with constant %v" asserts,
	// deleted by U16: the parameter-type check (E2003) reports the same input
	// in house style, and since CheckAsWritten (C24/C25) it reports it FIRST,
	// from Translate, in every mode -- so these three could no longer fire at
	// all.  See the comment on foldConstSlice for why the asserts themselves
	// are kept, silent.
	E3022 = 3022 // scope.go  consts must be constants
	E3023 = 3023 // optimize-init.go  a $init block cannot return a value (%v); a plain `return;` l...
	E3024 = 3024 // optimize-states.go  <state> has no handlers left: <ev> was elided because its...
	E3025 = 3025 // optimize-check.go  %s requires %s operand, not %v%s
	E3026 = 3026 // optimize-check.go  %s(0) asks for character zero, which an LSL string cannot hold: i...
	E3027 = 3027 // optimize-expand-struct.go  %v.%s: a component of a struct field needs a variable ba...
	E3028 = 3028 // optimize-expand-struct.go  %v.%s: the array index `%v` may have a side effect, and ...
	E3029 = 3029 // grammar.y  `:=` declares a variable, so its left side must be a plain undeclare...
	E3030 = 3030 // grammar.y  a %s target must be a plain variable name, not a component, field or...
	E3031 = 3031 // optimize-expand-struct.go  %v: a struct field's %s cannot be used for its value, b...
	E3032 = 3032 // optimize-expand-struct.go  %v: the array index `%v` may have a side effect, and th...
	E3033 = 3033 // optimize-expand.go  a $case test that needs `%v` evaluated into a local is not su...
	E3034 = 3034 // optimize-check.go  %s: NaN cannot be represented as a global initializer -- LSL h...
	E3035 = 3035 // scope.go  vector element must be x, y, or z, not %s
	E3036 = 3036 // scope.go  rotation element must be x, y, z, or s, not %s
	E3037 = 3037 // grammar.y  a vector literal has three components, a rotation four
	E3038 = 3038 // optimize-states.go  no states defined; an LSL script must have at least a defa...
	E3039 = 3039 // types_util.go  %s: cannot assign to a constant
	E3040 = 3040 // optimize-check.go  $case with no value; the default arm is written $default:
	E3041 = 3041 // optimize-expand.go  a list slice assignment in a loop header needs its index evaluated before its value, which cannot be arranged there
)

// 4xxx  eLSL features
const (
	E4001 = 4001 // optimize-autoinline.go  $inline function %s() is recursive and cannot be inlined
	E4002 = 4002 // optimize-check.go  $return in event handler %s: $return is only valid in a void $inli...
	E4003 = 4003 // optimize-check.go  $return in non-inlined function %s(): $return is only valid in a v...
	E4004 = 4004 // optimize-check.go  $return in value-returning $inline function %s() (returns %v): $re...
	E4005 = 4005 // optimize-check.go  $returnSwitch is not valid in a value-returning function; use $swi...
	E4006 = 4006 // optimize-check.go  $error requires optimization; it cannot be used under #pragma no-o...
	E4007 = 4007 // optimize-continue.go  $continue not in for, do, or while
	E4008 = 4008 // optimize-expand-struct.go  %s: not a struct array variable
	// 4009 is RETIRED and stays retired -- do not reuse it.  It was "$struct
	// literal without type name", and the one input that reached it was a
	// declaration of an UNKNOWN struct type with a short-form initializer:
	// the recovery cleared the declaration's type name and left the literal
	// orphaned, so one mistake printed two messages and the second one told
	// the author their literal had no type name on the line where they had
	// written one.  The recovery now names the literal from the declaration
	// (U13), which is what the succeeding paths always did, so nothing can
	// reach the message.
	E4010 = 4010 // optimize-expand-struct.go  unknown struct type %q
	E4011 = 4011 // optimize-expand-struct.go  struct array initializer must contain struct literals
	E4012 = 4012 // optimize-expand-struct.go  struct type mismatch: expected %q, got %q
	E4013 = 4013 // optimize-expand-struct.go  struct type mismatch: expected %q, got %q
	E4014 = 4014 // optimize-expand-struct.go  unknown struct type %q
	E4015 = 4015 // optimize-expand-struct.go  struct %s has no field %q
	E4016 = 4016 // optimize-expand-struct.go  unknown struct type %q
	E4017 = 4017 // optimize-expand-struct.go  struct %s has no field %q
	E4018 = 4018 // optimize-expand-struct.go  use var[i].%s for array struct %s
	E4019 = 4019 // optimize-expand-struct.go  unknown struct type %q
	E4020 = 4020 // optimize-expand-struct.go  struct %s has no field %q
	E4021 = 4021 // optimize-expand-struct.go  struct array index with side effects: hoist `%v` into a local vari...
	E4022 = 4022 // optimize-expand-struct.go  struct array index with side effects: hoist `%v` into a local vari...
	E4023 = 4023 // optimize-expand-struct.go  range assignment to a struct array (`%v[i:j] = ...`) is not suppor...
	E4024 = 4024 // optimize-expand-struct.go  struct-array element assignment `%v[i] = ...` requires a single %q...
	E4025 = 4025 // optimize-expand-struct.go  struct array index with side effects: hoist `%v` into a local vari...
	E4026 = 4026 // optimize-expand-struct.go  struct array index with side effects: hoist `%v` into a local vari...
	E4027 = 4027 // optimize-expand-struct.go  unknown struct type %q
	E4028 = 4028 // optimize-expand-struct.go  struct %s has no field %q
	E4029 = 4029 // optimize-expand-struct.go  $find index target must be `integer`, got `%v`
	E4030 = 4030 // optimize-expand-struct.go  $find entry target must be `$struct %s *` or `list`, got `$struct ...
	E4031 = 4031 // optimize-expand-struct.go  unknown struct type %q
	E4032 = 4032 // optimize-expand-struct.go  struct %s has no field %q
	E4033 = 4033 // optimize-expand-struct.go  $find two-target statement must appear in a block
	E4034 = 4034 // optimize-expand.go  $char requires 1 parameter
	E4035 = 4035 // optimize-expand.go  $char requires an integer constant
	E4036 = 4036 // optimize-expand.go  $len requires 1 parameter
	E4037 = 4037 // optimize-expand.go  $len does not support %v; $len takes a string or a list
	E4038 = 4038 // optimize-init.go  $init for unknown function %s
	E4039 = 4039 // optimize-init.go  $init for non-function function %s
	E4040 = 4040 // optimize-labels.go  $break not in for, do, or while
	E4041 = 4041 // optimize-states.go  internal error: state %s: a state change in a global function reac...
	E4042 = 4042 // optimize-stencil.go  %s is not a stencil declared above this instantiation
	E4043 = 4043 // optimize-stencil.go  default for stencil formal %s must be a compile-time constant
	E4044 = 4044 // optimize-stencil.go  unmarked declaration %s in a stencil body (members are declared as...
	E4045 = 4045 // optimize-stencil.go  unmarked function %s in a stencil body (members are declared as .%...
	E4046 = 4046 // optimize-stencil.go  unmarked $const %s in a stencil body (members are declared as .%s)
	E4047 = 4047 // optimize-stencil.go  a stencil may not declare another stencil
	E4048 = 4048 // optimize-stencil.go  a stencil may not instantiate a stencil
	E4049 = 4049 // optimize-stencil.go  %s is not allowed in a stencil body
	E4050 = 4050 // optimize-stencil.go  a function parameter cannot be a stencil member: %s
	E4051 = 4051 // optimize-stencil.go  a local variable cannot be a stencil member: %s
	E4052 = 4052 // optimize-stencil.go  a label cannot be a stencil member: %s
	E4053 = 4053 // optimize-stencil.go  a jump target cannot be a stencil member: %s
	E4054 = 4054 // optimize-stencil.go  cannot assign to stencil formal %s (formals are constants)
	E4055 = 4055 // optimize-stencil.go  cannot assign to stencil formal %s (formals are constants)
	E4056 = 4056 // optimize-stencil.go  cannot assign to stencil formal %s (formals are constants)
	E4057 = 4057 // optimize-stencil.go  too many arguments for stencil %s (%d formals)
	E4058 = 4058 // optimize-stencil.go  stencil argument for %s must be a compile-time constant
	E4059 = 4059 // optimize-stencil.go  missing argument for stencil formal %s of %s
	E4060 = 4060 // optimize-stencil.go  stencil formal %s is %v; the argument is %v
	E4061 = 4061 // optimize-used.go  $used(%s): no such user function
	E4062 = 4062 // types.go  %s over struct array %q takes no stride or start index; write %s(%...
	E4063 = 4063 // optimize-init.go  $return in a $init block: $return is only valid in a void $inl...
	E4064 = 4064 // optimize-init.go  $returnSwitch in a $init block: each case returns from state_...
	E4065 = 4065 // optimize-prettyprint.go  %s has no source form the pretty-printer can emit
	E4066 = 4066 // nonfinite.go  __NaN cannot be assigned: it holds the value $NaN reads
	E4067 = 4067 // optimize-stencil.go  default for stencil formal %s casts %v to key; LSL casts to k...
	E4068 = 4068 // optimize-stencil.go  stencil argument for %s casts %v to key; LSL casts to key onl...
	E4069 = 4069 // scope.go  %s applies to a function body and there is none here; write %s o...
	E4070 = 4070 // optimize-stencil.go  default for stencil formal %s faults at runtime in SL: %s
	E4071 = 4071 // optimize-stencil.go  stencil argument for %s faults at runtime in SL: %s
	E4072 = 4072 // optimize-stencil.go  default for stencil formal %s of %s must be a compile-time c...
	E4073 = 4073 // optimize-expand-struct.go  %v field %s = %v: invalid type combination
	E4074 = 4074 // optimize-expand-struct.go  $find %v field %s: %v: invalid type combination
	E4075 = 4075 // optimize-expand-struct.go  $find %v field %s: %v: invalid type combination
	E4076 = 4076 // optimize-expand-struct.go  duplicate field %s in struct %s literal
	E4077 = 4077 // optimize-stencil.go  stencil formal %s is %v; the %s is %v
	E4078 = 4078 // optimize-stencil.go  %v %v %v: invalid type combination in the default for stencil formal %s
	E4079 = 4079 // optimize-stencil.go  %v %v %v: invalid type combination in the stencil argument for %s
	E4080 = 4080 // optimize-sealed.go  a jump, $break or $continue cannot leave a `${ }$` block
)

// 5xxx  standard-mode restriction
const (
	E5001 = 5001 // grammar.y  multiple variable declarations not allowed in standard mode
	E5002 = 5002 // grammar.y  computed global initializer not allowed in standard mode
	E5003 = 5003 // grammar.y  slice operations not allowed in standard mode
	E5004 = 5004 // grammar.y  %% event prefix not allowed in standard mode
	E5005 = 5005 // grammar.y  name: label not allowed in standard mode
	E5006 = 5006 // grammar.y  if without parentheses not allowed in standard mode
	E5007 = 5007 // grammar.y  if without parentheses not allowed in standard mode
	E5008 = 5008 // grammar.y  for() not allowed in standard mode
	E5009 = 5009 // grammar.y  for(expr) not allowed in standard mode
	E5010 = 5010 // grammar.y  multiple variable declarations not allowed in standard mode
	E5011 = 5011 // grammar.y  slice operations not allowed in standard mode
	E5012 = 5012 // grammar.y  &= not allowed in standard mode
	E5013 = 5013 // grammar.y  |= not allowed in standard mode
	E5014 = 5014 // grammar.y  ^= not allowed in standard mode
	E5015 = 5015 // grammar.y  <<= not allowed in standard mode
	E5016 = 5016 // grammar.y  >>= not allowed in standard mode
	E5017 = 5017 // grammar.y  slice operations not allowed in standard mode
	E5018 = 5018 // grammar.y  typename(expression) cast not allowed in standard mode
	E5019 = 5019 // grammar.y  $no_fold not allowed in standard mode
	E5020 = 5020 // grammar.y  $used not allowed in standard mode
	E5021 = 5021 // grammar.y  slice operations not allowed in standard mode
	E5022 = 5022 // grammar.y  slice operations not allowed in standard mode
	E5023 = 5023 // grammar.y  slice operations not allowed in standard mode
	E5024 = 5024 // grammar.y  slice operations not allowed in standard mode
	E5025 = 5025 // grammar.y  function declaration without a body not allowed in standard mode
)

// 6xxx  preprocessor / directive
const (
	E6001 = 6001 // lex.go  #repeat missing #endrepeat
	E6002 = 6002 // lex.go  Unknown pragma:
	E6003 = 6003 // lex.go  invalid #path
	E6004 = 6004 // lex.go  invalid #line line number
	E6005 = 6005 // lex.go  invalid #include path
	E6006 = 6006 // lex.go  invalid #import path
	E6007 = 6007 // lex.go  #define requires a name
	E6008 = 6008 // lex.go  #define
	E6009 = 6009 // lex.go  #define
	E6010 = 6010 // lex.go  #define
	E6011 = 6011 // lex.go  redefined
	E6012 = 6012 // lex.go  Usage: #undef NAME
	E6013 = 6013 // lex.go  #undef
	E6014 = 6014 // lex.go  #ifdef requires a name
	E6015 = 6015 // lex.go  #else with no #ifdef
	E6016 = 6016 // lex.go  #else already seen
	E6017 = 6017 // lex.go  #endif with no #ifdef
	E6018 = 6018 // lex.go  ERROR:
	E6019 = 6019 // lex.go  #repeat within a #repeat
	E6020 = 6020 // lex.go  #repeat: invalid count:
	E6021 = 6021 // lex.go  unknown directive: #
)

// 7xxx  internal invariant
const (
	E7001 = 7001 // grammar.y  lex missing scope
	E7002 = 7002 // grammar.y  Missing lexer!
	E7003 = 7003 // grammar.y  print is an internal LL function
	E7004 = 7004 // optimize-autoinline.go  $inline function %s() could not be inlined at this call site: %s
	E7005 = 7005 // optimize-check.go  Missing lex in %T
	E7006 = 7006 // optimize-check.go  Missing scope in %T
	E7007 = 7007 // optimize-check.go  %s: nil node
	E7008 = 7008 // optimize-check.go  unexpanded switch
	E7009 = 7009 // optimize-check.go  unexpanded slice
	E7010 = 7010 // optimize-check.go  Function %s has no source
	E7011 = 7011 // optimize-check.go  Failed to find source for %v
	E7012 = 7012 // optimize-check.go  %d: %T s has no lexor
	E7013 = 7013 // optimize-check.go  %s parameter %d is nil
	E7014 = 7014 // optimize-check.go  %s function parameter %d is nil
	E7015 = 7015 // optimize-elide.go  Label %s not in a block
	E7016 = 7016 // optimize-expand.go  switch parent is of type %T
	E7017 = 7017 // optimize-expand.go  failed to replace slice
	E7018 = 7018 // optimize-expand.go  failed to replace slice
	E7019 = 7019 // optimize-expand.go  failed to replace if l2r
	E7020 = 7020 // optimize-expand.go  failed to replace pure-and if
	E7021 = 7021 // optimize-nofold.go  internal error: %d $no_fold barrier(s) were bypassed during
	E7022 = 7022 // optimize-simplify.go  %T not in a *Block
	E7023 = 7023 // optimize-states.go  internal error: could not shield state %s
	E7024 = 7024 // optimize-sweep.go  Unable to find jump target %s
	E7025 = 7025 // optimize-tailrec.go  tail-recursion: could not splice replacement
	E7026 = 7026 // optimize-vars.go  internal error: statement not in the block
	E7027 = 7027 // optimize-vars.go  Eliding type %T
	E7028 = 7028 // scope.go  %s:%d:%d: %v added twice\\n%#v\\n%#v
	E7029 = 7029 // types.go  could not find type of slice
	E7030 = 7030 // types.go  %s
	E7031 = 7031 // types.go  cannot slice type %v
	E7032 = 7032 // types.go  No expressions!
	E7033 = 7033 // types.go  No expressions!
	E7034 = 7034 // types.go  No expressions!
	E7035 = 7035 // types_util.go  Replace %T, %T (%v) failed\\n%v
	E7036 = 7036 // types_util.go  No type for %T
	E7037 = 7037 // types_util.go  X Cannot slice %T %v\\n
	E7038 = 7038 // types_util.go  internal error: cannot slice %T\\n
	E7039 = 7039 // types_util.go  No type for %s
	E7040 = 7040 // types_util.go  No type for %T %s
	E7041 = 7041 // types_util.go  cannot slice %v
	E7042 = 7042 // lslparse.go  panic while re-checking generated code: %v
	E7043 = 7043 // lslparse.go  source attribution failed, so the position ...
	E7044 = 7044 // optimize.go  optimizer loop %d did not converge after %d iterations over %s
	E7045 = 7045 // optimize-check.go  %T %q has parent %T, but is in %T
	// E7046 (E2001 until 2026-12-16) is an internal assertion: CheckReturnTypes
	// re-validates returns after the lowerings, and BasicChecks owns the
	// source-level version (E3004).
	E7046 = 7046 // optimize-check.go  internal error: a lowering gave %s() a %v return, declared %v
	E7047 = 7047 // optimize-sealed.go  internal error: the optimizer broke the `${ }$` barrier: ...
	E7048 = 7048 // intmulfloat.go  internal error: the optimizer made %s use the value of integer *= float, which SL does not run
)

// 90xx  lexical
const (
	E9001 = 9001 // lex.go  too many errors
	E9002 = 9002 // lex.go  %v
	E9003 = 9003 // lex.go  %s: include not found
)

// 91xx  math
const (
	E9101 = 9101 // optimize-math.go  divide by 0
	E9102 = 9102 // optimize-math.go  divide by 0
)

// 92xx  warnings
//
// RESERVED for warnings, which are spelled with a leading W.  No E92xx may ever
// exist and no W may live outside 9200-9299, so the block is a PARTITION: the
// number alone says which kind of diagnostic it is, and there can never be an
// E9201/W9201 pair to confuse.  TestDiagnosticCodes enforces both halves, and
// diagName relies on them to pick the letter.
//
// Warnings are numbered for the reason errors are: a warning is a judgement
// about the user's program that they may need to look up, argue with or
// suppress, and byte-identical prose gives a test no way to name the site it
// means.  Comments (yyLex.Commentf) are deliberately NOT numbered; see there.
const (
	W9200 = 9200 // optimize-autoinline.go  $inline %s() puts a state change inside %s(), which now ends there
	W9201 = 9201 // optimize-check.go  %s  -- the text of a $warn directive that survived elision
	W9202 = 9202 // optimize-deprecated.go  %s is deprecated (%s): marked by a $deprecated declaration in this script
	W9203 = 9203 // optimize-deprecated.go  %s is deprecated (%s): use %s instead / ... names no replacement
	W9204 = 9204 // optimize-stateafter.go  code after this call to %s() still runs: a state change inside ...
	W9205 = 9205 // lex.go  string literal holds a raw 0x%02X (%s) byte -- invisible in an editor
	W9206 = 9206 // lex.go  string literal holds a backslash before a raw 0x%02X (%s) byte
	W9207 = 9207 // optimize-params.go  %s() never reads its parameter %s, so it is not emitted
	W9208 = 9208 // optimize-labels.go  this $break is in a $switch case, so it leaves the enclosing loop
	W9209 = 9209 // pp-source.go  --pp: #include / #import is not written back
	W9210 = 9210 // pp-source.go  --pp: #define is not written back; each macro is substituted
	W9211 = 9211 // pp-source.go  --pp: #ifdef / #ifndef / #else / #endif is not written back
	W9212 = 9212 // pp-source.go  --pp: #repeat is not written back
	W9213 = 9213 // pp-source.go  --pp: #pragma escapes follows code and is moved to the top
	W9214 = 9214 // intmulfloat.go  the value of integer *= float is used: SL compiles this, but %s then stops with "Invalid IL code" ...
	W9215 = 9215 // intmulfloat.go  %s returns the value of integer *= float, which SL hands back as NaN ...
)

// warnFirst and warnLast bound the block above.  TestDiagnosticCodes checks its
// own copy of these against these, so moving the block cannot leave the guard
// policing an empty range.
const (
	warnFirst = 9200
	warnLast  = 9299
)

// 9999  user-generated text
const (
	E9999 = 9999 // optimize-check.go  %s
)

// diagName spells a code the way its declaration does: W#### inside the
// reserved warning block, E#### everywhere else.  The reservation is what makes
// the number decisive, so nothing has to carry the kind alongside it.
func diagName(code int) string {
	if code >= warnFirst && code <= warnLast {
		return fmt.Sprintf("W%04d", code)
	}
	return fmt.Sprintf("E%04d", code)
}

// diagTrace enables the origin check: every code must come from exactly one
// place.  Off by default; the cost is a runtime.Caller per diagnostic.
//
// This is a BACKSTOP, not the primary check.  It only sees codes that actually
// fire, and a large fraction of diagnostics are never reached by the suite --
// that is the subject of the coverage sweep.  TestDiagnosticCodes reads the
// sources instead and therefore sees all of them.  The runtime check earns its
// place on the wrappers, where the code arrives in a variable and no static
// pass can attribute it.
var (
	diagTrace  = os.Getenv("ELSL_DIAG_TRACE") != ""
	diagMu     sync.Mutex
	diagOrigin = map[int]string{}
	diagClash  []string
)

// diagSeen records where a code was emitted from.  depth is 2 for an ordinary
// origin and 3 when a wrapper passed a negative code, meaning the real origin is
// its caller.
func diagSeen(code, depth int) {
	if !diagTrace {
		return
	}
	_, file, line, ok := runtime.Caller(depth)
	if !ok {
		return
	}
	at := fmt.Sprintf("%s:%d", filepath.Base(file), line)
	diagMu.Lock()
	defer diagMu.Unlock()
	if prev, seen := diagOrigin[code]; seen && prev != at {
		diagClash = append(diagClash,
			fmt.Sprintf("%s emitted from both %s and %s", diagName(code), prev, at))
		return
	}
	diagOrigin[code] = at
}

// DiagnosticClashes returns any code seen from more than one origin since the
// process started.  Empty unless ELSL_DIAG_TRACE is set.
func DiagnosticClashes() []string {
	diagMu.Lock()
	defer diagMu.Unlock()
	return append([]string(nil), diagClash...)
}
