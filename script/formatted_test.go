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
		i:    w.i,
	}
	return t.String()
}

func (w wanted) Cmp(t *token) bool {
	if t == nil {
		return false
	}
	return w.kind == t.kind &&
		w.err == t.err &&
		w.s == t.s &&
		w.i == t.i
}

func TestFormatted(t *testing.T) {
	for _, tt := range []struct {
		text string
		want []wanted
	}{
		{
			text: `%""`,
			want: []wanted{{kind: STRING_CONSTANT}},
		},
		{
			text: `%"a"`,
			want: []wanted{
				{kind: STRING_CONSTANT, s: "a"},
			},
		},
		{
			text: `%"%{b}"`,
			want: []wanted{
				{kind: STRING},
				{kind: '('},
				{kind: IDENTIFIER, s: "b"},
				{kind: ')'},
			},
		},
		{
			text: `%"a%{b}"`,
			want: []wanted{
				{kind: '('},
				{kind: STRING_CONSTANT, s: "a"},
				{kind: '+'},
				{kind: STRING},
				{kind: '('},
				{kind: IDENTIFIER, s: "b"},
				{kind: ')'},
				{kind: ')'},
			},
		},
		{
			text: `%"%{b}c"`,
			want: []wanted{
				{kind: '('},
				{kind: STRING},
				{kind: '('},
				{kind: IDENTIFIER, s: "b"},
				{kind: ')'},
				{kind: '+'},
				{kind: STRING_CONSTANT, s: "c"},
				{kind: ')'},
			},
		},
		{
			text: `%"a%{b}c"`,
			want: []wanted{
				{kind: '('},
				{kind: STRING_CONSTANT, s: "a"},
				{kind: '+'},
				{kind: STRING},
				{kind: '('},
				{kind: IDENTIFIER, s: "b"},
				{kind: ')'},
				{kind: '+'},
				{kind: STRING_CONSTANT, s: "c"},
				{kind: ')'},
			},
		},
		{
			text: `%"a%{10*b}c"`,
			want: []wanted{
				{kind: '('},
				{kind: STRING_CONSTANT, s: "a"},
				{kind: '+'},
				{kind: STRING},
				{kind: '('},
				{kind: integer, i: 10},
				{kind: '*'},
				{kind: IDENTIFIER, s: "b"},
				{kind: ')'},
				{kind: '+'},
				{kind: STRING_CONSTANT, s: "c"},
				{kind: ')'},
			},
		},
		{
			text: `%"a%{10*b}%{llOwnerSay("something")}c""`,
			want: []wanted{
				{kind: '('},
				{kind: STRING_CONSTANT, s: "a"},
				{kind: '+'},
				{kind: STRING},
				{kind: '('},
				{kind: integer, i: 10},
				{kind: '*'},
				{kind: IDENTIFIER, s: "b"},
				{kind: ')'},
				{kind: '+'},
				{kind: STRING},
				{kind: '('},
				{kind: IDENTIFIER, s: "llOwnerSay"},
				{kind: '('},
				{kind: STRING_CONSTANT, s: "something"},
				{kind: ')'},
				{kind: ')'},
				{kind: '+'},
				{kind: STRING_CONSTANT, s: "c"},
				{kind: ')'},
			},
		},
		{
			text: `
			%"a%{"`,
			want: []wanted{
				{err: `unterminated string`},
			},
		},
		{
			text: `
			%"a%{""`,
			want: []wanted{
				{err: `unclosed format string: "%{\"\""`},
			},
		},
		{
			text: `%"a{"`,
			want: []wanted{
				{kind: STRING_CONSTANT, s: "a{"},
			},
		},
		{
			text: `%"a%{%"str"}b"`,
			want: []wanted{
				{err: `format strings do not nest`},
			},
		},
		{
			text: `%"%{}" +`,
			want: []wanted{
				{kind: STRING_CONSTANT},
				{kind: '+'},
			},
		},
	} {
		t.Run(tt.text, func(t *testing.T) {
			var x yyLex
			x.input.path = "testpath"
			x.data = []byte(tt.text)
			for i, want := range tt.want {
				got := x.nextToken()
				if !want.Cmp(got) {
					t.Errorf("#%d got/want:\n%v\n---\n%v", i, got, want)
				}
			}
		})
	}
}
