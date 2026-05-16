package simulator

import (
	"fmt"
	"math"
	"math/rand"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

func makeBuiltins() map[string]func(*Sim, []Value) Value {
	m := map[string]func(*Sim, []Value) Value{}

	// -- Output --------------------------------------------------------------

	// broadcast delivers a listen event to all scripts in prims within rangeM
	// metres of the caller, excluding the calling prim itself.
	// Pass rangeM <= 0 to broadcast to the entire region with no distance limit.
	broadcast := func(s *Sim, channel int32, msg string, rangeM float32) {
		if s.World == nil {
			return
		}
		s.Prim.Lock()
		senderName := s.Prim.Name
		s.Prim.Unlock()
		senderID := s.Prim.UUID // read-only after construction
		listenArgs := []Value{IntVal(channel), StringVal(senderName), KeyVal(senderID), StringVal(msg)}
		limitSq := rangeM * rangeM
		senderPos := s.Prim.WorldPos()
		for _, obj := range s.World {
			for _, prim := range obj.Prims {
				pb := prim.Base()
				if pb == s.Prim {
					continue
				}
				if rangeM > 0 && distanceSq(senderPos, pb.WorldPos()) > limitSq {
					continue
				}
				pb.Lock()
				scripts := append([]*Sim(nil), pb.Scripts...)
				pb.Unlock()
				for _, sim := range scripts {
					if sim.ShouldDeliver(channel, senderName, senderID, msg) {
						sim.EnqueueEvent("listen", listenArgs...)
					}
				}
			}
		}
	}

	sayToStdout := func(s *Sim, channel int32, msg string) {
		if channel == 0 {
			fmt.Fprintln(s.Out, msg)
		}
	}

	m["llWhisper"] = func(s *Sim, args []Value) Value {
		channel, msg := iarg(args, 0), sarg(args, 1)
		sayToStdout(s, channel, msg)
		broadcast(s, channel, msg, 10)
		return Value{}
	}
	m["llSay"] = func(s *Sim, args []Value) Value {
		channel, msg := iarg(args, 0), sarg(args, 1)
		sayToStdout(s, channel, msg)
		broadcast(s, channel, msg, 20)
		return Value{}
	}
	m["llShout"] = func(s *Sim, args []Value) Value {
		channel, msg := iarg(args, 0), sarg(args, 1)
		sayToStdout(s, channel, msg)
		broadcast(s, channel, msg, 100)
		return Value{}
	}
	m["llOwnerSay"] = func(s *Sim, args []Value) Value {
		if len(args) >= 1 {
			fmt.Fprintln(s.Out, args[0].String())
		}
		return Value{}
	}
	m["llRegionSay"] = func(s *Sim, args []Value) Value {
		channel, msg := iarg(args, 0), sarg(args, 1)
		sayToStdout(s, channel, msg)
		broadcast(s, channel, msg, 0) // 0 = no distance limit
		return Value{}
	}
	m["llRegionSayTo"] = func(s *Sim, args []Value) Value {
		target := sarg(args, 0)
		channel := iarg(args, 1)
		msg := sarg(args, 2)
		sayToStdout(s, channel, msg)
		prim := FindPrim(target, s.World)
		if prim == nil {
			return Value{}
		}
		s.Prim.Lock()
		senderName := s.Prim.Name
		s.Prim.Unlock()
		senderID := s.Prim.UUID
		listenArgs := []Value{IntVal(channel), StringVal(senderName), KeyVal(senderID), StringVal(msg)}
		prim.Base().Lock()
		scripts := append([]*Sim(nil), prim.Base().Scripts...)
		prim.Base().Unlock()
		for _, sim := range scripts {
			if sim.ShouldDeliver(channel, senderName, senderID, msg) {
				sim.EnqueueEvent("listen", listenArgs...)
			}
		}
		return Value{}
	}
	m["llInstantMessage"] = func(s *Sim, args []Value) Value {
		if len(args) >= 2 {
			fmt.Fprintf(s.Out, "[IM] %s\n", args[1].String())
		}
		return Value{}
	}
	m["llDialog"] = func(s *Sim, args []Value) Value {
		if len(args) >= 2 {
			fmt.Fprintf(s.Out, "[dialog] %s\n", args[1].String())
		}
		return Value{}
	}
	m["llSetText"] = func(s *Sim, args []Value) Value {
		if len(args) >= 1 {
			fmt.Fprintf(s.Out, "[text] %s\n", args[0].String())
		}
		return Value{}
	}

	// -- Math ----------------------------------------------------------------
	m["llAbs"] = func(_ *Sim, args []Value) Value {
		v := iarg(args, 0)
		if v < 0 {
			return IntVal(-v)
		}
		return IntVal(v)
	}
	m["llFabs"] = func(_ *Sim, args []Value) Value {
		return FloatVal(math.Abs(farg(args, 0)))
	}
	m["llSqrt"] = func(_ *Sim, args []Value) Value {
		return FloatVal(math.Sqrt(farg(args, 0)))
	}
	m["llPow"] = func(_ *Sim, args []Value) Value {
		return FloatVal(math.Pow(farg(args, 0), farg(args, 1)))
	}
	m["llFloor"] = func(_ *Sim, args []Value) Value {
		return IntVal(int32(math.Floor(farg(args, 0))))
	}
	m["llCeil"] = func(_ *Sim, args []Value) Value {
		return IntVal(int32(math.Ceil(farg(args, 0))))
	}
	m["llRound"] = func(_ *Sim, args []Value) Value {
		return IntVal(int32(math.Round(farg(args, 0))))
	}
	m["llLog"] = func(_ *Sim, args []Value) Value {
		return FloatVal(math.Log(farg(args, 0)))
	}
	m["llLog10"] = func(_ *Sim, args []Value) Value {
		return FloatVal(math.Log10(farg(args, 0)))
	}
	m["llSin"] = func(_ *Sim, args []Value) Value {
		return FloatVal(math.Sin(farg(args, 0)))
	}
	m["llCos"] = func(_ *Sim, args []Value) Value {
		return FloatVal(math.Cos(farg(args, 0)))
	}
	m["llTan"] = func(_ *Sim, args []Value) Value {
		return FloatVal(math.Tan(farg(args, 0)))
	}
	m["llAsin"] = func(_ *Sim, args []Value) Value {
		return FloatVal(math.Asin(farg(args, 0)))
	}
	m["llAcos"] = func(_ *Sim, args []Value) Value {
		return FloatVal(math.Acos(farg(args, 0)))
	}
	m["llAtan2"] = func(_ *Sim, args []Value) Value {
		return FloatVal(math.Atan2(farg(args, 0), farg(args, 1)))
	}
	m["llFrand"] = func(_ *Sim, args []Value) Value {
		mag := farg(args, 0)
		return FloatVal(rand.Float64() * mag)
	}
	m["llModPow"] = func(_ *Sim, args []Value) Value {
		base, exp, mod := int64(iarg(args, 0)), int64(iarg(args, 1)), int64(iarg(args, 2))
		if mod == 0 {
			return IntVal(0)
		}
		result := int64(1)
		base = base % mod
		for exp > 0 {
			if exp%2 == 1 {
				result = (result * base) % mod
			}
			exp /= 2
			base = (base * base) % mod
		}
		return IntVal(int32(result))
	}

	// -- String --------------------------------------------------------------
	m["llStringLength"] = func(_ *Sim, args []Value) Value {
		return IntVal(int32(utf8.RuneCountInString(sarg(args, 0))))
	}
	m["llGetSubString"] = func(_ *Sim, args []Value) Value {
		s := sarg(args, 0)
		runes := []rune(s)
		n := len(runes)
		start := lslIndex(iarg(args, 1), n)
		end := lslIndex(iarg(args, 2), n)
		if start < 0 || end < 0 || start > end {
			return StringVal("")
		}
		if start >= n {
			return StringVal("")
		}
		if end >= n {
			end = n - 1
		}
		return StringVal(string(runes[start : end+1]))
	}
	m["llDeleteSubString"] = func(_ *Sim, args []Value) Value {
		s := sarg(args, 0)
		runes := []rune(s)
		n := len(runes)
		start := lslIndex(iarg(args, 1), n)
		end := lslIndex(iarg(args, 2), n)
		if start < 0 || start > end || start >= n {
			return StringVal(s)
		}
		if end >= n {
			end = n - 1
		}
		return StringVal(string(append(runes[:start], runes[end+1:]...)))
	}
	m["llInsertString"] = func(_ *Sim, args []Value) Value {
		s := sarg(args, 0)
		runes := []rune(s)
		n := len(runes)
		pos := int(iarg(args, 1))
		ins := []rune(sarg(args, 2))
		if pos < 0 {
			pos = n + pos + 1
		}
		if pos < 0 {
			pos = 0
		}
		if pos > n {
			pos = n
		}
		result := make([]rune, 0, n+len(ins))
		result = append(result, runes[:pos]...)
		result = append(result, ins...)
		result = append(result, runes[pos:]...)
		return StringVal(string(result))
	}
	m["llSubStringIndex"] = func(_ *Sim, args []Value) Value {
		s := sarg(args, 0)
		sub := sarg(args, 1)
		idx := strings.Index(s, sub)
		return IntVal(int32(idx))
	}
	m["llToUpper"] = func(_ *Sim, args []Value) Value {
		return StringVal(strings.ToUpper(sarg(args, 0)))
	}
	m["llToLower"] = func(_ *Sim, args []Value) Value {
		return StringVal(strings.ToLower(sarg(args, 0)))
	}
	m["llStringTrim"] = func(_ *Sim, args []Value) Value {
		s := sarg(args, 0)
		mode := iarg(args, 1)
		switch mode {
		case 1: // STRING_TRIM_HEAD
			return StringVal(strings.TrimLeft(s, " \t\n\r"))
		case 2: // STRING_TRIM_TAIL
			return StringVal(strings.TrimRight(s, " \t\n\r"))
		default:
			return StringVal(strings.TrimSpace(s))
		}
	}
	m["llStringToBase64"] = func(_ *Sim, args []Value) Value {
		import_b64 := func(s string) string {
			const b64chars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
			b := []byte(s)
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
		return StringVal(import_b64(sarg(args, 0)))
	}
	m["llBase64ToString"] = func(_ *Sim, args []Value) Value {
		// Simple base64 decode
		s := sarg(args, 0)
		const b64chars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
		decode := func(c byte) int {
			idx := strings.IndexByte(b64chars, c)
			return idx
		}
		var result []byte
		for i := 0; i+3 < len(s); i += 4 {
			a, b, c, d := decode(s[i]), decode(s[i+1]), decode(s[i+2]), decode(s[i+3])
			if a < 0 || b < 0 {
				break
			}
			result = append(result, byte((a<<2)|(b>>4)))
			if s[i+2] != '=' && c >= 0 {
				result = append(result, byte(((b&0xF)<<4)|(c>>2)))
				if s[i+3] != '=' && d >= 0 {
					result = append(result, byte(((c&3)<<6)|d))
				}
			}
		}
		return StringVal(string(result))
	}

	// -- List ----------------------------------------------------------------
	m["llGetListLength"] = func(_ *Sim, args []Value) Value {
		return IntVal(int32(len(larg(args, 0))))
	}
	m["llList2String"] = func(_ *Sim, args []Value) Value {
		l := larg(args, 0)
		i := int(iarg(args, 1))
		i = listIdx(i, len(l))
		if i < 0 || i >= len(l) {
			return StringVal("")
		}
		return StringVal(l[i].String())
	}
	m["llList2Integer"] = func(_ *Sim, args []Value) Value {
		l := larg(args, 0)
		i := int(iarg(args, 1))
		i = listIdx(i, len(l))
		if i < 0 || i >= len(l) {
			return IntVal(0)
		}
		return l[i].ToInt()
	}
	m["llList2Float"] = func(_ *Sim, args []Value) Value {
		l := larg(args, 0)
		i := int(iarg(args, 1))
		i = listIdx(i, len(l))
		if i < 0 || i >= len(l) {
			return FloatVal(0)
		}
		return l[i].ToFloat()
	}
	m["llList2Vector"] = func(_ *Sim, args []Value) Value {
		l := larg(args, 0)
		i := int(iarg(args, 1))
		i = listIdx(i, len(l))
		if i < 0 || i >= len(l) {
			return VectorVal(0, 0, 0)
		}
		return l[i].ToVector()
	}
	m["llList2Rot"] = func(_ *Sim, args []Value) Value {
		l := larg(args, 0)
		i := int(iarg(args, 1))
		i = listIdx(i, len(l))
		if i < 0 || i >= len(l) {
			return RotationVal(0, 0, 0, 1)
		}
		return l[i].ToRotation()
	}
	m["llList2Key"] = func(_ *Sim, args []Value) Value {
		l := larg(args, 0)
		i := int(iarg(args, 1))
		i = listIdx(i, len(l))
		if i < 0 || i >= len(l) {
			return KeyVal("00000000-0000-0000-0000-000000000000")
		}
		return KeyVal(l[i].String())
	}
	m["llList2List"] = func(_ *Sim, args []Value) Value {
		l := larg(args, 0)
		n := len(l)
		start := lslIndex(iarg(args, 1), n)
		end := lslIndex(iarg(args, 2), n)
		if start < 0 || end < start || start >= n {
			return ListVal(nil)
		}
		if end >= n {
			end = n - 1
		}
		cp := make([]Value, end-start+1)
		copy(cp, l[start:end+1])
		return ListVal(cp)
	}
	m["llListReplaceList"] = func(_ *Sim, args []Value) Value {
		dest := larg(args, 0)
		src := larg(args, 1)
		n := len(dest)
		start := lslIndex(iarg(args, 2), n)
		end := lslIndex(iarg(args, 3), n)
		if start < 0 {
			start = 0
		}
		if end >= n {
			end = n - 1
		}
		var result []Value
		result = append(result, dest[:start]...)
		result = append(result, src...)
		if end+1 < n {
			result = append(result, dest[end+1:]...)
		}
		return ListVal(result)
	}
	m["llListInsertList"] = func(_ *Sim, args []Value) Value {
		dest := larg(args, 0)
		src := larg(args, 1)
		pos := int(iarg(args, 2))
		n := len(dest)
		if pos < 0 {
			pos = n + pos
		}
		if pos < 0 {
			pos = 0
		}
		if pos > n {
			pos = n
		}
		var result []Value
		result = append(result, dest[:pos]...)
		result = append(result, src...)
		result = append(result, dest[pos:]...)
		return ListVal(result)
	}
	m["llDeleteSubList"] = func(_ *Sim, args []Value) Value {
		l := larg(args, 0)
		n := len(l)
		start := lslIndex(iarg(args, 1), n)
		end := lslIndex(iarg(args, 2), n)
		if start < 0 || start > end {
			return ListVal(append([]Value{}, l...))
		}
		if end >= n {
			end = n - 1
		}
		var result []Value
		result = append(result, l[:start]...)
		if end+1 < n {
			result = append(result, l[end+1:]...)
		}
		return ListVal(result)
	}
	m["llListFindList"] = func(_ *Sim, args []Value) Value {
		haystack := larg(args, 0)
		needle := larg(args, 1)
		if len(needle) == 0 {
			return IntVal(0)
		}
		for i := 0; i <= len(haystack)-len(needle); i++ {
			match := true
			for j, v := range needle {
				if !valEqual(haystack[i+j], v) {
					match = false
					break
				}
			}
			if match {
				return IntVal(int32(i))
			}
		}
		return IntVal(-1)
	}
	m["llDumpList2String"] = func(_ *Sim, args []Value) Value {
		l := larg(args, 0)
		sep := sarg(args, 1)
		parts := make([]string, len(l))
		for i, v := range l {
			parts[i] = v.String()
		}
		return StringVal(strings.Join(parts, sep))
	}
	m["llList2CSV"] = func(_ *Sim, args []Value) Value {
		l := larg(args, 0)
		parts := make([]string, len(l))
		for i, v := range l {
			parts[i] = v.String()
		}
		return StringVal(strings.Join(parts, ", "))
	}
	m["llCSV2List"] = func(_ *Sim, args []Value) Value {
		s := sarg(args, 0)
		parts := strings.Split(s, ",")
		vals := make([]Value, len(parts))
		for i, p := range parts {
			vals[i] = StringVal(strings.TrimSpace(p))
		}
		return ListVal(vals)
	}
	m["llParseString2List"] = func(_ *Sim, args []Value) Value {
		s := sarg(args, 0)
		seps := larg(args, 1)
		// Simple split on each separator
		result := []string{s}
		for _, sep := range seps {
			sepStr := sep.String()
			if sepStr == "" {
				continue
			}
			var next []string
			for _, part := range result {
				sub := strings.Split(part, sepStr)
				next = append(next, sub...)
			}
			result = next
		}
		vals := make([]Value, 0, len(result))
		for _, r := range result {
			if r != "" {
				vals = append(vals, StringVal(r))
			}
		}
		return ListVal(vals)
	}
	m["llParseStringKeepNulls"] = func(_ *Sim, args []Value) Value {
		s := sarg(args, 0)
		seps := larg(args, 1)
		result := []string{s}
		for _, sep := range seps {
			sepStr := sep.String()
			if sepStr == "" {
				continue
			}
			var next []string
			for _, part := range result {
				next = append(next, strings.Split(part, sepStr)...)
			}
			result = next
		}
		vals := make([]Value, len(result))
		for i, r := range result {
			vals[i] = StringVal(r)
		}
		return ListVal(vals)
	}
	m["llListSort"] = func(_ *Sim, args []Value) Value {
		l := append([]Value{}, larg(args, 0)...)
		stride := int(iarg(args, 1))
		asc := iarg(args, 2) != 0
		if stride < 1 {
			stride = 1
		}
		// Sort chunks of stride by first element
		chunks := make([][]Value, len(l)/stride)
		for i := range chunks {
			chunks[i] = l[i*stride : (i+1)*stride]
		}
		sort.SliceStable(chunks, func(i, j int) bool {
			a, b := chunks[i][0], chunks[j][0]
			var less bool
			switch a.kind {
			case KInt:
				less = a.ival < b.ToInt().ival
			case KFloat:
				less = a.fval < b.ToFloat().fval
			default:
				less = a.String() < b.String()
			}
			if asc {
				return less
			}
			return !less
		})
		var result []Value
		for _, chunk := range chunks {
			result = append(result, chunk...)
		}
		return ListVal(result)
	}
	m["llListRandomize"] = func(_ *Sim, args []Value) Value {
		l := append([]Value{}, larg(args, 0)...)
		rand.Shuffle(len(l), func(i, j int) { l[i], l[j] = l[j], l[i] })
		return ListVal(l)
	}
	m["llListStatistics"] = func(_ *Sim, args []Value) Value {
		// Returns various stats; return 0.0 for simplicity
		return FloatVal(0)
	}

	// -- Vector / Rotation ----------------------------------------------------
	m["llVecNorm"] = func(_ *Sim, args []Value) Value {
		v := varg(args, 0)
		mag := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
		if mag == 0 {
			return VectorVal(0, 0, 0)
		}
		return VectorVal(v[0]/mag, v[1]/mag, v[2]/mag)
	}
	m["llVecMag"] = func(_ *Sim, args []Value) Value {
		v := varg(args, 0)
		return FloatVal(math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2]))
	}
	m["llVecDist"] = func(_ *Sim, args []Value) Value {
		a, b := varg(args, 0), varg(args, 1)
		dx, dy, dz := a[0]-b[0], a[1]-b[1], a[2]-b[2]
		return FloatVal(math.Sqrt(dx*dx + dy*dy + dz*dz))
	}
	m["llEuler2Rot"] = func(_ *Sim, args []Value) Value {
		v := varg(args, 0)
		// Convert Euler angles (roll, pitch, yaw) to quaternion
		cx, cy, cz := math.Cos(v[0]/2), math.Cos(v[1]/2), math.Cos(v[2]/2)
		sx, sy, sz := math.Sin(v[0]/2), math.Sin(v[1]/2), math.Sin(v[2]/2)
		return RotationVal(
			sx*cy*cz+cx*sy*sz,
			cx*sy*cz-sx*cy*sz,
			cx*cy*sz+sx*sy*cz,
			cx*cy*cz-sx*sy*sz,
		)
	}
	m["llRot2Euler"] = func(_ *Sim, args []Value) Value {
		r := rarg(args, 0)
		x, y, z, s := r[0], r[1], r[2], r[3]
		roll := math.Atan2(2*(s*x+y*z), 1-2*(x*x+y*y))
		pitch := math.Asin(2 * (s*y - z*x))
		yaw := math.Atan2(2*(s*z+x*y), 1-2*(y*y+z*z))
		return VectorVal(roll, pitch, yaw)
	}
	m["llRot2Angle"] = func(_ *Sim, args []Value) Value {
		r := rarg(args, 0)
		s := r[3]
		if s > 1 {
			s = 1
		} else if s < -1 {
			s = -1
		}
		return FloatVal(2 * math.Acos(s))
	}
	m["llRot2Axis"] = func(_ *Sim, args []Value) Value {
		r := rarg(args, 0)
		x, y, z, s := r[0], r[1], r[2], r[3]
		sinA := math.Sqrt(1 - s*s)
		if sinA < 0.0005 {
			return VectorVal(0, 0, 1)
		}
		return VectorVal(x/sinA, y/sinA, z/sinA)
	}
	m["llAngleBetween"] = func(_ *Sim, args []Value) Value {
		a, b := rarg(args, 0), rarg(args, 1)
		// angle = 2*acos(|a*b|)
		dot := a[0]*b[0] + a[1]*b[1] + a[2]*b[2] + a[3]*b[3]
		if dot > 1 {
			dot = 1
		} else if dot < -1 {
			dot = -1
		}
		return FloatVal(2 * math.Acos(math.Abs(dot)))
	}
	m["llNormalizeRot"] = func(_ *Sim, args []Value) Value {
		r := rarg(args, 0)
		mag := math.Sqrt(r[0]*r[0] + r[1]*r[1] + r[2]*r[2] + r[3]*r[3])
		if mag == 0 {
			return RotationVal(0, 0, 0, 1)
		}
		return RotationVal(r[0]/mag, r[1]/mag, r[2]/mag, r[3]/mag)
	}
	m["llAxes2Rot"] = func(_ *Sim, args []Value) Value {
		// Convert forward/left/up axes to rotation
		// Simplified: return identity rotation
		return RotationVal(0, 0, 0, 1)
	}

	// -- Time ----------------------------------------------------------------
	m["llGetTime"] = func(s *Sim, _ []Value) Value {
		return FloatVal(s.Elapsed())
	}
	m["llGetAndResetTime"] = func(s *Sim, _ []Value) Value {
		t := s.Elapsed()
		s.startT = time.Now()
		return FloatVal(t)
	}
	m["llResetTime"] = func(s *Sim, _ []Value) Value {
		s.startT = time.Now()
		return Value{}
	}
	m["llGetWallclock"] = func(_ *Sim, _ []Value) Value {
		now := time.Now()
		secs := float64(now.Hour()*3600+now.Minute()*60+now.Second()) + float64(now.Nanosecond())/1e9
		return FloatVal(secs)
	}
	m["llGetDate"] = func(_ *Sim, _ []Value) Value {
		return StringVal(time.Now().UTC().Format("2006-01-02"))
	}
	m["llGetTimestamp"] = func(_ *Sim, _ []Value) Value {
		return StringVal(time.Now().UTC().Format("2006-01-02T15:04:05.000000Z"))
	}
	m["llGetUnixTime"] = func(_ *Sim, _ []Value) Value {
		return IntVal(int32(time.Now().Unix()))
	}
	m["llSleep"] = func(_ *Sim, args []Value) Value {
		// Intentionally skip sleeping in simulation
		return Value{}
	}
	m["llSetTimerEvent"] = func(s *Sim, args []Value) Value {
		s.timer = farg(args, 0)
		return Value{}
	}

	// -- Object / World stubs ------------------------------------------------
	m["llGetKey"] = func(s *Sim, _ []Value) Value {
		return KeyVal(s.Prim.UUID)
	}
	m["llGetOwner"] = func(s *Sim, _ []Value) Value {
		return KeyVal(s.Prim.Owner)
	}
	m["llGetLinkKey"] = func(s *Sim, args []Value) Value {
		link := iarg(args, 0)
		p := s.primForLink(link)
		if p == nil {
			return KeyVal(NullKey)
		}
		return KeyVal(p.Base().UUID)
	}
	m["llGetObjectName"] = func(s *Sim, _ []Value) Value {
		s.Prim.Lock()
		defer s.Prim.Unlock()
		return StringVal(s.Prim.Name)
	}
	m["llGetObjectDesc"] = func(s *Sim, _ []Value) Value {
		s.Prim.Lock()
		defer s.Prim.Unlock()
		return StringVal(s.Prim.Desc)
	}
	m["llSetObjectName"] = func(s *Sim, args []Value) Value {
		s.Prim.Lock()
		defer s.Prim.Unlock()
		s.Prim.Name = sarg(args, 0)
		return Value{}
	}
	m["llSetObjectDesc"] = func(s *Sim, args []Value) Value {
		s.Prim.Lock()
		defer s.Prim.Unlock()
		s.Prim.Desc = sarg(args, 0)
		return Value{}
	}
	m["llMessageLinked"] = func(s *Sim, args []Value) Value {
		linknum := iarg(args, 0)
		num := iarg(args, 1)
		str := sarg(args, 2)
		id := sarg(args, 3)
		senderLink := primLinkNum(s.Prim, s.Object)
		eventArgs := []Value{IntVal(senderLink), IntVal(num), StringVal(str), KeyVal(id)}
		for _, prim := range s.linkedPrims(linknum) {
			pb := prim.Base()
			pb.Lock()
			scripts := append([]*Sim(nil), pb.Scripts...)
			pb.Unlock()
			for _, sim := range scripts {
				if sim.HasEventHandler("link_message") {
					sim.EnqueueEvent("link_message", eventArgs...)
				}
			}
		}
		return Value{}
	}
	m["llGetNumberOfPrims"] = func(s *Sim, _ []Value) Value {
		if s.Object != nil {
			return IntVal(int32(len(s.Object.Prims)))
		}
		return IntVal(1)
	}
	m["llGetPos"] = func(s *Sim, _ []Value) Value {
		s.Prim.Lock()
		defer s.Prim.Unlock()
		return PrimVecToVal(s.Prim.Pos)
	}
	m["llGetRot"] = func(s *Sim, _ []Value) Value {
		s.Prim.Lock()
		defer s.Prim.Unlock()
		return PrimRotToVal(s.Prim.Rot)
	}
	m["llSetPos"] = func(s *Sim, args []Value) Value {
		s.Prim.Lock()
		defer s.Prim.Unlock()
		s.Prim.Pos = ValToPrimVec(args[0])
		return Value{}
	}
	m["llSetRot"] = func(s *Sim, args []Value) Value {
		s.Prim.Lock()
		defer s.Prim.Unlock()
		s.Prim.Rot = ValToPrimRot(args[0])
		return Value{}
	}
	m["llGetScale"] = func(s *Sim, _ []Value) Value {
		s.Prim.Lock()
		defer s.Prim.Unlock()
		return PrimVecToVal(s.Prim.Size)
	}
	m["llSetScale"] = func(s *Sim, args []Value) Value {
		s.Prim.Lock()
		defer s.Prim.Unlock()
		s.Prim.Size = ValToPrimVec(args[0])
		return Value{}
	}
	m["llGetLocalPos"] = func(s *Sim, _ []Value) Value {
		s.Prim.Lock()
		defer s.Prim.Unlock()
		return PrimVecToVal(s.Prim.Pos)
	}
	m["llSetLocalPos"] = func(s *Sim, args []Value) Value {
		s.Prim.Lock()
		defer s.Prim.Unlock()
		s.Prim.Pos = ValToPrimVec(args[0])
		return Value{}
	}
	m["llGetLocalRot"] = func(s *Sim, _ []Value) Value {
		s.Prim.Lock()
		defer s.Prim.Unlock()
		return PrimRotToVal(s.Prim.Rot)
	}
	m["llSetLocalRot"] = func(s *Sim, args []Value) Value {
		s.Prim.Lock()
		defer s.Prim.Unlock()
		s.Prim.Rot = ValToPrimRot(args[0])
		return Value{}
	}
	m["llGetRootPosition"] = func(s *Sim, _ []Value) Value {
		if s.Object != nil && len(s.Object.Prims) > 0 {
			root := s.Object.Prims[0].Base()
			root.Lock()
			defer root.Unlock()
			return PrimVecToVal(root.Pos)
		}
		s.Prim.Lock()
		defer s.Prim.Unlock()
		return PrimVecToVal(s.Prim.Pos)
	}
	m["llGetRootRotation"] = func(s *Sim, _ []Value) Value {
		if s.Object != nil && len(s.Object.Prims) > 0 {
			root := s.Object.Prims[0].Base()
			root.Lock()
			defer root.Unlock()
			return PrimRotToVal(root.Rot)
		}
		s.Prim.Lock()
		defer s.Prim.Unlock()
		return PrimRotToVal(s.Prim.Rot)
	}
	m["llGetObjectDetails"] = func(s *Sim, args []Value) Value {
		// key id = args[0], list params = args[1]
		id := sarg(args, 0)
		world := s.World
		if world == nil && s.Object != nil {
			world = []*Object{s.Object}
		}
		target := FindPrim(id, world)
		if target == nil {
			// id not found in the world -- return empty list (SL behavior)
			return ListVal(nil)
		}
		pb := target.Base()

		// Lock once for the whole call to get a consistent snapshot.
		pb.Lock()
		name := pb.Name
		desc := pb.Desc
		pos := pb.Pos
		rot := pb.Rot
		owner := pb.Owner
		group := pb.Group
		obj := pb.Object
		pb.Unlock()

		params := larg(args, 1)
		var result []Value
		for _, p := range params {
			switch p.ToInt().ival {
			case 1: // OBJECT_NAME
				result = append(result, StringVal(name))
			case 2: // OBJECT_DESC
				result = append(result, StringVal(desc))
			case 3: // OBJECT_POS
				result = append(result, PrimVecToVal(pos))
			case 4: // OBJECT_ROT
				result = append(result, PrimRotToVal(rot))
			case 5: // OBJECT_VELOCITY
				result = append(result, VectorVal(0, 0, 0))
			case 6: // OBJECT_OWNER
				result = append(result, KeyVal(owner))
			case 7: // OBJECT_GROUP
				result = append(result, KeyVal(group))
			case 8: // OBJECT_CREATOR
				result = append(result, KeyVal(owner))
			case 9: // OBJECT_RUNNING_SCRIPT_COUNT
				result = append(result, IntVal(1))
			case 10: // OBJECT_TOTAL_SCRIPT_COUNT
				result = append(result, IntVal(1))
			case 11: // OBJECT_SCRIPT_MEMORY
				result = append(result, IntVal(65536))
			case 13: // OBJECT_ROOT -- UUID is read-only, no lock needed
				if obj != nil && len(obj.Prims) > 0 {
					result = append(result, KeyVal(obj.Prims[0].Base().UUID))
				} else {
					result = append(result, KeyVal(pb.UUID))
				}
			case 16: // OBJECT_PHYSICS
				result = append(result, IntVal(0))
			case 17: // OBJECT_PHANTOM
				result = append(result, IntVal(0))
			case 18: // OBJECT_TEMP_ON_REZ
				result = append(result, IntVal(0))
			default:
				result = append(result, IntVal(0))
			}
		}
		return ListVal(result)
	}
	m["llGetPrimitiveParams"] = func(s *Sim, args []Value) Value {
		return getPrimParams(s, s.PrimFull, larg(args, 0))
	}
	m["llSetPrimitiveParams"] = func(s *Sim, args []Value) Value {
		setPrimParams(s, s.PrimFull, larg(args, 0))
		return Value{}
	}
	m["llGetLinkPrimitiveParams"] = func(s *Sim, args []Value) Value {
		link := iarg(args, 0)
		p := s.primForLink(link)
		if p == nil {
			return ListVal(nil)
		}
		return getPrimParams(s, p, larg(args, 1))
	}
	m["llSetLinkPrimitiveParams"] = func(s *Sim, args []Value) Value {
		link := iarg(args, 0)
		p := s.primForLink(link)
		if p != nil {
			setPrimParams(s, p, larg(args, 1))
		}
		return Value{}
	}
	m["llSetLinkPrimitiveParamsFast"] = func(s *Sim, args []Value) Value {
		link := iarg(args, 0)
		p := s.primForLink(link)
		if p != nil {
			setPrimParams(s, p, larg(args, 1))
		}
		return Value{}
	}
	m["llGetRegionName"] = func(_ *Sim, _ []Value) Value {
		return StringVal("Simulator")
	}
	m["llGetSimulatorHostname"] = func(_ *Sim, _ []Value) Value {
		return StringVal("localhost")
	}
	m["llGetRegionTimeDilation"] = func(_ *Sim, _ []Value) Value {
		return FloatVal(1.0)
	}
	m["llGetRegionFPS"] = func(_ *Sim, _ []Value) Value {
		return FloatVal(45.0)
	}

	// -- Type checking --------------------------------------------------------
	m["llGetListEntryType"] = func(_ *Sim, args []Value) Value {
		l := larg(args, 0)
		i := listIdx(int(iarg(args, 1)), len(l))
		if i < 0 || i >= len(l) {
			return IntVal(0) // TYPE_INVALID
		}
		switch l[i].kind {
		case KInt:
			return IntVal(1) // TYPE_INTEGER
		case KFloat:
			return IntVal(2) // TYPE_FLOAT
		case KString:
			return IntVal(3) // TYPE_STRING
		case KKey:
			return IntVal(4) // TYPE_KEY
		case KVector:
			return IntVal(5) // TYPE_VECTOR
		case KRotation:
			return IntVal(6) // TYPE_ROTATION
		case KList:
			return IntVal(7) // TYPE_LIST
		}
		return IntVal(0)
	}

	// -- Listen --------------------------------------------------------------
	m["llListen"] = func(s *Sim, args []Value) Value {
		s.listenMu.Lock()
		if len(s.listeners) >= 65 {
			s.listenMu.Unlock()
			fmt.Fprintf(s.Out, "Too Many Listeners\n")
			s.enqueueStop()
			panic(returnSignal{})
		}
		s.nextHandle++
		h := s.nextHandle
		s.listeners = append(s.listeners, listenRecord{
			handle:  h,
			channel: iarg(args, 0),
			name:    sarg(args, 1),
			id:      sarg(args, 2),
			msg:     sarg(args, 3),
			active:  true,
		})
		s.listenMu.Unlock()
		return IntVal(h)
	}
	m["llListenRemove"] = func(s *Sim, args []Value) Value {
		h := iarg(args, 0)
		s.listenMu.Lock()
		for i, l := range s.listeners {
			if l.handle == h {
				s.listeners = append(s.listeners[:i], s.listeners[i+1:]...)
				break
			}
		}
		s.listenMu.Unlock()
		return Value{}
	}
	m["llListenControl"] = func(s *Sim, args []Value) Value {
		h := iarg(args, 0)
		active := iarg(args, 1) != 0
		s.listenMu.Lock()
		for i := range s.listeners {
			if s.listeners[i].handle == h {
				s.listeners[i].active = active
				break
			}
		}
		s.listenMu.Unlock()
		return Value{}
	}

	// -- Misc ----------------------------------------------------------------
	m["llGetScriptName"] = func(s *Sim, _ []Value) Value {
		return StringVal(s.ScriptName)
	}
	m["llResetScript"] = func(s *Sim, _ []Value) Value {
		// Re-trigger state_entry on current state
		s.EnqueueEvent("state_entry")
		panic(returnSignal{})
	}
	m["llSetScriptState"] = func(_ *Sim, _ []Value) Value { return Value{} }
	m["llGetScriptState"] = func(_ *Sim, _ []Value) Value { return IntVal(1) }
	m["llScriptProfiler"] = func(_ *Sim, _ []Value) Value { return Value{} }
	m["llPassTouches"] = func(s *Sim, args []Value) Value {
		// No effect when called from the root prim.
		if len(s.Prim.Object.Prims) == 0 || s.Prim.Object.Prims[0].Base() == s.Prim {
			return Value{}
		}
		pb := s.Prim
		pb.Lock()
		pb.PassTouches = int(iarg(args, 0))
		pb.Unlock()
		return Value{}
	}

	// Key generation stub
	m["llGenerateKey"] = func(_ *Sim, _ []Value) Value {
		return KeyVal(fmt.Sprintf("00000000-0000-0000-%04x-%012x",
			rand.Intn(0xFFFF), rand.Int63n(0xFFFFFFFFFFFF)))
	}

	// Printf-style output (lslparse extension)
	m["llOwnerSayf"] = func(s *Sim, args []Value) Value {
		if len(args) >= 1 {
			fmt.Fprintln(s.Out, args[0].String())
		}
		return Value{}
	}

	// Detected* stubs (return safe defaults)
	for _, fn := range []string{
		"llDetectedName", "llDetectedKey", "llDetectedOwner",
		"llDetectedGroup", "llDetectedType",
	} {
		fn := fn
		m[fn] = func(s *Sim, args []Value) Value {
			fmt.Fprintf(s.Out, "[sim] %s called\n", fn)
			return StringVal("")
		}
	}
	m["llDetectedPos"] = func(_ *Sim, _ []Value) Value { return VectorVal(0, 0, 0) }
	m["llDetectedRot"] = func(_ *Sim, _ []Value) Value { return RotationVal(0, 0, 0, 1) }
	m["llDetectedVel"] = func(_ *Sim, _ []Value) Value { return VectorVal(0, 0, 0) }

	// llWhile-like (infinite-loop guard not needed -- user's problem)
	// llHTTPRequest stub
	m["llHTTPRequest"] = func(s *Sim, args []Value) Value {
		fmt.Fprintf(s.Out, "[sim] HTTP %s\n", sarg(args, 0))
		return KeyVal("00000000-0000-0000-0000-000000000000")
	}

	// JSON functions (stubs)
	m["llJsonGetValue"] = func(_ *Sim, args []Value) Value {
		return StringVal("")
	}
	m["llJsonSetValue"] = func(_ *Sim, args []Value) Value {
		return StringVal("{}")
	}
	m["llJsonValueType"] = func(_ *Sim, args []Value) Value {
		return IntVal(0)
	}

	addLinksetDataBuiltins(m)
	addInventoryBuiltins(m)

	return m
}

// -- helpers -----------------------------------------------------------------

func iarg(args []Value, i int) int32 {
	if i >= len(args) {
		return 0
	}
	return args[i].ToInt().ival
}

func farg(args []Value, i int) float64 {
	if i >= len(args) {
		return 0
	}
	return args[i].ToFloat().fval
}

func sarg(args []Value, i int) string {
	if i >= len(args) {
		return ""
	}
	return args[i].String()
}

func larg(args []Value, i int) []Value {
	if i >= len(args) {
		return nil
	}
	return args[i].lval
}

func varg(args []Value, i int) [3]float64 {
	if i >= len(args) {
		return [3]float64{}
	}
	return args[i].ToVector().vval
}

func rarg(args []Value, i int) [4]float64 {
	if i >= len(args) {
		return [4]float64{0, 0, 0, 1}
	}
	return args[i].ToRotation().rval
}

// lslIndex converts an LSL index (possibly negative) to a Go index.
// Negative indices count from the end.
func lslIndex(idx int32, length int) int {
	i := int(idx)
	if i < 0 {
		i = length + i
	}
	return i
}

// listIdx converts an LSL list index (negative = from end) to a Go index.
func listIdx(i, length int) int {
	if i < 0 {
		i = length + i
	}
	return i
}

// -- PRIM_TYPE reflect helpers ------------------------------------------------

// primTaggedFields returns the non-embedded fields of a prim struct that carry
// a "prim" tag, sorted by their tag value (1-based position in the PRIM_TYPE
// parameter list).
func primTaggedFields(primIface Prim) []reflect.Value {
	rv := reflect.ValueOf(primIface)
	if rv.Kind() == reflect.Ptr {
		rv = rv.Elem()
	}
	rt := rv.Type()

	type entry struct {
		pos int
		fv  reflect.Value
	}
	var entries []entry
	for i := 0; i < rt.NumField(); i++ {
		f := rt.Field(i)
		if f.Anonymous {
			continue // skip embedded PrimBase
		}
		tag := f.Tag.Get("prim")
		if tag == "" {
			continue
		}
		pos, _ := strconv.Atoi(tag)
		entries = append(entries, entry{pos, rv.Field(i)})
	}
	sort.Slice(entries, func(a, b int) bool { return entries[a].pos < entries[b].pos })

	out := make([]reflect.Value, len(entries))
	for i, e := range entries {
		out[i] = e.fv
	}
	return out
}

// fieldToValue converts a reflect.Value holding a prim shape field to a
// simulator Value.
func fieldToValue(fv reflect.Value) Value {
	switch v := fv.Interface().(type) {
	case int:
		return IntVal(int32(v))
	case float32:
		return FloatVal(float64(v))
	case string:
		return StringVal(v)
	case Vector:
		return VectorVal(float64(v[0]), float64(v[1]), float64(v[2]))
	case Rotation:
		return RotationVal(float64(v[0]), float64(v[1]), float64(v[2]), float64(v[3]))
	}
	return Value{}
}

// setFieldFromValue writes a simulator Value into a settable reflect.Value
// holding a prim shape field.
func setFieldFromValue(fv reflect.Value, v Value) {
	switch fv.Interface().(type) {
	case int:
		fv.SetInt(int64(v.ToInt().ival))
	case float32:
		fv.SetFloat(v.ToFloat().fval)
	case string:
		fv.SetString(v.String())
	case Vector:
		vv := v.ToVector().vval
		fv.Set(reflect.ValueOf(Vector{float32(vv[0]), float32(vv[1]), float32(vv[2])}))
	case Rotation:
		rr := v.ToRotation().rval
		fv.Set(reflect.ValueOf(Rotation{float32(rr[0]), float32(rr[1]), float32(rr[2]), float32(rr[3])}))
	}
}

// primTypeGetParams builds the PRIM_TYPE return list: [integer type, field1, field2, ...]
// where the shape fields are read in prim:"N" tag order via reflection.
func primTypeGetParams(primIface Prim) []Value {
	result := []Value{IntVal(int32(primIface.Base().Type))}
	for _, fv := range primTaggedFields(primIface) {
		result = append(result, fieldToValue(fv))
	}
	return result
}

// primTypeSetParams writes PRIM_TYPE sub-parameters back into the prim's shape
// fields (in prim:"N" tag order) and returns the number of values consumed.
// params[0] is the type integer (used to update PrimBase.Type); params[1...] are
// the shape-specific fields.
func primTypeSetParams(primIface Prim, params []Value) int {
	if len(params) == 0 {
		return 0
	}
	primIface.Base().Type = int(params[0].ToInt().ival)
	consumed := 1
	for _, fv := range primTaggedFields(primIface) {
		if consumed >= len(params) {
			break
		}
		setFieldFromValue(fv, params[consumed])
		consumed++
	}
	return consumed
}

// getPrimParams implements the llGetPrimitiveParams / llGetLinkPrimitiveParams
// logic for a specific Prim.
func getPrimParams(_ *Sim, primIface Prim, params []Value) Value {
	p := primIface.Base()
	p.Lock()
	defer p.Unlock()
	var result []Value
	i := 0
	for i < len(params) {
		code := params[i].ToInt().ival
		i++
		switch code {
		case 2: // PRIM_MATERIAL
			result = append(result, IntVal(0)) // PRIM_MATERIAL_STONE stub
		case 3: // PRIM_PHYSICS
			result = append(result, IntVal(0))
		case 4: // PRIM_TEMP_ON_REZ
			result = append(result, IntVal(0))
		case 5: // PRIM_PHANTOM
			result = append(result, IntVal(0))
		case 6: // PRIM_POSITION
			result = append(result, PrimVecToVal(p.Pos))
		case 7: // PRIM_SIZE
			result = append(result, PrimVecToVal(p.Size))
		case 8: // PRIM_ROTATION
			result = append(result, PrimRotToVal(p.Rot))
		case 9: // PRIM_TYPE -- returns [type, <shape fields in prim:"N" tag order>]
			result = append(result, primTypeGetParams(primIface)...)
		case 17: // PRIM_TEXTURE -- takes face arg
			if i < len(params) {
				i++ // consume face argument
			}
			result = append(result,
				StringVal("89556747-24cb-43ed-920b-47caed15465f"), // default UUID
				VectorVal(1, 1, 0),
				VectorVal(0, 0, 0),
				FloatVal(0),
			)
		case 18: // PRIM_COLOR -- takes face arg
			if i < len(params) {
				i++ // consume face argument
			}
			result = append(result, VectorVal(1, 1, 1), FloatVal(1))
		case 19: // PRIM_BUMP_SHINY -- takes face arg
			if i < len(params) {
				i++ // consume face argument
			}
			result = append(result, IntVal(0), IntVal(0))
		case 20: // PRIM_FULLBRIGHT -- takes face arg
			if i < len(params) {
				i++ // consume face argument
			}
			result = append(result, IntVal(0))
		case 21: // PRIM_FLEXIBLE -- returns [active, softness, gravity, friction, wind, tension, force]
			result = append(result,
				IntVal(0),
				IntVal(0),
				FloatVal(0),
				FloatVal(0),
				FloatVal(0),
				FloatVal(0),
				VectorVal(0, 0, 0),
			)
		case 23: // PRIM_POINT_LIGHT -- returns [active, color, intensity, radius, falloff]
			result = append(result,
				IntVal(0),
				VectorVal(1, 1, 1),
				FloatVal(1),
				FloatVal(10),
				FloatVal(0.75),
			)
		case 27: // PRIM_NAME
			result = append(result, StringVal(p.Name))
		case 28: // PRIM_DESC
			result = append(result, StringVal(p.Desc))
		case 29: // PRIM_ROT_LOCAL
			result = append(result, PrimRotToVal(p.Rot))
		case 33: // PRIM_POS_LOCAL
			result = append(result, PrimVecToVal(p.Pos))
		case 34: // PRIM_LINK_TARGET -- takes link arg, not a get param normally
			// consume link argument
			if i < len(params) {
				i++
			}
		default:
			// unknown param, skip
		}
	}
	return ListVal(result)
}

// setPrimParams implements the llSetPrimitiveParams / llSetLinkPrimitiveParams
// logic for a specific Prim.
func setPrimParams(_ *Sim, primIface Prim, params []Value) {
	p := primIface.Base()
	p.Lock()
	defer p.Unlock()
	i := 0
	for i < len(params) {
		code := params[i].ToInt().ival
		i++
		switch code {
		case 3: // PRIM_PHYSICS
			// stub -- no physics state tracked
			if i < len(params) {
				i++
			}
		case 4: // PRIM_TEMP_ON_REZ
			if i < len(params) {
				i++
			}
		case 5: // PRIM_PHANTOM
			if i < len(params) {
				i++
			}
		case 6: // PRIM_POSITION
			if i < len(params) {
				p.Pos = ValToPrimVec(params[i])
				i++
			}
		case 7: // PRIM_SIZE
			if i < len(params) {
				p.Size = ValToPrimVec(params[i])
				i++
			}
		case 8: // PRIM_ROTATION
			if i < len(params) {
				p.Rot = ValToPrimRot(params[i])
				i++
			}
		case 9: // PRIM_TYPE -- [type, <shape fields in prim:"N" tag order>]
			consumed := primTypeSetParams(primIface, params[i:])
			i += consumed
		case 17: // PRIM_TEXTURE -- [face, tex, repeats, offsets, rot]
			// 5 args after the code
			const texArgs = 5
			end := i + texArgs
			if end > len(params) {
				end = len(params)
			}
			i = end
		case 18: // PRIM_COLOR -- [face, color, alpha]
			const colArgs = 3
			end := i + colArgs
			if end > len(params) {
				end = len(params)
			}
			i = end
		case 19: // PRIM_BUMP_SHINY -- [face, shiny, bump]
			const bsArgs = 3
			end := i + bsArgs
			if end > len(params) {
				end = len(params)
			}
			i = end
		case 20: // PRIM_FULLBRIGHT -- [face, enable]
			const fbArgs = 2
			end := i + fbArgs
			if end > len(params) {
				end = len(params)
			}
			i = end
		case 21: // PRIM_FLEXIBLE -- [active, softness, gravity, friction, wind, tension, force]
			const flexArgs = 7
			end := i + flexArgs
			if end > len(params) {
				end = len(params)
			}
			i = end
		case 23: // PRIM_POINT_LIGHT -- [active, color, intensity, radius, falloff]
			const plArgs = 5
			end := i + plArgs
			if end > len(params) {
				end = len(params)
			}
			i = end
		case 27: // PRIM_NAME
			if i < len(params) {
				p.Name = params[i].String()
				i++
			}
		case 28: // PRIM_DESC
			if i < len(params) {
				p.Desc = params[i].String()
				i++
			}
		case 29: // PRIM_ROT_LOCAL
			if i < len(params) {
				p.Rot = ValToPrimRot(params[i])
				i++
			}
		case 33: // PRIM_POS_LOCAL
			if i < len(params) {
				p.Pos = ValToPrimVec(params[i])
				i++
			}
		case 34: // PRIM_LINK_TARGET -- consume link arg only; does not change the target in sim
			if i < len(params) {
				i++
			}
		default:
			// unknown param -- skip one argument conservatively
			if i < len(params) {
				i++
			}
		}
	}
}

// -- Linkset Data ------------------------------------------------------------

// fireLinksetDataEvent delivers a linkset_data event to all scripts in the
// object.  action is one of the LINKSETDATA_* action constants (0-3).
func fireLinksetDataEvent(s *Sim, action int32, name, value string) {
	evArgs := []Value{IntVal(action), StringVal(name), StringVal(value)}
	for _, prim := range s.Object.Prims {
		pb := prim.Base()
		pb.Lock()
		scripts := append([]*Sim(nil), pb.Scripts...)
		pb.Unlock()
		for _, sim := range scripts {
			sim.EnqueueEvent("linkset_data", evArgs...)
		}
	}
}

// ldUsed returns the total bytes consumed in obj's linkset datastore.
// Each key and value is counted as NUL-terminated: len(key)+1+len(value)+1.
// Must be called while obj.ldMu is held (at minimum for reading).
func ldUsed(obj *Object) int {
	total := 0
	for k, entry := range obj.LinksetData {
		total += len(k) + 1 + len(entry.Value) + 1
	}
	return total
}

// LdMaxBytes is the maximum number of bytes the linkset datastore may hold.
// It is a variable so tests can reduce it to exercise the limit logic.
var LdMaxBytes = 131072 // 128 KB

// addLinksetDataBuiltins registers all ll*LinksetData* functions.
func addLinksetDataBuiltins(m map[string]func(*Sim, []Value) Value) {
	m["llLinksetDataWrite"] = func(s *Sim, args []Value) Value {
		name, value := sarg(args, 0), sarg(args, 1)
		obj := s.Object
		if value == "" {
			// Empty value -> delete the key.
			obj.ldMu.Lock()
			entry, exists := obj.LinksetData[name]
			if exists {
				if entry.Pass != "" {
					obj.ldMu.Unlock()
					return IntVal(2) // LINKSETDATA_EPROTECTED
				}
				delete(obj.LinksetData, name)
			}
			obj.ldMu.Unlock()
			if exists {
				fireLinksetDataEvent(s, 2, name, "") // LINKSETDATA_DELETE
			}
			return IntVal(0)
		}
		obj.ldMu.Lock()
		if obj.LinksetData == nil {
			obj.LinksetData = make(map[string]LinksetEntry)
		}
		existing, exists := obj.LinksetData[name]
		if exists && existing.Pass != "" {
			obj.ldMu.Unlock()
			return IntVal(2) // LINKSETDATA_EPROTECTED
		}
		// Check space.  For an update, the old value+NUL bytes are freed first.
		// For a new key, the key name+NUL bytes are also charged.
		used := ldUsed(obj)
		if exists {
			used -= len(existing.Value) + 1 // free old value+NUL
		} else {
			used += len(name) + 1 // new key: charge key name+NUL
		}
		if used+len(value)+1 > LdMaxBytes {
			obj.ldMu.Unlock()
			return IntVal(1) // LINKSETDATA_EMEMORY
		}
		obj.LinksetData[name] = LinksetEntry{Value: value}
		obj.ldMu.Unlock()
		fireLinksetDataEvent(s, 1, name, value) // LINKSETDATA_UPDATE
		return IntVal(0)
	}

	m["llLinksetDataWriteProtected"] = func(s *Sim, args []Value) Value {
		name, value, pass := sarg(args, 0), sarg(args, 1), sarg(args, 2)
		obj := s.Object
		if value == "" {
			obj.ldMu.Lock()
			existing, exists := obj.LinksetData[name]
			if exists && existing.Pass != pass {
				obj.ldMu.Unlock()
				return IntVal(2) // LINKSETDATA_EPROTECTED
			}
			if exists {
				delete(obj.LinksetData, name)
			}
			obj.ldMu.Unlock()
			if exists {
				fireLinksetDataEvent(s, 2, name, "") // LINKSETDATA_DELETE
			}
			return IntVal(0)
		}
		obj.ldMu.Lock()
		if obj.LinksetData == nil {
			obj.LinksetData = make(map[string]LinksetEntry)
		}
		existing, exists := obj.LinksetData[name]
		if exists && existing.Pass != pass {
			obj.ldMu.Unlock()
			return IntVal(2) // LINKSETDATA_EPROTECTED
		}
		// Check space.  For an update, the old value+NUL bytes are freed first.
		// For a new key, the key name+NUL bytes are also charged.
		used := ldUsed(obj)
		if exists {
			used -= len(existing.Value) + 1 // free old value+NUL
		} else {
			used += len(name) + 1 // new key: charge key name+NUL
		}
		if used+len(value)+1 > LdMaxBytes {
			obj.ldMu.Unlock()
			return IntVal(1) // LINKSETDATA_EMEMORY
		}
		obj.LinksetData[name] = LinksetEntry{Value: value, Pass: pass}
		obj.ldMu.Unlock()
		fireLinksetDataEvent(s, 1, name, value) // LINKSETDATA_UPDATE
		return IntVal(0)
	}

	m["llLinksetDataRead"] = func(s *Sim, args []Value) Value {
		name := sarg(args, 0)
		obj := s.Object
		obj.ldMu.RLock()
		entry, ok := obj.LinksetData[name]
		obj.ldMu.RUnlock()
		if !ok || entry.Pass != "" {
			return StringVal("")
		}
		return StringVal(entry.Value)
	}

	m["llLinksetDataReadProtected"] = func(s *Sim, args []Value) Value {
		name, pass := sarg(args, 0), sarg(args, 1)
		obj := s.Object
		obj.ldMu.RLock()
		entry, ok := obj.LinksetData[name]
		obj.ldMu.RUnlock()
		if !ok || entry.Pass != pass {
			return StringVal("")
		}
		return StringVal(entry.Value)
	}

	m["llLinksetDataDelete"] = func(s *Sim, args []Value) Value {
		name := sarg(args, 0)
		obj := s.Object
		obj.ldMu.Lock()
		existing, exists := obj.LinksetData[name]
		if exists && existing.Pass != "" {
			obj.ldMu.Unlock()
			return Value{}
		}
		delete(obj.LinksetData, name)
		obj.ldMu.Unlock()
		if exists {
			fireLinksetDataEvent(s, 2, name, "") // LINKSETDATA_DELETE
		}
		return Value{}
	}

	m["llLinksetDataDeleteProtected"] = func(s *Sim, args []Value) Value {
		name, pass := sarg(args, 0), sarg(args, 1)
		obj := s.Object
		obj.ldMu.Lock()
		existing, exists := obj.LinksetData[name]
		if exists && existing.Pass != pass {
			obj.ldMu.Unlock()
			return Value{}
		}
		delete(obj.LinksetData, name)
		obj.ldMu.Unlock()
		if exists {
			fireLinksetDataEvent(s, 2, name, "") // LINKSETDATA_DELETE
		}
		return Value{}
	}

	m["llLinksetDataDeleteFound"] = func(s *Sim, args []Value) Value {
		pattern, pass := sarg(args, 0), sarg(args, 1)
		re, err := regexp.Compile(pattern)
		if err != nil {
			return ListVal([]Value{IntVal(0), IntVal(0)})
		}
		obj := s.Object
		obj.ldMu.Lock()
		var deleted []string
		var skipped int32
		for k, entry := range obj.LinksetData {
			if !re.MatchString(k) {
				continue
			}
			if entry.Pass != "" && entry.Pass != pass {
				skipped++
				continue
			}
			deleted = append(deleted, k)
		}
		for _, k := range deleted {
			delete(obj.LinksetData, k)
		}
		obj.ldMu.Unlock()
		if len(deleted) > 0 {
			sort.Strings(deleted)
			fireLinksetDataEvent(s, 3, strings.Join(deleted, ","), "") // LINKSETDATA_MULTIDELETE
		}
		return ListVal([]Value{IntVal(int32(len(deleted))), IntVal(skipped)})
	}

	m["llLinksetDataReset"] = func(s *Sim, args []Value) Value {
		obj := s.Object
		obj.ldMu.Lock()
		obj.LinksetData = make(map[string]LinksetEntry)
		obj.ldMu.Unlock()
		fireLinksetDataEvent(s, 0, "", "") // LINKSETDATA_RESET
		return Value{}
	}

	// llLinksetDataAvailable returns bytes free in the datastore.
	m["llLinksetDataAvailable"] = func(s *Sim, _ []Value) Value {
		obj := s.Object
		obj.ldMu.RLock()
		used := ldUsed(obj)
		obj.ldMu.RUnlock()
		avail := LdMaxBytes - used
		if avail < 0 {
			avail = 0
		}
		return IntVal(int32(avail))
	}

	m["llLinksetDataCountKeys"] = func(s *Sim, _ []Value) Value {
		obj := s.Object
		obj.ldMu.RLock()
		n := int32(len(obj.LinksetData))
		obj.ldMu.RUnlock()
		return IntVal(n)
	}

	m["llLinksetDataCountFound"] = func(s *Sim, args []Value) Value {
		pattern := sarg(args, 0)
		re, err := regexp.Compile(pattern)
		if err != nil {
			return IntVal(0)
		}
		obj := s.Object
		obj.ldMu.RLock()
		var n int32
		for k := range obj.LinksetData {
			if re.MatchString(k) {
				n++
			}
		}
		obj.ldMu.RUnlock()
		return IntVal(n)
	}

	// llLinksetDataListKeys returns a sorted slice of keys starting at first,
	// up to count items (count <= 0 means all remaining).
	m["llLinksetDataListKeys"] = func(s *Sim, args []Value) Value {
		first, count := iarg(args, 0), iarg(args, 1)
		obj := s.Object
		obj.ldMu.RLock()
		keys := make([]string, 0, len(obj.LinksetData))
		for k := range obj.LinksetData {
			keys = append(keys, k)
		}
		obj.ldMu.RUnlock()
		sort.Strings(keys)
		if int(first) >= len(keys) {
			return ListVal(nil)
		}
		keys = keys[first:]
		if count > 0 && int(count) < len(keys) {
			keys = keys[:count]
		}
		vals := make([]Value, len(keys))
		for i, k := range keys {
			vals[i] = StringVal(k)
		}
		return ListVal(vals)
	}

	// llLinksetDataFindKeys returns a sorted slice of keys matching regex,
	// starting at first, up to count items (count <= 0 means all remaining).
	m["llLinksetDataFindKeys"] = func(s *Sim, args []Value) Value {
		pattern := sarg(args, 0)
		first, count := iarg(args, 1), iarg(args, 2)
		re, err := regexp.Compile(pattern)
		if err != nil {
			return ListVal(nil)
		}
		obj := s.Object
		obj.ldMu.RLock()
		var keys []string
		for k := range obj.LinksetData {
			if re.MatchString(k) {
				keys = append(keys, k)
			}
		}
		obj.ldMu.RUnlock()
		sort.Strings(keys)
		if int(first) >= len(keys) {
			return ListVal(nil)
		}
		keys = keys[first:]
		if count > 0 && int(count) < len(keys) {
			keys = keys[:count]
		}
		vals := make([]Value, len(keys))
		for i, k := range keys {
			vals[i] = StringVal(k)
		}
		return ListVal(vals)
	}
}

// -- Inventory builtins -------------------------------------------------------

// shoutDebug writes msg to s.Out prefixed with "[DEBUG]" to simulate a
// message shouted on DEBUG_CHANNEL.
func shoutDebug(s *Sim, msg string) {
	fmt.Fprintf(s.Out, "[DEBUG] %s\n", msg)
}

// invFindItem returns the index of the item with the given name in
// pb.Inventory, or -1 if not found.  The caller must hold pb.mu.
func invFindItem(pb *PrimBase, name string) int {
	for i := range pb.Inventory {
		if pb.Inventory[i].Name == name {
			return i
		}
	}
	return -1
}

func addInventoryBuiltins(m map[string]func(*Sim, []Value) Value) {
	m["llGetInventoryAcquireTime"] = func(s *Sim, args []Value) Value {
		name := sarg(args, 0)
		pb := s.Prim
		pb.Lock()
		idx := invFindItem(pb, name)
		if idx < 0 {
			pb.Unlock()
			shoutDebug(s, "llGetInventoryAcquireTime: item not found: "+name)
			return StringVal("")
		}
		t := pb.Inventory[idx].Time
		pb.Unlock()
		return StringVal(t)
	}

	m["llGetInventoryCreator"] = func(s *Sim, args []Value) Value {
		name := sarg(args, 0)
		pb := s.Prim
		pb.Lock()
		idx := invFindItem(pb, name)
		if idx < 0 {
			pb.Unlock()
			shoutDebug(s, "llGetInventoryCreator: item not found: "+name)
			return KeyVal(NullKey)
		}
		c := pb.Inventory[idx].Creator
		pb.Unlock()
		return KeyVal(c)
	}

	m["llGetInventoryDesc"] = func(s *Sim, args []Value) Value {
		name := sarg(args, 0)
		pb := s.Prim
		pb.Lock()
		idx := invFindItem(pb, name)
		if idx < 0 {
			pb.Unlock()
			shoutDebug(s, "llGetInventoryDesc: item not found: "+name)
			return StringVal("")
		}
		d := pb.Inventory[idx].Desc
		pb.Unlock()
		return StringVal(d)
	}

	// llGetInventoryKey returns the UUID of the named item, or NULL_KEY if the
	// item is not in inventory or does not have copy+modify+transfer permissions.
	m["llGetInventoryKey"] = func(s *Sim, args []Value) Value {
		name := sarg(args, 0)
		pb := s.Prim
		pb.Lock()
		idx := invFindItem(pb, name)
		if idx < 0 {
			pb.Unlock()
			return KeyVal(NullKey) // no error shout per spec
		}
		item := pb.Inventory[idx]
		pb.Unlock()
		need := PermCopy | PermModify | PermTransfer
		if item.Perms[MaskOwner]&need != need {
			return KeyVal(NullKey)
		}
		return KeyVal(item.UUID)
	}

	// llGetInventoryName returns the name of item number (0-based) of the given
	// type, or "" if there are fewer items.  No error is shouted.
	m["llGetInventoryName"] = func(s *Sim, args []Value) Value {
		invType := int(iarg(args, 0))
		number := int(iarg(args, 1))
		pb := s.Prim
		pb.Lock()
		defer pb.Unlock()
		count := 0
		for _, item := range pb.Inventory {
			if invType == InventoryAll || item.Type == invType {
				if count == number {
					return StringVal(item.Name)
				}
				count++
			}
		}
		return StringVal("")
	}

	m["llGetInventoryNumber"] = func(s *Sim, args []Value) Value {
		invType := int(iarg(args, 0))
		pb := s.Prim
		pb.Lock()
		defer pb.Unlock()
		count := int32(0)
		for _, item := range pb.Inventory {
			if invType == InventoryAll || item.Type == invType {
				count++
			}
		}
		return IntVal(count)
	}

	m["llGetInventoryPermMask"] = func(s *Sim, args []Value) Value {
		name := sarg(args, 0)
		category := int(iarg(args, 1))
		pb := s.Prim
		pb.Lock()
		idx := invFindItem(pb, name)
		if idx < 0 {
			pb.Unlock()
			shoutDebug(s, "llGetInventoryPermMask: item not found: "+name)
			return IntVal(0)
		}
		perm := 0
		if category >= 0 && category < len(pb.Inventory[idx].Perms) {
			perm = pb.Inventory[idx].Perms[category]
		}
		pb.Unlock()
		return IntVal(int32(perm))
	}

	// llGetInventoryType returns the type of the named item, or INVENTORY_NONE
	// if not found.  No error is shouted per spec.
	m["llGetInventoryType"] = func(s *Sim, args []Value) Value {
		name := sarg(args, 0)
		pb := s.Prim
		pb.Lock()
		idx := invFindItem(pb, name)
		if idx < 0 {
			pb.Unlock()
			return IntVal(InventoryNone)
		}
		t := pb.Inventory[idx].Type
		pb.Unlock()
		return IntVal(int32(t))
	}

	m["llRemoveInventory"] = func(s *Sim, args []Value) Value {
		name := sarg(args, 0)
		pb := s.Prim
		pb.Lock()
		// Remove from Inventory slice.
		for i, item := range pb.Inventory {
			if item.Name == name {
				pb.Inventory = append(pb.Inventory[:i], pb.Inventory[i+1:]...)
				break
			}
		}
		// If the removed item is this script, also remove from Scripts and stop.
		if name == s.ScriptName {
			for i, sim := range pb.Scripts {
				if sim == s {
					pb.Scripts = append(pb.Scripts[:i], pb.Scripts[i+1:]...)
					break
				}
			}
			pb.Unlock()
			s.enqueueStop()
			panic(returnSignal{}) // interrupt execution immediately
		}
		pb.Unlock()
		return Value{}
	}

	m["llSetInventoryPermMask"] = func(s *Sim, args []Value) Value {
		name := sarg(args, 0)
		category := int(iarg(args, 1))
		mask := int(iarg(args, 2))
		pb := s.Prim
		pb.Lock()
		idx := invFindItem(pb, name)
		if idx >= 0 && category >= 0 && category < len(pb.Inventory[idx].Perms) {
			pb.Inventory[idx].Perms[category] = mask
		}
		pb.Unlock()
		return Value{}
	}

	// llAllowInventoryDrop only applies to avatars; no-op in the simulator.
	m["llAllowInventoryDrop"] = func(_ *Sim, _ []Value) Value { return Value{} }

	// llGiveAgentInventory informs the user what inventory item was given.
	m["llGiveAgentInventory"] = func(s *Sim, args []Value) Value {
		avatarID := sarg(args, 0)
		name := sarg(args, 1)
		pb := s.Prim
		pb.Lock()
		idx := invFindItem(pb, name)
		if idx < 0 {
			pb.Unlock()
			shoutDebug(s, "llGiveAgentInventory: item not found: "+name)
			return Value{}
		}
		itemType := pb.Inventory[idx].Type
		pb.Unlock()
		fmt.Fprintf(s.Out, "Giving %s (type %d) to %s\n", name, itemType, avatarID)
		return Value{}
	}

	// llGiveInventory gives a copy of an inventory item to another object.
	// Scripts given are disabled and do not run.
	m["llGiveInventory"] = func(s *Sim, args []Value) Value {
		targetID := sarg(args, 0)
		name := sarg(args, 1)
		pb := s.Prim
		pb.Lock()
		idx := invFindItem(pb, name)
		if idx < 0 {
			pb.Unlock()
			shoutDebug(s, "llGiveInventory: item not found: "+name)
			return Value{}
		}
		itemType := pb.Inventory[idx].Type
		pb.Unlock()
		fmt.Fprintf(s.Out, "Giving %s (type %d) to %s\n", name, itemType, targetID)
		return Value{}
	}

	// llGiveInventoryList gives a list of inventory items to a target.
	// Scripts given are disabled and do not run.
	m["llGiveInventoryList"] = func(s *Sim, args []Value) Value {
		targetID := sarg(args, 0)
		folderName := sarg(args, 1)
		items := larg(args, 2)
		names := make([]string, 0, len(items))
		for _, v := range items {
			names = append(names, v.String())
		}
		fmt.Fprintf(s.Out, "Giving inventory list %q to %s: %v\n", folderName, targetID, names)
		return Value{}
	}

	// llRemoteLoadScriptPin is a stub.  In a full simulation it would compile
	// and run a script in the target object.
	m["llRemoteLoadScriptPin"] = func(_ *Sim, _ []Value) Value { return Value{} }

	// llSetRemoteScriptAccessPin sets the pin that allows remote script loading.
	// The simulator tracks no per-prim pin state, so this is a no-op.
	m["llSetRemoteScriptAccessPin"] = func(_ *Sim, _ []Value) Value { return Value{} }
}
