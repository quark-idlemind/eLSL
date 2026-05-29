package lsl

import (
	"strings"
	"unicode/utf8"
)

func LLStringLength(s String) Integer {
	return Integer(utf8.RuneCountInString(string(s)))
}

func LLGetSubString(s String, start, end Integer) String {
	runes := []rune(string(s))
	n := len(runes)
	st := lslIdx(start, n)
	en := lslIdx(end, n)
	if st < 0 || en < 0 || st > en {
		return ""
	}
	if st >= n {
		return ""
	}
	if en >= n {
		en = n - 1
	}
	return String(string(runes[st : en+1]))
}

func LLDeleteSubString(s String, start, end Integer) String {
	runes := []rune(string(s))
	n := len(runes)
	st := lslIdx(start, n)
	en := lslIdx(end, n)
	if st < 0 || st > en || st >= n {
		return s
	}
	if en >= n {
		en = n - 1
	}
	result := make([]rune, 0, n-(en-st+1))
	result = append(result, runes[:st]...)
	result = append(result, runes[en+1:]...)
	return String(string(result))
}

func LLInsertString(s String, pos Integer, ins String) String {
	runes := []rune(string(s))
	n := len(runes)
	p := int(pos)
	if p < 0 {
		p = n + p + 1
	}
	if p < 0 {
		p = 0
	}
	if p > n {
		p = n
	}
	insr := []rune(string(ins))
	result := make([]rune, 0, n+len(insr))
	result = append(result, runes[:p]...)
	result = append(result, insr...)
	result = append(result, runes[p:]...)
	return String(string(result))
}

func LLSubStringIndex(s, sub String) Integer {
	// LSL indexes by code point, not byte: count the runes before the match.
	b := strings.Index(string(s), string(sub))
	if b < 0 {
		return -1
	}
	return Integer(utf8.RuneCountInString(string(s)[:b]))
}

func LLToUpper(s String) String {
	return String(strings.ToUpper(string(s)))
}

func LLToLower(s String) String {
	return String(strings.ToLower(string(s)))
}

func LLStringTrim(s String, mode Integer) String {
	str := string(s)
	switch mode {
	case 1: // STRING_TRIM_HEAD
		return String(strings.TrimLeft(str, " \t\n\r"))
	case 2: // STRING_TRIM_TAIL
		return String(strings.TrimRight(str, " \t\n\r"))
	default:
		return String(strings.TrimSpace(str))
	}
}

func LLStringToBase64(s String) String {
	const b64chars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	b := []byte(string(s))
	var result strings.Builder
	for i := 0; i < len(b); i += 3 {
		var block [3]byte
		n := copy(block[:], b[i:])
		result.WriteByte(b64chars[(block[0]>>2)&0x3F])
		result.WriteByte(b64chars[((block[0]&3)<<4)|((block[1]>>4)&0xF)])
		if n > 1 {
			result.WriteByte(b64chars[((block[1]&0xF)<<2)|((block[2]>>6)&0x3)])
		} else {
			result.WriteByte('=')
		}
		if n > 2 {
			result.WriteByte(b64chars[block[2]&0x3F])
		} else {
			result.WriteByte('=')
		}
	}
	return String(result.String())
}

func LLBase64ToString(s String) String {
	str := string(s)
	const b64chars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	decode := func(c byte) int {
		return strings.IndexByte(b64chars, c)
	}
	var result []byte
	for i := 0; i+3 < len(str); i += 4 {
		a, b, c, d := decode(str[i]), decode(str[i+1]), decode(str[i+2]), decode(str[i+3])
		if a < 0 || b < 0 {
			break
		}
		result = append(result, byte((a<<2)|(b>>4)))
		if str[i+2] != '=' && c >= 0 {
			result = append(result, byte(((b&0xF)<<4)|(c>>2)))
			if str[i+3] != '=' && d >= 0 {
				result = append(result, byte(((c&3)<<6)|d))
			}
		}
	}
	return String(string(result))
}
