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

const (
	// ENone marks a diagnostic with no code: goyacc's own syntax errors,
	// which come from one generated site and are deliberately exempt.
	ENone = 0
)

// 0xxx  syntax / grammar
const (
	E0001 = 1  // grammar.y:594  invalid idempotent type: %q
	E0002 = 2  // grammar.y:828  $event is not allowed in a stencil body
	E0003 = 3  // grammar.y:837  $event is not allowed in a stencil body
	E0004 = 4  // grammar.y:865  $getPrimNames is not allowed in a stencil body
	E0005 = 5  // grammar.y:1142  expecting a statement
	E0006 = 6  // grammar.y:1157  expecting a statement
	E0007 = 7  // grammar.y:1194  must be a single statement
	E0008 = 8  // grammar.y:1690  consts must be constants: %T
	E0009 = 9  // grammar.y:1704  consts must be constants: %T
	E0010 = 10 // grammar.y:1744  enums must be constant integers
	E0011 = 11 // grammar.y:1857  stencil formals must be marked members (.%s)
	E0012 = 12 // grammar.y:1865  stencil formals must be marked members (.%s)
	E0013 = 13 // grammar.y:1889  struct fields cannot be of type list
	E0014 = 14 // grammar.y:1897  struct fields cannot be of type list
	E0015 = 15 // grammar.y:2928  $len takes exactly 1 argument
	E0016 = 16 // grammar.y:3057  lists must not contain lists
	E0017 = 17 // grammar.y:3131  invalid type %v in %s.%s\\n
	E0018 = 18 // grammar.y:3136  vector element must be x, y, or z, not %s
	E0019 = 19 // grammar.y:3152  rotation element must be x, y, z, or s, not %s
	E0020 = 20 // grammar.y:3181  invalid type %v in %s.%s\\n
)

// 1xxx  names & scope
const (
	E1001 = 1001 // grammar.y:1316  $reference: unknown identifier %s
	E1002 = 1002 // grammar.y:1844  duplicate stencil formal %s
	E1003 = 1003 // grammar.y:1902  duplicate field name %s in struct
	E1004 = 1004 // optimize-check.go:86  %s: not a variable, is %T %v
	E1005 = 1005 // optimize-check.go:93  %s: undefined
	E1006 = 1006 // optimize-check.go:815  %s: undefined
	E1007 = 1007 // optimize-check.go:820  call of non-function %s
	E1008 = 1008 // optimize-check.go:844  %s: undefined
	E1009 = 1009 // optimize-check.go:849  call of non-function %s
	E1010 = 1010 // optimize-const.go:259  multiple declarations of state %s
	E1011 = 1011 // optimize-expand-struct.go:23  %s: undefined
	E1012 = 1012 // optimize-expand-struct.go:90  %s: undefined
	E1013 = 1013 // optimize-expand-struct.go:108  %s has no member .%s
	E1014 = 1014 // optimize-expand-struct.go:124  %s is a function; it must be called
	E1015 = 1015 // optimize-expand-struct.go:126  %s: not a variable, is %T
	E1016 = 1016 // optimize-expand-struct.go:130  %s: not a variable %v
	E1017 = 1017 // optimize-expand-struct.go:133  %s: not a variable, is %T %v
	E1018 = 1018 // optimize-expand.go:18  %s already aliased
	E1019 = 1019 // optimize-expand.go:76  $noSideEffect: unknown identifier %s
	E1020 = 1020 // optimize-expand.go:83  $hasSideEffect: unknown identifier %s
	E1021 = 1021 // optimize-expand.go:95  $deprecated: unknown identifier %s
	E1022 = 1022 // optimize-expand.go:102  $reference: unknown identifier %s
	E1023 = 1023 // optimize-expand.go:109  $idempotent: unknown identifier %s
	E1024 = 1024 // optimize-labels.go:92  duplicate label %s in one event or function
	E1025 = 1025 // optimize-states.go:76  state %s is not defined
	E1026 = 1026 // optimize-stencil.go:90  %s is a stencil instance; it cannot be redeclared
	E1027 = 1027 // optimize-stencil.go:94  %s is a stencil instance; it cannot be redeclared
	E1028 = 1028 // optimize-stencil.go:98  %s is a stencil instance; it cannot be a label
	E1029 = 1029 // optimize-stencil.go:102  %s is a stencil instance, not a variable
	E1030 = 1030 // optimize-stencil.go:106  %s is a stencil instance, not a function
	E1031 = 1031 // optimize-stencil.go:112  %s has no member %s
	E1032 = 1032 // optimize-stencil.go:114  %s is not a function
	E1033 = 1033 // optimize-stencil.go:156  stencil member %s redeclares the formal of the same name
	E1034 = 1034 // optimize-stencil.go:216  stencil %s has no member %s
	E1035 = 1035 // optimize-stencil.go:220  stencil %s has no member %s
	E1036 = 1036 // optimize-stencil.go:304  cannot instantiate %s as %s: %s is already declared%s
	E1037 = 1037 // optimize-types.go:12  %s: undefined
	E1038 = 1038 // optimize-types.go:17  call of non-function %s
	E1039 = 1039 // optimize-types.go:28  unknown event %s
	E1040 = 1040 // scope.go:425  const %s changed value from %v to %v%s
	E1041 = 1041 // scope.go:428  const %s changed value from %v to %v %T
	E1042 = 1042 // scope.go:431  %s: reserved word
	E1043 = 1043 // scope.go:433  redeclaration of %v %s%s
	E1044 = 1044 // scope.go:435  redeclaration of %v %s as %v %s%s
	E1045 = 1045 // scope.go:469  %s: reserved word
	E1046 = 1046 // scope.go:471  redeclaration of state %s%s
	E1047 = 1047 // scope.go:473  redeclaration of %s%s
	E1048 = 1048 // scope.go:486  redeclaration of %v %s as %v %s%s
	E1049 = 1049 // scope.go:492  redeclaration of %v %s as %v %s()%s
	E1050 = 1050 // scope.go:536  redeclaration of event %s with different signature
	E1051 = 1051 // scope.go:624  %s: undefined
	E1052 = 1052 // scope.go:641  %s: not a variable %v
	E1053 = 1053 // scope.go:646  %s: not a variable, is %T %v
	E1054 = 1054 // types.go:1984  %s: not a variable, is %T %v
)

// 2xxx  types
const (
	E2001 = 2001 // optimize-check.go:364  %s: return type is %v, got %v
	E2002 = 2002 // optimize-check.go:824  %s takes %d parameters, passed %d
	E2003 = 2003 // optimize-check.go:863  %s parameter `%v %s' passed %v %v
	E2004 = 2004 // optimize-check.go:870  %v initialized with %v: type mismatch
	E2005 = 2005 // optimize-check.go:897  %v %v %v: invalid type combination\\n%v
	E2006 = 2006 // optimize-expand-struct.go:156  invalid type %v in %s.%s
	E2007 = 2007 // optimize-expand-struct.go:166  invalid type %v in %s.%s
	E2008 = 2008 // optimize-types.go:22  %s takes %d parameters, passed %d
	E2009 = 2009 // optimize-types.go:33  invalid event %s
	E2010 = 2010 // optimize-types.go:38  event %s requires %d parameters, got %d
	E2011 = 2011 // optimize-types.go:44  %s parameter `%v %s' passed %v
	E2012 = 2012 // types.go:491  Unuspported type %v
	E2013 = 2013 // types.go:2504  indicies must be integers, not %v (%v)
	E2014 = 2014 // types.go:2508  indicies must be integers, not %v (%v)
	E2015 = 2015 // types.go:2526  invalid member assignment: %v
	E2016 = 2016 // types.go:2529  invalid string assignment: %v
	E2017 = 2017 // types.go:2544  list slice assignment index has potential side effects; hoist it t...
	E2018 = 2018 // types.go:2614  invalid member assignment: %v
	E2019 = 2019 // types.go:2628  only a single index value allowed %v[%v:%v]
	E2020 = 2020 // types.go:2680  string slice assignment index has potential side effects; hoist it...
	E2021 = 2021 // types.go:2729  unexpected slice combination of %v and %v
	E2022 = 2022 // types.go:2879  default statement in ifSwitch
	E2023 = 2023 // types_util.go:302  indicies must be integers: %v
	E2024 = 2024 // types_util.go:307  indicies must be integers: %v
	E2025 = 2025 // types_util.go:319  index out of range
	E2026 = 2026 // types_util.go:323  index out of order
	E2027 = 2027 // types_util.go:624  index out of range
	E2028 = 2028 // types_util.go:628  index out of order
	E2029 = 2029 // types_util.go:997  slices must be of type string or list
	E2030 = 2030 // types_util.go:1028  can only assign to list or string slice
)

// 3xxx  semantic / control flow
const (
	E3001 = 3001 // optimize-check.go:60  %s := %v may not be used as an expression
	E3002 = 3002 // optimize-check.go:121  void expression %T %v
	E3003 = 3003 // optimize-check.go:126  event handler %s has a %v return
	E3004 = 3004 // optimize-check.go:129  %v %s() has %v return
	E3005 = 3005 // optimize-check.go:148  two default cases
	E3006 = 3006 // optimize-check.go:322  %s: missing return statement
	E3007 = 3007 // optimize-check.go:476  %s not assigned constant value
	E3008 = 3008 // optimize-check.go:773  implicit conversion of %v to string is an eLSL extension:
	E3009 = 3009 // optimize-check.go:883  cannot assign to a constant
	E3010 = 3010 // optimize-check.go:901  cannot %s a constant
	E3011 = 3011 // optimize-check.go:906  cannot %s a constant
	E3012 = 3012 // optimize-expand-struct.go:143  vector element must be x, y, or z, not %s
	E3013 = 3013 // optimize-expand-struct.go:148  rotation element must be x, y, z, or s, not %s
	E3014 = 3014 // optimize-init.go:264  global initializer for %s reads %s, which is declared later; move ...
	E3015 = 3015 // optimize-init.go:298  global initializer for %s is part of a dependency cycle
	E3016 = 3016 // optimize-labels.go:98  jump target %s not found in this or an enclosing scope
	E3017 = 3017 // optimize-labels.go:102  jump target %s is not a label
	E3018 = 3018 // optimize-rewrite.go:594  %v with a %v operand is an eLSL extension:
	E3019 = 3019 // optimize-rewrite.go:921  %s called with constant %v
	E3020 = 3020 // optimize-rewrite.go:954  %s called with constant %v
	E3021 = 3021 // optimize-rewrite.go:978  %s called with constant %v
	E3022 = 3022 // scope.go:455  consts must be constants
	E3023 = 3023 // optimize-init.go:59  a $init block cannot return a value (%v); a plain `return;` l...
)

// 4xxx  eLSL features
const (
	E4001 = 4001 // optimize-autoinline.go:159  $inline function %s() is recursive and cannot be inlined
	E4002 = 4002 // optimize-check.go:106  $return in event handler %s: $return is only valid in a void $inli...
	E4003 = 4003 // optimize-check.go:108  $return in non-inlined function %s(): $return is only valid in a v...
	E4004 = 4004 // optimize-check.go:110  $return in value-returning $inline function %s() (returns %v): $re...
	E4005 = 4005 // optimize-check.go:140  $returnSwitch is not valid in a value-returning function; use $swi...
	E4006 = 4006 // optimize-check.go:439  $error requires optimization; it cannot be used under #pragma no-o...
	E4007 = 4007 // optimize-continue.go:49  $continue not in for, do, or while
	E4008 = 4008 // optimize-expand-struct.go:28  %s: not a struct array variable
	E4009 = 4009 // optimize-expand-struct.go:233  $struct literal without type name
	E4010 = 4010 // optimize-expand-struct.go:297  unknown struct type %q
	E4011 = 4011 // optimize-expand-struct.go:322  struct array initializer must contain struct literals
	E4012 = 4012 // optimize-expand-struct.go:329  struct type mismatch: expected %q, got %q
	E4013 = 4013 // optimize-expand-struct.go:354  struct type mismatch: expected %q, got %q
	E4014 = 4014 // optimize-expand-struct.go:376  unknown struct type %q
	E4015 = 4015 // optimize-expand-struct.go:392  struct %s has no field %q
	E4016 = 4016 // optimize-expand-struct.go:631  unknown struct type %q
	E4017 = 4017 // optimize-expand-struct.go:634  struct %s has no field %q
	E4018 = 4018 // optimize-expand-struct.go:643  use var[i].%s for array struct %s
	E4019 = 4019 // optimize-expand-struct.go:664  unknown struct type %q
	E4020 = 4020 // optimize-expand-struct.go:667  struct %s has no field %q
	E4021 = 4021 // optimize-expand-struct.go:678  struct array index with side effects: hoist `%v` into a local vari...
	E4022 = 4022 // optimize-expand-struct.go:728  struct array index with side effects: hoist `%v` into a local vari...
	E4023 = 4023 // optimize-expand-struct.go:793  range assignment to a struct array (`%v[i:j] = ...`) is not suppor...
	E4024 = 4024 // optimize-expand-struct.go:801  struct-array element assignment `%v[i] = ...` requires a single %q...
	E4025 = 4025 // optimize-expand-struct.go:808  struct array index with side effects: hoist `%v` into a local vari...
	E4026 = 4026 // optimize-expand-struct.go:839  struct array index with side effects: hoist `%v` into a local vari...
	E4027 = 4027 // optimize-expand-struct.go:1079  unknown struct type %q
	E4028 = 4028 // optimize-expand-struct.go:1082  struct %s has no field %q
	E4029 = 4029 // optimize-expand-struct.go:1125  $find index target must be `integer`, got `%v`
	E4030 = 4030 // optimize-expand-struct.go:1130  $find entry target must be `$struct %s *` or `list`, got `$struct ...
	E4031 = 4031 // optimize-expand-struct.go:1146  unknown struct type %q
	E4032 = 4032 // optimize-expand-struct.go:1149  struct %s has no field %q
	E4033 = 4033 // optimize-expand-struct.go:1157  $find two-target statement must appear in a block
	E4034 = 4034 // optimize-expand.go:144  $char requires 1 parameter
	E4035 = 4035 // optimize-expand.go:149  $char requires an integer constant
	E4036 = 4036 // optimize-expand.go:195  $len requires 1 parameter
	E4037 = 4037 // optimize-expand.go:267  $len %T does not support type %d
	E4038 = 4038 // optimize-init.go:325  $init for unknown function %s
	E4039 = 4039 // optimize-init.go:330  $init for non-function function %s
	E4040 = 4040 // optimize-labels.go:441  $break not in for, do, while, or $switch
	E4041 = 4041 // optimize-states.go:80  state %s: a global function may not change state here -- SL accept...
	E4042 = 4042 // optimize-stencil.go:46  %s is not a stencil declared above this instantiation
	E4043 = 4043 // optimize-stencil.go:160  default for stencil formal %s must be a constant
	E4044 = 4044 // optimize-stencil.go:172  unmarked declaration %s in a stencil body (members are declared as...
	E4045 = 4045 // optimize-stencil.go:176  unmarked function %s in a stencil body (members are declared as .%...
	E4046 = 4046 // optimize-stencil.go:180  unmarked $const %s in a stencil body (members are declared as .%s)
	E4047 = 4047 // optimize-stencil.go:184  a stencil may not declare another stencil
	E4048 = 4048 // optimize-stencil.go:186  a stencil may not instantiate a stencil
	E4049 = 4049 // optimize-stencil.go:188  %T is not allowed in a stencil body
	E4050 = 4050 // optimize-stencil.go:200  a function parameter cannot be a stencil member: %s
	E4051 = 4051 // optimize-stencil.go:204  a local variable cannot be a stencil member: %s
	E4052 = 4052 // optimize-stencil.go:208  a label cannot be a stencil member: %s
	E4053 = 4053 // optimize-stencil.go:212  a jump target cannot be a stencil member: %s
	E4054 = 4054 // optimize-stencil.go:225  cannot assign to stencil formal %s (formals are constants)
	E4055 = 4055 // optimize-stencil.go:231  cannot assign to stencil formal %s (formals are constants)
	E4056 = 4056 // optimize-stencil.go:236  cannot assign to stencil formal %s (formals are constants)
	E4057 = 4057 // optimize-stencil.go:314  too many arguments for stencil %s (%d formals)
	E4058 = 4058 // optimize-stencil.go:323  stencil argument for %s must be a constant
	E4059 = 4059 // optimize-stencil.go:329  missing argument for stencil formal %s of %s
	E4060 = 4060 // optimize-stencil.go:332  stencil formal %s is %v; the argument is %v
	E4061 = 4061 // optimize-used.go:54  $used(%s): no such user function
	E4062 = 4062 // types.go:2008  %s over struct array %q takes no stride or start index; write %s(%...
	E4063 = 4063 // optimize-init.go:63  $return in a $init block: $return is only valid in a void $inl...
	E4064 = 4064 // optimize-init.go:70  $returnSwitch in a $init block: each case returns from state_...
)

// 5xxx  standard-mode restriction
const (
	E5001 = 5001 // grammar.y:638  multiple variable declarations not allowed in standard mode
	E5002 = 5002 // grammar.y:679  computed global initializer not allowed in standard mode
	E5003 = 5003 // grammar.y:733  slice operations not allowed in standard mode
	E5004 = 5004 // grammar.y:1071  %% event prefix not allowed in standard mode
	E5005 = 5005 // grammar.y:1265  name: label not allowed in standard mode
	E5006 = 5006 // grammar.y:1391  if without parentheses not allowed in standard mode
	E5007 = 5007 // grammar.y:1403  if without parentheses not allowed in standard mode
	E5008 = 5008 // grammar.y:1471  for() not allowed in standard mode
	E5009 = 5009 // grammar.y:1483  for(expr) not allowed in standard mode
	E5010 = 5010 // grammar.y:2168  multiple variable declarations not allowed in standard mode
	E5011 = 5011 // grammar.y:2465  slice operations not allowed in standard mode
	E5012 = 5012 // grammar.y:2548  &= not allowed in standard mode
	E5013 = 5013 // grammar.y:2566  |= not allowed in standard mode
	E5014 = 5014 // grammar.y:2584  ^= not allowed in standard mode
	E5015 = 5015 // grammar.y:2602  <<= not allowed in standard mode
	E5016 = 5016 // grammar.y:2620  >>= not allowed in standard mode
	E5017 = 5017 // grammar.y:2810  slice operations not allowed in standard mode
	E5018 = 5018 // grammar.y:2859  typename(expression) cast not allowed in standard mode
	E5019 = 5019 // grammar.y:2884  $no_fold not allowed in standard mode
	E5020 = 5020 // grammar.y:2940  $used not allowed in standard mode
	E5021 = 5021 // grammar.y:2974  slice operations not allowed in standard mode
	E5022 = 5022 // grammar.y:2988  slice operations not allowed in standard mode
)

// 6xxx  preprocessor / directive
const (
	E6001 = 6001 // lex.go:1310  #repeat missing #endrepeat
	E6002 = 6002 // lex.go:2251  Unknown pragma:
	E6003 = 6003 // lex.go:2269  invalid #path
	E6004 = 6004 // lex.go:2277  invalid #line line number
	E6005 = 6005 // lex.go:2287  invalid #include path
	E6006 = 6006 // lex.go:2297  invalid #import path
	E6007 = 6007 // lex.go:2307  #define requires a name
	E6008 = 6008 // lex.go:2311  #define
	E6009 = 6009 // lex.go:2315  #define
	E6010 = 6010 // lex.go:2320  #define
	E6011 = 6011 // lex.go:2325  redefined
	E6012 = 6012 // lex.go:2339  Usage: #undef NAME
	E6013 = 6013 // lex.go:2343  #undef
	E6014 = 6014 // lex.go:2354  #ifdef requires a name
	E6015 = 6015 // lex.go:2363  #else with no #ifdef
	E6016 = 6016 // lex.go:2367  #else already seen
	E6017 = 6017 // lex.go:2376  #endif with no #ifdef
	E6018 = 6018 // lex.go:2383  ERROR:
	E6019 = 6019 // lex.go:2387  #repeat within a #repeat
	E6020 = 6020 // lex.go:2393  #repeat: invalid count:
	E6021 = 6021 // lex.go:2403  unknown directive: #
)

// 7xxx  internal invariant
const (
	E7001 = 7001 // grammar.y:26  lex missing scope
	E7002 = 7002 // grammar.y:35  Missing lexer!
	E7003 = 7003 // grammar.y:3010  print is an internal LL function
	E7004 = 7004 // optimize-autoinline.go:311  $inline function %s() could not be inlined at this call site: %s
	E7005 = 7005 // optimize-check.go:29  Missing lex in %T
	E7006 = 7006 // optimize-check.go:32  Missing scope in %T
	E7007 = 7007 // optimize-check.go:97  %s: nil node
	E7008 = 7008 // optimize-check.go:176  unexpanded switch
	E7009 = 7009 // optimize-check.go:178  unexpanded slice
	E7010 = 7010 // optimize-check.go:297  Function %s has no source
	E7011 = 7011 // optimize-check.go:304  Failed to find source for %v
	E7012 = 7012 // optimize-check.go:808  %d: %T s has no lexor
	E7013 = 7013 // optimize-check.go:857  %s parameter %d is nil
	E7014 = 7014 // optimize-check.go:859  %s function parameter %d is nil
	E7015 = 7015 // optimize-elide.go:140  Label %s not in a block
	E7016 = 7016 // optimize-expand.go:284  switch parent is of type %T
	E7017 = 7017 // optimize-expand.go:294  failed to replace slice
	E7018 = 7018 // optimize-expand.go:504  failed to replace slice
	E7019 = 7019 // optimize-expand.go:524  failed to replace if l2r
	E7020 = 7020 // optimize-expand.go:561  failed to replace pure-and if
	E7021 = 7021 // optimize-nofold.go:121  internal error: %d $no_fold barrier(s) were bypassed during
	E7022 = 7022 // optimize-simplify.go:9  %T not in a *Block
	E7023 = 7023 // optimize-states.go:215  internal error: could not shield state %s
	E7024 = 7024 // optimize-sweep.go:314  Unable to find jump target %s
	E7025 = 7025 // optimize-tailrec.go:271  tail-recursion: could not splice replacement
	E7026 = 7026 // optimize-vars.go:133  internal error: statement not in the block
	E7027 = 7027 // optimize-vars.go:549  Eliding type %T
	E7028 = 7028 // scope.go:305  %s:%d:%d: %v added twice\\n%#v\\n%#v
	E7029 = 7029 // types.go:2466  could not find type of slice
	E7030 = 7030 // types.go:2491  %s
	E7031 = 7031 // types.go:2519  cannot slice type %v
	E7032 = 7032 // types.go:2935  No expressions!
	E7033 = 7033 // types.go:2943  No expressions!
	E7034 = 7034 // types.go:2955  No expressions!
	E7035 = 7035 // types_util.go:63  Replace %T, %T (%v) failed\\n%v
	E7036 = 7036 // types_util.go:977  No type for %T
	E7037 = 7037 // types_util.go:982  X Cannot slice %T %v\\n
	E7038 = 7038 // types_util.go:985  internal error: cannot slice %T\\n
	E7039 = 7039 // types_util.go:991  No type for %s
	E7040 = 7040 // types_util.go:1023  No type for %T %s
	E7041 = 7041 // types_util.go:1029  cannot slice %v
)

// 90xx  lexical
const (
	E9001 = 9001 // lex.go:863  too many errors
	E9002 = 9002 // lex.go:878  %v
	E9003 = 9003 // lex.go:2103  %s: include not found
)

// 91xx  math
const (
	E9101 = 9101 // optimize-math.go:874  divide by 0
	E9102 = 9102 // optimize-math.go:909  divide by 0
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
	W9200 = 9200 // optimize-autoinline.go:284  $inline %s() puts a state change inside %s(), which now ends there
	W9201 = 9201 // optimize-check.go:405  %s  -- the text of a $warn directive that survived elision
	W9202 = 9202 // optimize-deprecated.go:46  %s is deprecated (%s): marked by a $deprecated declaration in this script
	W9203 = 9203 // optimize-deprecated.go:48  %s is deprecated (%s): Second Life still compiles it, but ...
	W9204 = 9204 // optimize-stateafter.go:64  code after this call to %s() still runs: a state change inside ...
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
	E9999 = 9999 // optimize-check.go:377  %s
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
