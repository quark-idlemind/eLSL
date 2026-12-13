package script

// freshenInlineLocals gives every local declared in body -- a fresh clone of
// an inline callee's body -- its own *Source, and rebinds the clone's
// references to it.
//
// Clone copies a VariableDecl's and an LValue's Source pointer verbatim, so
// without this every inlined copy of a callee shares ONE Source per local with
// every other copy and with the callee itself.  Every pass that tracks
// variables keys on that Source (or its Uid), so the copies alias: -P
// merge-vars, merging the second copy's `t` into a slot, rewrote every LValue
// bound to that Source -- the FIRST copy's uses of its own `t` included --
// and left the first copy's declaration standing under its old name (C107).
//
// The new Source keeps the local's name and lives in a fresh scope minted
// under the old one, which is only there to give it a distinct Uid ({scope,
// name}).  No node's yy.scope points at it, so a lookup by name from inside
// the clone still finds what it found before.  One fresh scope per original
// scope keeps two same-named locals of DIFFERENT blocks distinct.
func freshenInlineLocals(body *Block) {
	fresh := map[*Source]*Source{}
	scopes := map[*Scope]*Scope{}
	body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		vd, ok := n.(*VariableDecl)
		if !ok || vd.Source == nil || vd.Source.IsParameter || vd.Source.Scope == nil {
			return true
		}
		old := vd.Source
		sc := scopes[old.Scope]
		if sc == nil {
			sc = old.Scope.lex.freshScope(old.Scope)
			scopes[old.Scope] = sc
		}
		src := sc.add(&vd.yy, vd.Type, vd.Name, vd, false)
		src.SideEffect = old.SideEffect
		src.Referenced = old.Referenced
		src.Idempotent = old.Idempotent
		fresh[old] = src
		return true
	})
	if len(fresh) == 0 {
		return
	}
	body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if lv, ok := n.(*LValue); ok && lv.Source != nil {
			if src := fresh[lv.Source]; src != nil {
				lv.Source = src
			}
		}
		return true
	})
}
