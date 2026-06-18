package simulator

import (
	"bytes"
	"fmt"
	"io"
	"strconv"
)

type Token struct {
	err    error
	quoted bool
	c      byte
	s      string
}

var eofToken = Token{err: io.EOF} // unused sentinel; renamed so the generated LSL EOF constant can exist
var NewLine = Token{c: '\n'}

func (t Token) String() string {
	if t.err != nil {
		return t.err.Error()
	}
	if t.c != 0 {
		return fmt.Sprintf("'%c'", t.c)
	}
	return fmt.Sprintf("%q", t.s)
}

func (t Token) AsString() (string, error) {
	if t.err != nil {
		return "", t.err
	}
	if t.c != 0 {
		return string(t.c), nil
	}
	return t.s, nil
}

func (t Token) AsInt() (int, error) {
	if t.err != nil {
		return 0, t.err
	}
	if t.c != 0 {
		return 0, fmt.Errorf("%c: invalid integer", t.c)
	}
	if t.quoted {
		return 0, fmt.Errorf("%s: invalid integer", t.s)
	}
	return strconv.Atoi(t.s)
}

func (t Token) AsFloat() (float32, error) {
	if t.err != nil {
		return 0, t.err
	}
	if t.c != 0 {
		return 0, fmt.Errorf("%c: invalid float", t.c)
	}
	if t.quoted {
		return 0, fmt.Errorf("%s: invalid float", t.s)
	}
	f, err := strconv.ParseFloat(t.s, 32)
	return float32(f), err
}

type lexer struct {
	r io.Reader
}

func ParseBuf(data []byte) (tokenChan <-chan Token, continueChan chan<- bool) {
	return Parse(bytes.NewBuffer(data))
}

// Parse parses input from r and sends tokens to tokenChan.  Parse will pause
// reading from r after sending a NewLine token to the tokenChan.  To continue
// processing the caller must send true to continueChan.  Sending false to
// continueChan will cause the tokenChan to be closed.
//
// Parse initially starts block so the caller must send true to continueChan.
func Parse(r io.Reader) (tokenChan <-chan Token, continueChan chan<- bool) {
	ch := make(chan Token)
	cont := make(chan bool)
	lex := &lexer{r: r}
	go lex.parse(ch, cont)
	return ch, cont
}

func (lex *lexer) get() (byte, error) {
	var buf [1]byte

	r, err := lex.r.Read(buf[:])
	if r == 1 {
		return buf[0], err
	}
	return 0, err
}

func (lex *lexer) parse(ch chan<- Token, cont <-chan bool) {
	// wait for the caller to tell us to start
	if !<-cont {
		return
	}

	// buf is used to gather up a regular string.
	// It can grow to accomodate long strings.
	var buf = make([]byte, 0, 64)

	sendBuf := func() {
		if len(buf) > 0 {
			ch <- Token{s: string(buf)}
			buf = buf[:0]
		}
	}

	defer func() {
		sendBuf()
		close(ch)
		select {
		case <-cont:
		default:
		}
	}()

	escaped := false
	for {
		c, err := lex.get()
		if err != nil {
			sendBuf()
			ch <- Token{err: err}
			return
		}
		if escaped {
			buf = append(buf, c)
			escaped = false
			continue
		}
		switch c {
		case '\n':
			sendBuf()
			ch <- NewLine
			if !<-cont {
				return
			}
		case ' ':
			sendBuf()
		case '<', '>', '[', ']', ',':
			sendBuf()
			ch <- Token{c: c}
		case '"', '\'', '`':
			sendBuf()
			if !lex.getString(c, ch) {
				return
			}
		case '\\':
			escaped = true
		default:
			if c < ' ' {
				sendBuf()
				// Ignore all control characters
			} else {
				buf = append(buf, c)
			}
		}
	}
}

func (lex *lexer) getString(q byte, ch chan<- Token) bool {
	var buf = make([]byte, 0, 64)

	escaped := false
	for {
		b, err := lex.get()
		if err != nil {
			if len(buf) > 0 {
				ch <- Token{quoted: true, s: string(buf)}
			}
			ch <- Token{err: err}
			return false
		}

		if escaped {
			buf = append(buf, b)
			escaped = false
			continue
		}
		switch b {
		case q:
			ch <- Token{quoted: true, s: string(buf)}
			return true
		case '\\':
			escaped = true
		default:
			buf = append(buf, b)
		}
	}
}

func ReadLine(ch <-chan Token) ([]Token, error) {
	var tokens []Token

	for t := range ch {
		if t == NewLine {
			return tokens, nil
		}
		if t.err != nil {
			return tokens, t.err
		}
		tokens = append(tokens, t)
	}
	return tokens, io.EOF
}

// Interactive enters a loop where it prints prompt and reads a line of tokens
// from r.  It calls f with the line of tokens.  If f returns false then
// processing stopped and Interactive returns.  If Interactive encounters
// an error while reading from r it will return an error.
func Interactive(r io.Reader, prompt string, f func([]Token) bool) error {
	ch, cch := Parse(r)
	for {
		if prompt != "" {
			fmt.Print(prompt)
		}
		cch <- true
		tokens, err := ReadLine(ch)
		if len(tokens) > 0 {
			cont := f(tokens)
			if !cont {
				cch <- false
				return nil
			}
		}
		if err != nil {
			return err
		}
	}
}
