package simulator

import (
	"github.com/quark-idlemind/elsl/script"
)

// execBlock executes all statements in a block, handling local labels for jumps.
func (s *Sim) execBlock(b *script.Block, env *Env) {
	if b == nil {
		return
	}
	stmts := b.Statements
	// Build label -> index map for this block
	labelIdx := make(map[string]int)
	for i, stmt := range stmts {
		if l, ok := unwrapStmt(stmt); ok {
			if lbl, ok := l.(*script.Label); ok {
				labelIdx[lbl.Name] = i
			}
		}
	}

	i := 0
	for i < len(stmts) {
		stmt := stmts[i]
		i++

		caught := false
		var jumpLabel string
		func() {
			defer func() {
				if r := recover(); r != nil {
					if js, ok := r.(jumpSignal); ok {
						caught = true
						jumpLabel = js.label
						return
					}
					panic(r)
				}
			}()
			s.execStmt(stmt, env)
		}()

		if caught {
			if idx, found := labelIdx[jumpLabel]; found {
				i = idx // re-execute from label (label itself is a no-op)
			} else {
				panic(jumpSignal{jumpLabel}) // propagate to outer block
			}
		}
	}
}

// unwrapStmt strips AStatement/LStatement wrappers, returns (inner, ok).
func unwrapStmt(stmt script.Statement) (script.Node, bool) {
	switch s := stmt.(type) {
	case *script.AStatement:
		if s.Node == nil {
			return nil, false
		}
		return s.Node, true
	case *script.LStatement:
		return s.Node, true
	default:
		return stmt, true
	}
}

// execStmt executes a single statement.
func (s *Sim) execStmt(stmt script.Statement, env *Env) {
	inner, ok := unwrapStmt(stmt)
	if !ok {
		return
	}
	switch n := inner.(type) {
	case *script.Block:
		s.execBlock(n, NewEnv(env))

	case *script.EmptyStatement, *script.NoStatement:
		// nothing

	case *script.VariableDecl:
		if n.IsElided() {
			return
		}
		var v Value
		if n.Value != nil {
			v = s.eval(n.Value, env)
		} else {
			v = ZeroValue(n.Type)
		}
		v = coerce(v, Kind(n.Type))
		env.Define(n.Name, v)

	case *script.If:
		cond := s.eval(n.Expr, env)
		if cond.IsTrue() {
			s.execNode(n.Body, env)
		} else if n.Else != nil {
			s.execNode(n.Else, env)
		}

	case *script.While:
		for {
			cond := s.eval(n.Expr, env)
			if !cond.IsTrue() {
				break
			}
			s.execNode(n.Body, env)
		}

	case *script.Do:
		for {
			s.execNode(n.Body, env)
			cond := s.eval(n.Expr, env)
			if !cond.IsTrue() {
				break
			}
		}

	case *script.For:
		loopEnv := NewEnv(env)
		if n.Expr1 != nil {
			s.eval(n.Expr1, loopEnv)
		}
		for {
			if n.Expr2 != nil {
				cond := s.eval(n.Expr2, loopEnv)
				if !cond.IsTrue() {
					break
				}
			}
			s.execNode(n.Body, loopEnv)
			if n.Expr3 != nil {
				s.eval(n.Expr3, loopEnv)
			}
		}

	case *script.Return:
		if n.Expr != nil {
			panic(returnSignal{s.eval(n.Expr, env)})
		}
		panic(returnSignal{})

	case *script.IReturn:
		panic(returnSignal{})

	case *script.Jump:
		panic(jumpSignal{n.Name})

	case *script.Label:
		// no-op; handled by execBlock's label map

	case *script.SwitchState:
		panic(stateSignal{n.Name})

	case *script.Function:
		// function definition at statement level -- register it
		s.funcs[n.Name] = n

	case *script.Const, *script.Consts, *script.Enum, *script.Init:
		// compile-time constructs; no runtime action

	case *script.Break:
		// optimized to Jump; handle as panic if somehow present
		panic(jumpSignal{n.Label})

	case *script.Continue:
		panic(jumpSignal{n.Label})

	default:
		// Expression statement
		if expr, ok := inner.(script.Expression); ok {
			s.eval(expr, env)
		}
	}
}

// execNode executes a node that may be a Block, AStatement, or other statement.
func (s *Sim) execNode(n script.Node, env *Env) {
	if n == nil {
		return
	}
	switch t := n.(type) {
	case *script.Block:
		s.execBlock(t, NewEnv(env))
	case script.Statement:
		s.execStmt(t, env)
	}
}
