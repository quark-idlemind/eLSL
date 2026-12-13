package simulator

import "fmt"

// Env is a linked-list variable scope.
type Env struct {
	vars   map[string]*Value
	parent *Env
}

// NewEnv creates a new scope with the given parent.
func NewEnv(parent *Env) *Env {
	return &Env{vars: make(map[string]*Value), parent: parent}
}

// Define creates a new variable in the current scope.
func (e *Env) Define(name string, v Value) {
	cp := v
	e.vars[name] = &cp
}

// Forget removes name from this scope only, so lookups reach the enclosing
// scopes again.  A jump back above a local's declaration uses it: from the
// label to the declaration the name means the OUTER variable again.
func (e *Env) Forget(name string) {
	delete(e.vars, name)
}

// Set assigns to an existing variable anywhere in the scope chain,
// or creates it in the current scope if not found.
func (e *Env) Set(name string, v Value) {
	if ptr := e.find(name); ptr != nil {
		*ptr = v
		return
	}
	e.Define(name, v)
}

// Get retrieves a variable's value.
func (e *Env) Get(name string) (Value, bool) {
	if ptr := e.find(name); ptr != nil {
		return *ptr, true
	}
	return Value{}, false
}

// GetPtr returns a pointer to the variable for in-place mutation.
func (e *Env) GetPtr(name string) *Value {
	return e.find(name)
}

// MustGet retrieves a variable or panics.
func (e *Env) MustGet(name string) Value {
	v, ok := e.Get(name)
	if !ok {
		panic(fmt.Sprintf("undefined variable: %s", name))
	}
	return v
}

func (e *Env) find(name string) *Value {
	for env := e; env != nil; env = env.parent {
		if ptr, ok := env.vars[name]; ok {
			return ptr
		}
	}
	return nil
}
