package script_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"testing"
)

// TestLayoutHasNoOtherWriters is the structural half, and the one that keeps
// the standing rule from the H1 race batch: a lex-time pragma must never change
// the layout.  The rule used to be about not writing package variables; now
// that the layout lives on the lexer, "do not write it" is the same rule and
// still not something the type system can say, so it is said here.
//
// Only three functions may assign to yyLex.layout: the two that configure a
// lexer before it reads anything, and FormatAttributed, which swaps the
// attribution layout in for one render and restores it by defer.  Anything
// else -- a pragma handler, an optimizer pass, a printer -- would make the
// layout change partway through a compile, which prints the first half of a
// script differently from the second.
//
// It also refuses a re-introduced package variable, which is how the layout
// got where it was.
func TestLayoutHasNoOtherWriters(t *testing.T) {
	allowed := map[string]bool{
		"applyConfig":      true, // from an LSLParse, before lexing
		"applyLexConfig":   true, // from the lexer of the compile being re-checked
		"FormatAttributed": true, // swap + deferred restore, one render
	}

	fset := token.NewFileSet()
	for _, name := range sourceFiles(t) {
		if filepath.Ext(name) != ".go" {
			continue // sourceFiles also returns grammar.y
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		// A package-level layout variable, back under one of its old names.
		for _, d := range f.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok || gd.Tok != token.VAR {
				continue
			}
			for _, sp := range gd.Specs {
				vs, ok := sp.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for _, id := range vs.Names {
					switch id.Name {
					case "Newline", "Space", "Indent", "lineDebug":
						t.Errorf("%s: package-level %s is back.  The emitted layout "+
							"belongs to the compile, not to the process (see emitLayout); "+
							"that variable is what `go test -race ./script` reported.",
							fset.Position(id.Pos()), id.Name)
					}
				}
			}
		}

		// An assignment to a lexer's layout from somewhere that may not.
		var fn string
		ast.Inspect(f, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.FuncDecl:
				fn = node.Name.Name
			case *ast.AssignStmt:
				for _, lhs := range node.Lhs {
					// Any selector chain with "layout" in it: `x.layout = ...`
					// and `x.layout.space = ...` are the same rule.
					sel, ok := lhs.(*ast.SelectorExpr)
					if !ok || allowed[fn] {
						continue
					}
					named := false
					for e := ast.Expr(sel); ; {
						s, ok := e.(*ast.SelectorExpr)
						if !ok {
							break
						}
						if s.Sel.Name == "layout" {
							named = true
						}
						e = s.X
					}
					if !named {
						continue
					}
					t.Errorf("%s: %s assigns to a lexer's layout.  Only applyConfig, "+
						"applyLexConfig and FormatAttributed may: a layout that changes "+
						"partway through a compile prints the first half of a script "+
						"differently from the second (see emitLayout).",
						fset.Position(sel.Pos()), fn)
				}
			}
			return true
		})
	}
}
