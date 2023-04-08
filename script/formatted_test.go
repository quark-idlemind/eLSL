package script

import (
	"testing"
)

type wanted struct {
	kind int
	err  string
	s    string
	i    int
}

func (w wanted) String() string {
	t := token{
		kind: w.kind,
		err:  w.err,
		s:    w.s,
	}
	return t.String()
}

func (w wanted) Cmp(t *token) bool {
	return w.kind == t.kind &&
		w.err == t.err &&
		w.s == t.s &&
		w.i == t.i
}

func TestFormatted(t *testing.T) {
	mult := wanted{kind: '*'}
	plus := wanted{kind: '+'}
	openp := wanted{kind: '('}
	closep := wanted{kind: ')'}
	str := wanted{kind: STRING}
	constA := wanted{kind: STRING_CONSTANT, s: "a"}
	identB := wanted{kind: IDENTIFIER, s: `b`}
	constC := wanted{kind: STRING_CONSTANT, s: "c"}
	int10 := wanted{kind: integer, i: 10}

	for _, tt := range []struct {
		text string
		want []wanted
	}{
		{
			text: ``,
			want: []wanted{{kind: STRING_CONSTANT}},
		},
		{
			text: `a`,
			want: []wanted{
				constA,
			},
		},
		{
			text: `%{b}`,
			want: []wanted{
				str,
				openp,
				identB,
				closep,
			},
		},
		{
			text: `a%{b}`,
			want: []wanted{
				openp,
				constA,
				plus,
				str,
				openp,
				identB,
				closep,
				closep,
			},
		},
		{
			text: `%{b}c`,
			want: []wanted{
				openp,
				str,
				openp,
				identB,
				closep,
				plus,
				constC,
				closep,
			},
		},
		{
			text: `a%{b}c`,
			want: []wanted{
				openp,
				constA,
				plus,
				str,
				openp,
				identB,
				closep,
				plus,
				constC,
				closep,
			},
		},
		{
			text: `a%{10*b}c`,
			want: []wanted{
				openp,
				constA,
				plus,
				str,
				openp,
				int10,
				mult,
				identB,
				closep,
				plus,
				constC,
				closep,
			},
		},
		{
			text: `a%{10*b}%{llOwnerSay("string")}c`,
			want: []wanted{
				openp,
				constA,
				plus,
				str,
				openp,
				int10,
				mult,
				identB,
				closep,
				plus,
				str,
				openp,
				{kind: IDENTIFIER, s: "llOwnerSay"},
				openp,
				{kind: STRING_CONSTANT, s: "string"},
				closep,
				closep,
				plus,
				constC,
				closep,
			},
		},
		{
			text: `a%{`,
			want: []wanted{
				{err: `unclosed format string: "a%{"`},
			},
		},
		{
			text: `a{`,
			want: []wanted{
				{kind: STRING_CONSTANT, s: "a{"},
			},
		},
		{
			text: `a%{%"str"}b`,
			want: []wanted{
				{err: `format strings do not nest: "a%{%\"str\"}b"`},
			},
		},
	} {
		t.Run(tt.text, func(t *testing.T) {
			var x yyLex
			x.input.path = "testpath"
			x.data = []byte("but wait, there is more!")
			x.parseFormattedString(&token{
				col:  17,
				line: 100,
				path: "formatted_string",
				kind: FORMATTED_STRING,
				s:    tt.text,
			})
			for i, tok := range x.pushedTokens {
				if i < len(tt.want) {
					w := tt.want[i]
					if !w.Cmp(tok) {
						t.Errorf("#%d:\n%v\n%v", i, tok, w)

					}
				} else {
					t.Errorf("extra: %v\n", tok)
				}
			}
			if got, want := len(x.pushedTokens), len(tt.want); got != want {
				t.Errorf("got %d tokens, want %d", got, want)
			}
		})
	}
}
