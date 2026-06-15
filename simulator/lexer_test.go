package simulator

import (
	"bytes"
	"io"
	"testing"

	"github.com/infinera/gnmi/errdiff"
)

func TestGetString(t *testing.T) {
	for _, tt := range []struct {
		in   string
		want Token
	}{{
		in:   `abc"def`,
		want: Token{s: "abc"},
	}, {
		in:   `ghi`,
		want: Token{s: "ghi"},
	}, {
		in:   `jkl\"mno"xyz`,
		want: Token{s: "jkl\"mno"},
	}} {
		tt.want.quoted = true
		lex := &lexer{r: bytes.NewBuffer([]byte(tt.in))}
		ch := make(chan Token, 2)
		lex.getString('"', ch)
		got := <-ch
		if got != tt.want {
			t.Errorf("%s: got %v, want %v", tt.in, got, tt.want)
		}
	}
}

func TestParse(t *testing.T) {
	for _, tt := range []struct {
		in   string
		want []Token
	}{{
		in: `"Hello World" <1.0,2,3> big\ job ""`,
		want: []Token{
			{quoted: true, s: "Hello World"},
			{c: '<'},
			{s: "1.0"},
			{c: ','},
			{s: "2"},
			{c: ','},
			{s: "3"},
			{c: '>'},
			{s: "big job"},
			{quoted: true, s: ""},
		},
	}, {
		in: "hello\nworld",
		want: []Token{
			{s: "hello"},
			NewLine,
			{s: "world"},
		},
	}} {
		t.Run(tt.in, func(t *testing.T) {
			ch, cch := ParseBuf([]byte(tt.in))
			cch <- true
			for i, want := range tt.want {
				got := <-ch
				if got != want {
					t.Errorf("[%d]: got %v, want %v", i, got, want)
				}
				if got == NewLine {
					cch <- true
				}
			}
		})
	}
}

func TestAsString(t *testing.T) {
	for _, tt := range []struct {
		in   Token
		want string
		err  error
	}{{
		in:   Token{s: "hello"},
		want: "hello",
	}, {
		in:   Token{},
		want: "",
	}, {
		in:   Token{c: '<'},
		want: "<",
	}, {
		in:  Token{err: io.EOF},
		err: io.EOF,
	}} {
		got, err := tt.in.AsString()
		if s := errdiff.Check(err, tt.err); s != "" {
			t.Error(s)
			continue
		}
		if got != tt.want {
			t.Errorf("%v: got %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestAsInt(t *testing.T) {
	for _, tt := range []struct {
		in   Token
		want int
		err  any
	}{{
		in:  Token{s: "hello"},
		err: "invalid syntax",
	}, {
		in:  Token{c: '1'},
		err: "invalid integer",
	}, {
		in:  Token{s: "4.2"},
		err: "invalid syntax",
	}, {
		in:   Token{s: "123"},
		want: 123,
	}, {
		in:  Token{err: io.EOF},
		err: io.EOF,
	}} {
		got, err := tt.in.AsInt()
		if s := errdiff.Check(err, tt.err); s != "" {
			t.Error(s)
			continue
		}
		if got != tt.want {
			t.Errorf("%v: got %d, want %d", tt.in, got, tt.want)
		}
	}
}

func TestAsFloat(t *testing.T) {
	for _, tt := range []struct {
		in   Token
		want float32
		err  any
	}{{
		in:  Token{s: "hello"},
		err: "invalid syntax",
	}, {
		in:  Token{c: '1'},
		err: "invalid float",
	}, {
		in:   Token{s: "123"},
		want: 123,
	}, {
		in:   Token{s: "4.2"},
		want: 4.2,
	}, {
		in:  Token{err: io.EOF},
		err: io.EOF,
	}} {
		got, err := tt.in.AsFloat()
		if s := errdiff.Check(err, tt.err); s != "" {
			t.Error(s)
			continue
		}
		if got != tt.want {
			t.Errorf("%v: got %f, want %f", tt.in, got, tt.want)
		}
	}
}
