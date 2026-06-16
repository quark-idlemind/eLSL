package lsl

import (
	"crypto/sha1"
	"encoding/hex"
	"strings"
	"unicode/utf8"
)

func LLStringLength(s String) Integer {
	return Integer(utf8.RuneCountInString(string(s)))
}

// LLChar returns the single-character string for the given Unicode code
// point.  SL returns the empty string for 0 (not a 1-char NUL string), and
// U+FFFD for surrogates and out-of-range values -- which is exactly what
// Go's string(rune(n)) already produces.
func LLChar(n Integer) String {
	if n == 0 {
		return ""
	}
	return String(string(rune(n)))
}

// LLOrd returns the Unicode code point at pos (negative indexes from the
// end).  Out-of-range pos returns 0.
func LLOrd(s String, pos Integer) Integer {
	runes := []rune(string(s))
	p := int(pos)
	if p < 0 {
		p += len(runes)
	}
	if p < 0 || p >= len(runes) {
		return 0
	}
	return Integer(runes[p])
}

func LLGetSubString(s String, start, end Integer) String {
	runes := []rune(string(s))
	n := len(runes)
	st := lslIdx(start, n)
	en := lslIdx(end, n)
	if st > en {
		// Inverted ("exclusion") range: prefix[0..end] + suffix[start..n-1],
		// keeping original order (probed in-world, Fix-Plan.md item 2.11).
		var result []rune
		if pe := en; pe >= 0 {
			if pe >= n {
				pe = n - 1
			}
			result = append(result, runes[:pe+1]...)
		}
		if ss := st; ss < n {
			if ss < 0 {
				ss = 0
			}
			result = append(result, runes[ss:]...)
		}
		return String(string(result))
	}
	lo, hi, ok := rangeKeep(st, en, n)
	if !ok {
		return ""
	}
	return String(string(runes[lo : hi+1]))
}

func LLDeleteSubString(s String, start, end Integer) String {
	runes := []rune(string(s))
	n := len(runes)
	st := lslIdx(start, n)
	en := lslIdx(end, n)
	if st > en {
		// Inverted ("exclusion") range: deleting prefix[0..end]+suffix[start..]
		// keeps the complement [end+1..start-1] (probed in-world,
		// Fix-Plan.md item 2.11).
		lo, hi := en+1, st-1
		if lo < 0 {
			lo = 0
		}
		if hi >= n {
			hi = n - 1
		}
		if lo > hi || lo >= n || hi < 0 {
			return ""
		}
		return String(string(runes[lo : hi+1]))
	}
	if st < 0 {
		st = 0
	}
	if en >= n {
		en = n - 1
	}
	if st > en || st >= n {
		return s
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
		// SL clamps any negative position to 0 (not n+p+1).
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

// LLStringTrim treats mode as a bitmask: bit 0x1 trims the head, bit 0x2
// trims the tail, and 0 is a no-op (probed in-world, Fix-Plan.md item 2.16
// -- llStringTrim(" x ", 0) returns " x " unchanged, not trimmed).  Both
// sides use the ASCII whitespace set " \t\n\r"; Go's strings.TrimSpace's
// wider Unicode set is NOT used here since it would also strip e.g. NBSP
// (UNPROBED but almost certainly wrong for SL).
func LLStringTrim(s String, mode Integer) String {
	str := string(s)
	const cutset = " \t\n\r"
	if mode&0x1 != 0 {
		str = strings.TrimLeft(str, cutset)
	}
	if mode&0x2 != 0 {
		str = strings.TrimRight(str, cutset)
	}
	return String(str)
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
	return String(string(base64DecodeBytes(string(s))))
}

const b64chars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"

// base64DecodeBytes decodes an SL base64 string to its raw bytes, dropping any
// trailing partial byte (SL discards the last bitcount%8 bits).  It mirrors the
// lenient scan used by LLBase64ToString and stops at the first invalid group.
func base64DecodeBytes(str string) []byte {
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
	return result
}

// base64EncodeBytes encodes raw bytes to an SL base64 string (padded with '='),
// mirroring LLStringToBase64's encoding.
func base64EncodeBytes(b []byte) string {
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
	return result.String()
}

// LLSHA1String returns the SHA-1 digest of the UTF-8 bytes of src as 40
// lowercase hex characters.  (SL stores strings as UTF-8, so the Go string's
// bytes are already the hashed input.  SL returns lowercase hex, matching
// llMD5String; the wiki's uppercase SHA-1 example is an editorial
// inconsistency.)
func LLSHA1String(src String) String {
	sum := sha1.Sum([]byte(string(src)))
	return String(hex.EncodeToString(sum[:]))
}

// LLXorBase64 decodes str1 and key (str2) from base64, XORs str1's bytes with
// key's bytes (the key repeating cyclically when shorter than str1), and
// re-encodes the result to base64.  This is the corrected XOR (cf. the legacy
// llXorBase64Strings).  A key that decodes to no bytes leaves the data
// unchanged (re-encoded str1) -- NOT an empty result as the wiki's PHP
// reference implies (ground-truthed in-world 2026-06-15:
// llXorBase64("/w==", "") == "/w==").
func LLXorBase64(str1, str2 String) String {
	data := base64DecodeBytes(string(str1))
	key := base64DecodeBytes(string(str2))
	out := make([]byte, len(data))
	for i := range data {
		if len(key) > 0 {
			out[i] = data[i] ^ key[i%len(key)]
		} else {
			out[i] = data[i] // empty key: data passes through unchanged
		}
	}
	return String(base64EncodeBytes(out))
}
