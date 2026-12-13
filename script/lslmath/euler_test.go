package lslmath

import (
	"bufio"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
)

// measured reads a file of cases measured in Second Life: float32 bit
// patterns in hex, the inputs and then the results.
func measured(t *testing.T, name string, width int) [][]uint32 {
	t.Helper()
	fh, err := os.Open("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	defer fh.Close()
	var rows [][]uint32
	sc := bufio.NewScanner(fh)
	for sc.Scan() {
		line := sc.Text()
		if line == "" || line[0] == '#' {
			continue
		}
		f := strings.Fields(line)
		if len(f) != width {
			t.Fatalf("%s: %q has %d fields, want %d", name, line, len(f), width)
		}
		row := make([]uint32, width)
		for i, s := range f {
			u, err := strconv.ParseUint(s, 16, 32)
			if err != nil {
				t.Fatalf("%s: %q: %v", name, line, err)
			}
			row[i] = uint32(u)
		}
		rows = append(rows, row)
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return rows
}

// TestLLEuler2Rot checks LLEuler2Rot against Second Life bit for bit, on
// every case in testdata/euler2rot.txt.  Each was measured in Second Life with
// the script pasted raw, and read out through exact arithmetic, never through
// LSL's six-decimal float printing.  A new case has to come from Second Life
// too; do not paste in what the code prints.
func TestLLEuler2Rot(t *testing.T) {
	rows := measured(t, "euler2rot.txt", 7)
	if len(rows) < 2000 {
		t.Fatalf("only %d cases", len(rows))
	}
	bad := 0
	for _, r := range rows {
		in := [3]float32{math.Float32frombits(r[0]), math.Float32frombits(r[1]), math.Float32frombits(r[2])}
		q := LLEuler2Rot(in)
		got := [4]uint32{math.Float32bits(q.X), math.Float32bits(q.Y), math.Float32bits(q.Z), math.Float32bits(q.S)}
		if want := [4]uint32{r[3], r[4], r[5], r[6]}; got != want {
			if bad++; bad <= 10 {
				t.Errorf("LLEuler2Rot(%08x %08x %08x) = %08x, want %08x", r[0], r[1], r[2], got, want)
			}
		}
	}
	if bad > 0 {
		t.Errorf("%d of %d cases differ from Second Life", bad, len(rows))
	}
}

// TestLLRot2Euler checks LLRot2Euler against Second Life bit for bit, the
// same way.
func TestLLRot2Euler(t *testing.T) {
	rows := measured(t, "rot2euler.txt", 7)
	if len(rows) < 2000 {
		t.Fatalf("only %d cases", len(rows))
	}
	bad := 0
	for _, r := range rows {
		in := Quaternion{
			X: math.Float32frombits(r[0]), Y: math.Float32frombits(r[1]),
			Z: math.Float32frombits(r[2]), S: math.Float32frombits(r[3]),
		}
		v := LLRot2Euler(in)
		got := [3]uint32{math.Float32bits(v[0]), math.Float32bits(v[1]), math.Float32bits(v[2])}
		if want := [3]uint32{r[4], r[5], r[6]}; got != want {
			if bad++; bad <= 10 {
				t.Errorf("LLRot2Euler(%08x %08x %08x %08x) = %08x, want %08x", r[0], r[1], r[2], r[3], got, want)
			}
		}
	}
	if bad > 0 {
		t.Errorf("%d of %d cases differ from Second Life", bad, len(rows))
	}
}

// TestTrigCorrectlyRounded spot-checks the big-float trig against values
// known to 30 digits, at points where a sloppier function gets the last bit
// wrong or the wrong zero.
func TestTrigCorrectlyRounded(t *testing.T) {
	check := func(name string, got, want float64) {
		t.Helper()
		if math.Float64bits(got) != math.Float64bits(want) {
			t.Errorf("%s = %x (%.17g), want %x (%.17g)", name,
				math.Float64bits(got), got, math.Float64bits(want), want)
		}
	}
	s, c := sincos(1)
	check("sin(1)", s, 0x1.aed548f090ceep-1)
	check("cos(1)", c, 0x1.14a280fb5068cp-1)
	s, c = sincos(-16097821696) // the radians every unrepresentable angle becomes
	check("sin(-16097821696)", s, 0x1.b1e9939a34496p-2)
	check("cos(-16097821696)", c, 0x1.cfc2be8c3a763p-1)
	s, c = sincos(math.Copysign(0, -1))
	check("sin(-0)", s, math.Copysign(0, -1))
	check("cos(-0)", c, 1)
	check("asin(1)", asin(1), math.Pi/2)
	check("asin(-1)", asin(-1), -math.Pi/2)
	check("asin(0.5)", asin(0.5), 0x1.0c152382d7366p-1)
	check("atan2(1, 1)", atan2(1, 1), math.Pi/4)
	check("atan2(0, -1)", atan2(0, -1), math.Pi)
	check("atan2(-0, -1)", atan2(math.Copysign(0, -1), -1), -math.Pi)
	check("atan2(-0, 1)", atan2(math.Copysign(0, -1), 1), math.Copysign(0, -1))
	check("atan2(1, 0)", atan2(1, 0), math.Pi/2)
	check("atan2(-2, 3)", atan2(-2, 3), -0x1.2d0ead6066395p-1)
	if v := asin(1.5); v == v {
		t.Errorf("asin(1.5) = %v, want NaN", v)
	}
}
