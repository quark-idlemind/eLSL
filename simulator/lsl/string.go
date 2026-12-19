package lsl

import (
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"hash"
	"strconv"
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
//
// U+FFFE and U+FFFF are the exception: SL folds those two to U+FFFD as well,
// where Go passes them through.  It is only those two -- U+FDD0, U+FDEF,
// U+1FFFE, U+1FFFF and U+10FFFE are all returned unchanged, so this is not a
// general non-character rule (measured in-world 2026-08-12).
func LLChar(n Integer) String {
	if n == 0 {
		return ""
	}
	if n == 0xFFFE || n == 0xFFFF {
		return "�"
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

// subCountOverflows reports whether the forward range [st, en] has an
// element count that overflows int32 (SL computes end-start+1 in 32 bits:
// llGetSubString("abc", 0, 0x7FFFFFFF) is "" and llDeleteSubString with the
// same range deletes nothing, while start 1 works; probed in-world
// 2026-07-23).  The overflowed range selects nothing.
//
// SL counts from the start AFTER a negative start is clamped to 0, so
// [0x80000000, -1] counts 3 and selects all of "abc", and the only range that
// overflows is one whose clamped start is 0 and whose end is 0x7FFFFFFF
// (probed in-world 2026-12-19, conformance edge.lsl ss_minneg1 and others).
func subCountOverflows(st, en int) bool {
	if st > en {
		return false
	}
	if st < 0 {
		st = 0
	}
	return int32(en)-int32(st)+1 <= 0
}

func LLGetSubString(s String, start, end Integer) String {
	runes := []rune(string(s))
	n := len(runes)
	st := lslIdx(start, n)
	en := lslIdx(end, n)
	if subCountOverflows(st, en) {
		return ""
	}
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
	if subCountOverflows(st, en) {
		return s // the overflowed range selects nothing to delete
	}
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

// LLToUpper and LLToLower follow Second Life's own case tables (casemap.go),
// read out of the grid, not Go's unicode package: SL leaves U+00B5, U+0130,
// U+0131 and U+1E9E alone and knows nothing of newer scripts (D69; earlier
// verified in-world Round 117, explore/exp-117*).
func LLToUpper(s String) String {
	return mapCase(s, 'a', 'z', -32, slUpper)
}

func LLToLower(s String) String {
	return mapCase(s, 'A', 'Z', 32, slLower)
}

// mapCase maps the ASCII letters lo..hi by delta and every other character
// through table, which holds exactly what Second Life changes.
func mapCase(s String, lo, hi rune, delta rune, table map[rune]rune) String {
	r := []rune(string(s))
	for i, c := range r {
		switch {
		case c < 0x80:
			if c >= lo && c <= hi {
				r[i] = c + delta
			}
		default:
			if m, ok := table[c]; ok {
				r[i] = m
			}
		}
	}
	return String(string(r))
}

// LLStringTrim treats mode as a bitmask: bit 0x1 trims the head, bit 0x2
// trims the tail, and 0 is a no-op (probed in-world, Fix-Plan.md item 2.16
// -- llStringTrim(" x ", 0) returns " x " unchanged, not trimmed).  Both
// sides use the C isspace() ASCII set " \t\n\v\f\r" (codes 9-13 and 32);
// confirmed in-world (explore Round 147: vertical tab 0x0B and form feed 0x0C
// ARE trimmed, but NBSP/U+2003 are NOT).  Go's strings.TrimSpace's wider
// Unicode set is NOT used since it would also strip e.g. NBSP.
func LLStringTrim(s String, mode Integer) String {
	str := string(s)
	const cutset = " \t\n\v\f\r"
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

// LLBase64ToString decodes base64 and interprets the bytes as UTF-8.  It is
// NOT the inverse of LLStringToBase64: SL scrubs the result of the characters
// XML cannot carry, so a payload holding any C0 control other than tab or LF
// does not survive the round trip (measured 2026-08-12).
//
// The scrub has an off-by-one that is part of the observable behavior: it
// stops one character short, so the LAST character is never scrubbed.
// llBase64ToString("AQ==") is "\x01" while llBase64ToString("AQID") is
// "??\x03" -- the same byte, replaced or not depending on where it sits.
// A trailing NUL survives the scrub and then terminates the string, so
// "QQA=" (41 00) has length 1 and "AA==" (00) is empty.
func LLBase64ToString(s String) String {
	r := []rune(utf8Repair(base64DecodeBytes(string(s)), true))
	for i := 0; i+1 < len(r); i++ {
		if r[i] < 0x20 && r[i] != '\t' && r[i] != '\n' {
			r[i] = '?'
		}
	}
	if n := len(r); n > 0 && r[n-1] == 0 {
		r = r[:n-1]
	}
	return String(r)
}

// utf8Repair decodes raw bytes the way SL's string builtins do, with '?'
// standing in for whatever is not well-formed UTF-8.  SL's decoder still
// recognizes the obsolete 5- and 6-byte lead forms (F8-FB, FC-FD), which
// matters only for how many bytes a bad sequence swallows.
//
// The two callers disagree about how many '?' an invalid sequence costs.  This
// is measured, not derived -- 632 in-world fuzz vectors, 2026-08-12:
//
//	                       llBase64ToString    llUnescapeURL
//	truncated sequence     one '?'             one '?' per byte
//	overlong sequence      one '?'             one '?' per byte
//	surrogate, > 10FFFF    one '?' per byte    one '?' per byte
//	stray continuation     one '?'             one '?'
//
// collapse selects the llBase64ToString column.
func utf8Repair(b []byte, collapse bool) string {
	var out []rune
	for i := 0; i < len(b); {
		c := b[i]
		if c < 0x80 {
			out = append(out, rune(c))
			i++
			continue
		}
		need, cp, min := utf8Lead(c)
		if need == 0 { // stray continuation, FE or FF
			out = append(out, '?')
			i++
			continue
		}
		k := 0
		for k < need && i+1+k < len(b) && b[i+1+k]&0xC0 == 0x80 {
			cp = cp<<6 | rune(b[i+1+k]&0x3F)
			k++
		}
		bad := k < need || cp < min // truncated or overlong
		switch {
		case bad && collapse:
			out = append(out, '?')
		case bad, cp > 0x10FFFF, cp >= 0xD800 && cp <= 0xDFFF:
			for j := 0; j <= k; j++ {
				out = append(out, '?')
			}
		default:
			out = append(out, cp)
		}
		i += 1 + k
	}
	return string(out)
}

// utf8Lead splits a UTF-8 lead byte into the number of continuation bytes it
// announces, the code-point bits it carries, and the smallest code point that
// is not overlong at that length.  need is 0 for a byte that cannot lead.
func utf8Lead(c byte) (need int, cp rune, min rune) {
	switch {
	case c >= 0xC0 && c <= 0xDF:
		return 1, rune(c & 0x1F), 0x80
	case c >= 0xE0 && c <= 0xEF:
		return 2, rune(c & 0x0F), 0x800
	case c >= 0xF0 && c <= 0xF7:
		return 3, rune(c & 0x07), 0x10000
	case c >= 0xF8 && c <= 0xFB: // obsolete 5-byte form
		return 4, rune(c & 0x03), 0x200000
	case c >= 0xFC && c <= 0xFD: // obsolete 6-byte form
		return 5, rune(c & 0x01), 0x4000000
	}
	return 0, 0, 0
}

const b64chars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"

// base64DecodeBytes decodes an SL base64 string to its raw bytes, dropping any
// trailing partial byte (SL discards the last bitcount%8 bits).  It mirrors the
// lenient scan used by LLBase64ToString and stops at the first invalid group.
// A final group SHORT of 4 characters (i.e. MISSING '=' padding) is decoded for
// the bits it carries -- 3 symbols -> 2 bytes, 2 -> 1, 1 -> 0 (D9, verified live
// 2026-06-20: llBase64ToString("SGk") == "Hi", "SG" == "H").
func base64DecodeBytes(str string) []byte {
	decode := func(c byte) int {
		return strings.IndexByte(b64chars, c)
	}
	var result []byte
	i := 0
	for ; i+3 < len(str); i += 4 {
		a, b, c, d := decode(str[i]), decode(str[i+1]), decode(str[i+2]), decode(str[i+3])
		if a < 0 || b < 0 {
			return result
		}
		result = append(result, byte((a<<2)|(b>>4)))
		if str[i+2] != '=' && c >= 0 {
			result = append(result, byte(((b&0xF)<<4)|(c>>2)))
			if str[i+3] != '=' && d >= 0 {
				result = append(result, byte(((c&3)<<6)|d))
			}
		}
	}
	// Trailing group with missing padding: 2 or 3 leftover symbols (a lone
	// symbol carries only 6 bits -- not a full byte -- and is dropped).
	if rem := len(str) - i; rem >= 2 {
		a, b := decode(str[i]), decode(str[i+1])
		if a >= 0 && b >= 0 {
			result = append(result, byte((a<<2)|(b>>4)))
			if rem >= 3 {
				if c := decode(str[i+2]); c >= 0 {
					result = append(result, byte(((b&0xF)<<4)|(c>>2)))
				}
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

// LLEscapeURL percent-encodes src for use in a URL: every byte except the
// unreserved set [A-Za-z0-9] is written as %XX (uppercase hex) of its UTF-8
// byte value (in-world confirmed: '-', '_', '.', '~' are escaped, and "café"
// becomes "caf%C3%A9").
func LLEscapeURL(src String) String {
	const hexU = "0123456789ABCDEF"
	var b strings.Builder
	for _, c := range []byte(string(src)) {
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') {
			b.WriteByte(c)
		} else {
			b.WriteByte('%')
			b.WriteByte(hexU[c>>4])
			b.WriteByte(hexU[c&0xF])
		}
	}
	return String(b.String())
}

// LLUnescapeURL reverses LLEscapeURL: each %XX (case-insensitive hex) becomes
// its byte; every other character (including '+') is left as-is, and the result
// is interpreted as UTF-8 (in-world confirmed: "a+b" stays "a+b").
//
// Bytes that are not well-formed UTF-8 become '?', one per byte -- but unlike
// llBase64ToString this function does NOT scrub control characters, so
// llUnescapeURL("%01A") really is "\x01A" (measured 2026-08-12).
func LLUnescapeURL(src String) String {
	str := string(src)
	var b []byte
	for i := 0; i < len(str); {
		if str[i] == '%' {
			// SL STOPS at the first malformed escape (a '%' not followed by
			// two hex digits, including a '%' truncated at the end of the
			// string) and returns everything decoded so far -- it does NOT
			// pass the literal "%xx" through. (D20, in-world Round 124:
			// "%41%ZZ%42" -> "A", "ab%2" -> "ab", "ab%" -> "ab".)
			if i+2 >= len(str) {
				break
			}
			hi, lo := hexNibble(str[i+1]), hexNibble(str[i+2])
			if hi < 0 || lo < 0 {
				break
			}
			if dec := byte(hi<<4 | lo); dec == 0 {
				// A decoded NUL terminates the string: SL treats the result as a
				// C string, so "a%00b" unescapes to "a" (D27, in-world Round 149:
				// llStringLength == 1, the "b" is dropped).
				break
			} else {
				b = append(b, dec)
			}
			i += 3
			continue
		}
		if str[i] == 0 { // a literal NUL likewise terminates
			break
		}
		b = append(b, str[i])
		i++
	}
	return String(utf8Repair(b, false))
}

func hexNibble(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}

// LLSHA256String returns the SHA-256 digest of the UTF-8 bytes of src as 64
// lowercase hex characters (in-world confirmed 2026-06-15).
func LLSHA256String(src String) String {
	sum := sha256.Sum256([]byte(string(src)))
	return String(hex.EncodeToString(sum[:]))
}

// LLMD5String returns the MD5 digest of (message + ":" + (string)nonce) as 32
// lowercase hex characters (in-world confirmed: llMD5String("Hello, Avatar!",0)
// == "112abd47ceaae1c05a826828650434a6").
func LLMD5String(message String, nonce Integer) String {
	sum := md5.Sum([]byte(string(message) + ":" + strconv.Itoa(int(nonce))))
	return String(hex.EncodeToString(sum[:]))
}

// LLComputeHash returns the lowercase hex digest of message under the named
// algorithm: md5, md5_sha1 (md5 hex concatenated with sha1 hex), sha1, sha224,
// sha256, sha384, sha512.  An unrecognized algorithm yields "".  (In-world
// confirmed 2026-06-15.)
func LLComputeHash(message, algorithm String) String {
	m := []byte(string(message))
	switch strings.ToLower(string(algorithm)) {
	case "md5":
		s := md5.Sum(m)
		return String(hex.EncodeToString(s[:]))
	case "md5_sha1":
		a := md5.Sum(m)
		b := sha1.Sum(m)
		return String(hex.EncodeToString(a[:]) + hex.EncodeToString(b[:]))
	case "sha1":
		s := sha1.Sum(m)
		return String(hex.EncodeToString(s[:]))
	case "sha224":
		s := sha256.Sum224(m)
		return String(hex.EncodeToString(s[:]))
	case "sha256":
		s := sha256.Sum256(m)
		return String(hex.EncodeToString(s[:]))
	case "sha384":
		s := sha512.Sum384(m)
		return String(hex.EncodeToString(s[:]))
	case "sha512":
		s := sha512.Sum512(m)
		return String(hex.EncodeToString(s[:]))
	}
	return ""
}

// LLHMAC returns the base64-encoded HMAC of message under private_key and the
// named algorithm (md5, sha1, sha224, sha256, sha384, sha512); an unrecognized
// algorithm yields "".  (In-world confirmed: llHMAC("secret key",
// "Hello, Avatar!", "sha1") == "ffCDntkagRO5mIEtd2tYzM2Bg8I=".)
func LLHMAC(privateKey, message, algorithm String) String {
	var h func() hash.Hash
	switch strings.ToLower(string(algorithm)) {
	case "md5":
		h = md5.New
	case "sha1":
		h = sha1.New
	case "sha224":
		h = sha256.New224
	case "sha256":
		h = sha256.New
	case "sha384":
		h = sha512.New384
	case "sha512":
		h = sha512.New
	default:
		return ""
	}
	mac := hmac.New(h, []byte(string(privateKey)))
	mac.Write([]byte(string(message)))
	return String(base64EncodeBytes(mac.Sum(nil)))
}

// LLHash returns a 32-bit signed SDBM hash of val over its Unicode code points
// (hash = c + (hash<<6) + (hash<<16) - hash, 32-bit wraparound); "" hashes to 0.
// Not cryptographic.  (In-world confirmed 2026-06-15.)
func LLHash(val String) Integer {
	var h uint32
	for _, r := range string(val) {
		h = uint32(r) + (h << 6) + (h << 16) - h
	}
	return Integer(int32(h))
}

// LLIntegerToBase64 encodes number as its 4 big-endian bytes in base64 (8
// characters with "==" padding).  (In-world confirmed: llIntegerToBase64(1) ==
// "AAAAAQ==".)
func LLIntegerToBase64(number Integer) String {
	v := uint32(number)
	b := []byte{byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)}
	return String(base64EncodeBytes(b))
}

// LLBase64ToInteger decodes str as a big-endian 32-bit signed integer from its
// first 4 decoded bytes (missing low bytes are zero-padded).  Returns 0 if str
// is longer than 8 characters.  (In-world confirmed: llBase64ToInteger
// ("3q0AAA==") == -559087616.)
func LLBase64ToInteger(str String) Integer {
	if len(string(str)) > 8 {
		return 0
	}
	b := base64DecodeBytes(string(str))
	var v uint32
	for i := 0; i < 4; i++ {
		v <<= 8
		if i < len(b) {
			v |= uint32(b[i])
		}
	}
	return Integer(int32(v))
}

// LLReplaceSubString replaces occurrences of pattern in src with replacement.
// count == 0 replaces all; count > 0 replaces the first count from the left;
// count < 0 replaces the last |count| from the right (in-world confirmed
// 2026-06-15).  An empty pattern leaves src unchanged.
func LLReplaceSubString(src, pattern, replacement String, count Integer) String {
	s, p, r := string(src), string(pattern), string(replacement)
	if p == "" {
		return src
	}
	c := int(count)
	switch {
	case c == 0:
		return String(strings.ReplaceAll(s, p, r))
	case c > 0:
		return String(strings.Replace(s, p, r, c))
	}
	// count < 0: replace the last |count| non-overlapping matches.
	var starts []int
	for i := 0; i+len(p) <= len(s); {
		j := strings.Index(s[i:], p)
		if j < 0 {
			break
		}
		starts = append(starts, i+j)
		i += j + len(p)
	}
	k := -c
	if k > len(starts) {
		k = len(starts)
	}
	targets := starts[len(starts)-k:]
	var b strings.Builder
	prev := 0
	for _, at := range targets {
		b.WriteString(s[prev:at])
		b.WriteString(r)
		prev = at + len(p)
	}
	b.WriteString(s[prev:])
	return String(b.String())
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

// LLXorBase64StringsCorrect is the "corrected" deprecated XOR.  It is identical
// to LLXorBase64 (cyclic byte XOR) except the decoded key is truncated at its
// first NUL byte -- an SL quirk ground-truthed in-world 2026-06-16:
// a key decoding to <0x10, 0x00, 0x20> acts as the one-byte key <0x10>, and a
// key that is empty or begins with NUL leaves the data unchanged.
func LLXorBase64StringsCorrect(str1, str2 String) String {
	data := base64DecodeBytes(string(str1))
	key := base64DecodeBytes(string(str2))
	for i, b := range key {
		if b == 0 {
			key = key[:i]
			break
		}
	}
	out := make([]byte, len(data))
	for i := range data {
		if len(key) > 0 {
			out[i] = data[i] ^ key[i%len(key)]
		} else {
			out[i] = data[i]
		}
	}
	return String(base64EncodeBytes(out))
}

// LLXorBase64Strings is the original, deprecated, buggy XOR.  Rather than XORing
// decoded bytes it XORs 6-bit base64 SYMBOLS: each base64 character of str1 is
// XORed with the cyclic key symbols of str2 (its '=' padding stripped), and the
// result re-encoded character by character.  A '=' (or any non-base64) character
// in str1 is passed through unchanged and does NOT consume a key symbol; an
// empty key leaves str1 unchanged.  Ground-truthed in-world 2026-06-16 (e.g.
// XORing all-zero data simply echoes the key's base64 characters, cycled).
func LLXorBase64Strings(str1, str2 String) String {
	s1 := string(str1)
	var keysyms []byte
	for i := 0; i < len(str2); i++ {
		if idx := strings.IndexByte(b64chars, str2[i]); idx >= 0 {
			keysyms = append(keysyms, byte(idx))
		}
	}
	if len(keysyms) == 0 {
		return str1
	}
	out := make([]byte, len(s1))
	j := 0
	for i := 0; i < len(s1); i++ {
		sym := strings.IndexByte(b64chars, s1[i])
		if sym < 0 {
			out[i] = s1[i] // padding / invalid: pass through, do not advance key
			continue
		}
		out[i] = b64chars[byte(sym)^keysyms[j%len(keysyms)]]
		j++
	}
	return String(out)
}
