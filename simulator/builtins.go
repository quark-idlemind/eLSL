package simulator

import (
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/quark-idlemind/elsl/simulator/lsl"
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
		for _, obj := range s.World.snapshot() {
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
		if s.World == nil {
			return Value{}
		}
		prim := s.World.FindPrim(target)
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
	// llDialog (Category H): show a button dialog to an avatar.  The reply
	// arrives as a listen on the given channel once a driver answers it.
	m["llDialog"] = func(s *Sim, args []Value) Value {
		avatar := sarg(args, 0)
		msg := sarg(args, 1)
		channel := iarg(args, 3)
		var buttons []string
		for _, b := range larg(args, 2) {
			buttons = append(buttons, b.String())
		}
		if len(buttons) == 0 {
			buttons = []string{"OK"} // SL shows a lone OK button for an empty list
		}
		fmt.Fprintf(s.Out, "[dialog] to %s ch %d: %s %v\n", avatar, channel, msg, buttons)
		if s.World != nil {
			s.World.AddDialog(&PendingDialog{
				Agent: avatar, Channel: channel, Message: msg,
				Buttons: buttons, Source: s.Prim,
			})
		}
		return Value{}
	}

	// llTextBox (Category H): show a text-entry box to an avatar; the typed text
	// arrives as a listen on the given channel.
	m["llTextBox"] = func(s *Sim, args []Value) Value {
		avatar := sarg(args, 0)
		msg := sarg(args, 1)
		channel := iarg(args, 2)
		fmt.Fprintf(s.Out, "[textbox] to %s ch %d: %s\n", avatar, channel, msg)
		if s.World != nil {
			s.World.AddDialog(&PendingDialog{
				Agent: avatar, Channel: channel, Message: msg,
				Source: s.Prim, TextBox: true,
			})
		}
		return Value{}
	}
	m["llSetText"] = func(s *Sim, args []Value) Value {
		// llSetText(string text, vector color, float alpha) -- stored as data.
		c := varg(args, 1)
		s.Prim.Lock()
		s.Prim.Text = sarg(args, 0)
		s.Prim.TextColor = Vector{float32(c[0]), float32(c[1]), float32(c[2])}
		s.Prim.TextAlpha = float32(farg(args, 2))
		s.Prim.Unlock()
		return Value{}
	}

	// -- Math ----------------------------------------------------------------
	m["llAbs"] = func(_ *Sim, args []Value) Value {
		return fromLSLInt(lsl.LLAbs(toLSLInt(args, 0)))
	}
	m["llFabs"] = func(_ *Sim, args []Value) Value {
		return fromLSLFloat(lsl.LLFabs(toLSLFloat(args, 0)))
	}
	m["llSqrt"] = func(_ *Sim, args []Value) Value {
		return fromLSLFloat(lsl.LLSqrt(toLSLFloat(args, 0)))
	}
	m["llPow"] = func(_ *Sim, args []Value) Value {
		return fromLSLFloat(lsl.LLPow(toLSLFloat(args, 0), toLSLFloat(args, 1)))
	}
	m["llFloor"] = func(_ *Sim, args []Value) Value {
		return fromLSLInt(lsl.LLFloor(toLSLFloat(args, 0)))
	}
	m["llCeil"] = func(_ *Sim, args []Value) Value {
		return fromLSLInt(lsl.LLCeil(toLSLFloat(args, 0)))
	}
	m["llRound"] = func(_ *Sim, args []Value) Value {
		return fromLSLInt(lsl.LLRound(toLSLFloat(args, 0)))
	}
	m["llLog"] = func(_ *Sim, args []Value) Value {
		return fromLSLFloat(lsl.LLLog(toLSLFloat(args, 0)))
	}
	m["llLog10"] = func(_ *Sim, args []Value) Value {
		return fromLSLFloat(lsl.LLLog10(toLSLFloat(args, 0)))
	}
	m["llSin"] = func(_ *Sim, args []Value) Value {
		return fromLSLFloat(lsl.LLSin(toLSLFloat(args, 0)))
	}
	m["llCos"] = func(_ *Sim, args []Value) Value {
		return fromLSLFloat(lsl.LLCos(toLSLFloat(args, 0)))
	}
	m["llTan"] = func(_ *Sim, args []Value) Value {
		return fromLSLFloat(lsl.LLTan(toLSLFloat(args, 0)))
	}
	m["llAsin"] = func(_ *Sim, args []Value) Value {
		return fromLSLFloat(lsl.LLAsin(toLSLFloat(args, 0)))
	}
	m["llAcos"] = func(_ *Sim, args []Value) Value {
		return fromLSLFloat(lsl.LLAcos(toLSLFloat(args, 0)))
	}
	m["llAtan2"] = func(_ *Sim, args []Value) Value {
		return fromLSLFloat(lsl.LLAtan2(toLSLFloat(args, 0), toLSLFloat(args, 1)))
	}
	m["llFrand"] = func(_ *Sim, args []Value) Value {
		return fromLSLFloat(lsl.LLFrand(toLSLFloat(args, 0)))
	}
	m["llModPow"] = func(_ *Sim, args []Value) Value {
		return fromLSLInt(lsl.LLModPow(toLSLInt(args, 0), toLSLInt(args, 1), toLSLInt(args, 2)))
	}

	// -- String --------------------------------------------------------------
	m["llStringLength"] = func(_ *Sim, args []Value) Value {
		return fromLSLInt(lsl.LLStringLength(toLSLString(args, 0)))
	}
	m["llGetSubString"] = func(_ *Sim, args []Value) Value {
		return fromLSLString(lsl.LLGetSubString(toLSLString(args, 0), toLSLInt(args, 1), toLSLInt(args, 2)))
	}
	m["llDeleteSubString"] = func(_ *Sim, args []Value) Value {
		return fromLSLString(lsl.LLDeleteSubString(toLSLString(args, 0), toLSLInt(args, 1), toLSLInt(args, 2)))
	}
	m["llInsertString"] = func(_ *Sim, args []Value) Value {
		return fromLSLString(lsl.LLInsertString(toLSLString(args, 0), toLSLInt(args, 1), toLSLString(args, 2)))
	}
	m["llSubStringIndex"] = func(_ *Sim, args []Value) Value {
		return fromLSLInt(lsl.LLSubStringIndex(toLSLString(args, 0), toLSLString(args, 1)))
	}
	m["llChar"] = func(_ *Sim, args []Value) Value {
		return fromLSLString(lsl.LLChar(toLSLInt(args, 0)))
	}
	m["llOrd"] = func(_ *Sim, args []Value) Value {
		return fromLSLInt(lsl.LLOrd(toLSLString(args, 0), toLSLInt(args, 1)))
	}
	m["llToUpper"] = func(_ *Sim, args []Value) Value {
		return fromLSLString(lsl.LLToUpper(toLSLString(args, 0)))
	}
	m["llToLower"] = func(_ *Sim, args []Value) Value {
		return fromLSLString(lsl.LLToLower(toLSLString(args, 0)))
	}
	m["llStringTrim"] = func(_ *Sim, args []Value) Value {
		return fromLSLString(lsl.LLStringTrim(toLSLString(args, 0), toLSLInt(args, 1)))
	}
	m["llStringToBase64"] = func(_ *Sim, args []Value) Value {
		return fromLSLString(lsl.LLStringToBase64(toLSLString(args, 0)))
	}
	m["llBase64ToString"] = func(_ *Sim, args []Value) Value {
		return fromLSLString(lsl.LLBase64ToString(toLSLString(args, 0)))
	}
	m["llEscapeURL"] = func(_ *Sim, args []Value) Value {
		return fromLSLString(lsl.LLEscapeURL(toLSLString(args, 0)))
	}
	m["llUnescapeURL"] = func(_ *Sim, args []Value) Value {
		return fromLSLString(lsl.LLUnescapeURL(toLSLString(args, 0)))
	}
	m["llSHA1String"] = func(_ *Sim, args []Value) Value {
		return fromLSLString(lsl.LLSHA1String(toLSLString(args, 0)))
	}
	m["llSHA256String"] = func(_ *Sim, args []Value) Value {
		return fromLSLString(lsl.LLSHA256String(toLSLString(args, 0)))
	}
	m["llMD5String"] = func(_ *Sim, args []Value) Value {
		return fromLSLString(lsl.LLMD5String(toLSLString(args, 0), toLSLInt(args, 1)))
	}
	m["llComputeHash"] = func(_ *Sim, args []Value) Value {
		return fromLSLString(lsl.LLComputeHash(toLSLString(args, 0), toLSLString(args, 1)))
	}
	m["llHMAC"] = func(_ *Sim, args []Value) Value {
		return fromLSLString(lsl.LLHMAC(toLSLString(args, 0), toLSLString(args, 1), toLSLString(args, 2)))
	}
	m["llHash"] = func(_ *Sim, args []Value) Value {
		return fromLSLInt(lsl.LLHash(toLSLString(args, 0)))
	}
	m["llSignRSA"] = func(_ *Sim, args []Value) Value {
		return fromLSLString(lsl.LLSignRSA(toLSLString(args, 0), toLSLString(args, 1), toLSLString(args, 2)))
	}
	m["llVerifyRSA"] = func(_ *Sim, args []Value) Value {
		return fromLSLInt(lsl.LLVerifyRSA(toLSLString(args, 0), toLSLString(args, 1), toLSLString(args, 2), toLSLString(args, 3)))
	}
	m["llXorBase64"] = func(_ *Sim, args []Value) Value {
		return fromLSLString(lsl.LLXorBase64(toLSLString(args, 0), toLSLString(args, 1)))
	}
	m["llXorBase64Strings"] = func(_ *Sim, args []Value) Value {
		return fromLSLString(lsl.LLXorBase64Strings(toLSLString(args, 0), toLSLString(args, 1)))
	}
	m["llXorBase64StringsCorrect"] = func(_ *Sim, args []Value) Value {
		return fromLSLString(lsl.LLXorBase64StringsCorrect(toLSLString(args, 0), toLSLString(args, 1)))
	}
	m["llIntegerToBase64"] = func(_ *Sim, args []Value) Value {
		return fromLSLString(lsl.LLIntegerToBase64(toLSLInt(args, 0)))
	}
	m["llBase64ToInteger"] = func(_ *Sim, args []Value) Value {
		return fromLSLInt(lsl.LLBase64ToInteger(toLSLString(args, 0)))
	}
	m["llReplaceSubString"] = func(_ *Sim, args []Value) Value {
		return fromLSLString(lsl.LLReplaceSubString(toLSLString(args, 0), toLSLString(args, 1), toLSLString(args, 2), toLSLInt(args, 3)))
	}

	// -- List ----------------------------------------------------------------
	m["llGetListLength"] = func(_ *Sim, args []Value) Value {
		return fromLSLInt(lsl.LLGetListLength(toLSLList(args, 0)))
	}
	m["llList2String"] = func(_ *Sim, args []Value) Value {
		return fromLSLString(lsl.LLList2String(toLSLList(args, 0), toLSLInt(args, 1)))
	}
	m["llList2Integer"] = func(_ *Sim, args []Value) Value {
		return fromLSLInt(lsl.LLList2Integer(toLSLList(args, 0), toLSLInt(args, 1)))
	}
	m["llList2Float"] = func(_ *Sim, args []Value) Value {
		return fromLSLFloat(lsl.LLList2Float(toLSLList(args, 0), toLSLInt(args, 1)))
	}
	m["llList2Vector"] = func(_ *Sim, args []Value) Value {
		return fromLSLVec(lsl.LLList2Vector(toLSLList(args, 0), toLSLInt(args, 1)))
	}
	m["llList2Rot"] = func(_ *Sim, args []Value) Value {
		return fromLSLRot(lsl.LLList2Rot(toLSLList(args, 0), toLSLInt(args, 1)))
	}
	m["llList2Key"] = func(_ *Sim, args []Value) Value {
		return fromLSLKey(lsl.LLList2Key(toLSLList(args, 0), toLSLInt(args, 1)))
	}
	m["llList2List"] = func(_ *Sim, args []Value) Value {
		return fromLSLList(lsl.LLList2List(toLSLList(args, 0), toLSLInt(args, 1), toLSLInt(args, 2)))
	}
	m["llListReplaceList"] = func(_ *Sim, args []Value) Value {
		return fromLSLList(lsl.LLListReplaceList(toLSLList(args, 0), toLSLList(args, 1), toLSLInt(args, 2), toLSLInt(args, 3)))
	}
	m["llListInsertList"] = func(_ *Sim, args []Value) Value {
		return fromLSLList(lsl.LLListInsertList(toLSLList(args, 0), toLSLList(args, 1), toLSLInt(args, 2)))
	}
	m["llDeleteSubList"] = func(_ *Sim, args []Value) Value {
		return fromLSLList(lsl.LLDeleteSubList(toLSLList(args, 0), toLSLInt(args, 1), toLSLInt(args, 2)))
	}
	m["llListFindList"] = func(_ *Sim, args []Value) Value {
		return fromLSLInt(lsl.LLListFindList(toLSLList(args, 0), toLSLList(args, 1)))
	}
	m["llListFindStrided"] = func(_ *Sim, args []Value) Value {
		return fromLSLInt(lsl.LLListFindStrided(toLSLList(args, 0), toLSLList(args, 1), toLSLInt(args, 2), toLSLInt(args, 3), toLSLInt(args, 4)))
	}
	m["llListFindListNext"] = func(_ *Sim, args []Value) Value {
		return fromLSLInt(lsl.LLListFindListNext(toLSLList(args, 0), toLSLList(args, 1), toLSLInt(args, 2)))
	}
	m["llDumpList2String"] = func(_ *Sim, args []Value) Value {
		return fromLSLString(lsl.LLDumpList2String(toLSLList(args, 0), toLSLString(args, 1)))
	}
	m["llList2CSV"] = func(_ *Sim, args []Value) Value {
		return fromLSLString(lsl.LLList2CSV(toLSLList(args, 0)))
	}
	m["llCSV2List"] = func(_ *Sim, args []Value) Value {
		return fromLSLList(lsl.LLCSV2List(toLSLString(args, 0)))
	}
	m["llParseString2List"] = func(_ *Sim, args []Value) Value {
		return fromLSLList(lsl.LLParseString2List(toLSLString(args, 0), toLSLList(args, 1), toLSLList(args, 2)))
	}
	m["llParseStringKeepNulls"] = func(_ *Sim, args []Value) Value {
		return fromLSLList(lsl.LLParseStringKeepNulls(toLSLString(args, 0), toLSLList(args, 1), toLSLList(args, 2)))
	}
	m["llListSort"] = func(_ *Sim, args []Value) Value {
		return fromLSLList(lsl.LLListSort(toLSLList(args, 0), toLSLInt(args, 1), toLSLInt(args, 2)))
	}
	m["llListSortStrided"] = func(_ *Sim, args []Value) Value {
		return fromLSLList(lsl.LLListSortStrided(toLSLList(args, 0), toLSLInt(args, 1), toLSLInt(args, 2), toLSLInt(args, 3)))
	}
	m["llList2ListStrided"] = func(_ *Sim, args []Value) Value {
		return fromLSLList(lsl.LLList2ListStrided(toLSLList(args, 0), toLSLInt(args, 1), toLSLInt(args, 2), toLSLInt(args, 3)))
	}
	m["llList2ListSlice"] = func(_ *Sim, args []Value) Value {
		return fromLSLList(lsl.LLList2ListSlice(toLSLList(args, 0), toLSLInt(args, 1), toLSLInt(args, 2), toLSLInt(args, 3), toLSLInt(args, 4)))
	}
	m["llListRandomize"] = func(_ *Sim, args []Value) Value {
		return fromLSLList(lsl.LLListRandomize(toLSLList(args, 0), toLSLInt(args, 1)))
	}
	m["llListStatistics"] = func(_ *Sim, args []Value) Value {
		return fromLSLFloat(lsl.LLListStatistics(toLSLInt(args, 0), toLSLList(args, 1)))
	}

	// -- Vector / Rotation ----------------------------------------------------
	m["llVecNorm"] = func(_ *Sim, args []Value) Value {
		return fromLSLVec(lsl.LLVecNorm(toLSLVec(args, 0)))
	}
	m["llVecMag"] = func(_ *Sim, args []Value) Value {
		return fromLSLFloat(lsl.LLVecMag(toLSLVec(args, 0)))
	}
	m["llVecDist"] = func(_ *Sim, args []Value) Value {
		return fromLSLFloat(lsl.LLVecDist(toLSLVec(args, 0), toLSLVec(args, 1)))
	}
	// Does not match the grid bit for bit, and will not be made to: SL is not
	// running this algorithm, and a sign flip does not change what the rotation
	// does (measured, 0 of 2187).  Closed 2026-08-04; see matrixToQuat in
	// script/lslmath for the measurements, and D55/D56.
	m["llEuler2Rot"] = func(_ *Sim, args []Value) Value {
		return fromLSLRot(lsl.LLEuler2Rot(toLSLVec(args, 0)))
	}
	m["llRot2Euler"] = func(_ *Sim, args []Value) Value {
		return fromLSLVec(lsl.LLRot2Euler(toLSLRot(args, 0)))
	}
	m["llRot2Angle"] = func(_ *Sim, args []Value) Value {
		return fromLSLFloat(lsl.LLRot2Angle(toLSLRot(args, 0)))
	}
	m["llRot2Axis"] = func(_ *Sim, args []Value) Value {
		return fromLSLVec(lsl.LLRot2Axis(toLSLRot(args, 0)))
	}
	m["llAngleBetween"] = func(_ *Sim, args []Value) Value {
		return fromLSLFloat(lsl.LLAngleBetween(toLSLRot(args, 0), toLSLRot(args, 1)))
	}
	m["llNormalizeRot"] = func(_ *Sim, args []Value) Value {
		return fromLSLRot(lsl.LLNormalizeRot(toLSLRot(args, 0)))
	}
	m["llAxes2Rot"] = func(_ *Sim, args []Value) Value {
		return fromLSLRot(lsl.LLAxes2Rot(toLSLVec(args, 0), toLSLVec(args, 1), toLSLVec(args, 2)))
	}
	m["llAxisAngle2Rot"] = func(_ *Sim, args []Value) Value {
		return fromLSLRot(lsl.LLAxisAngle2Rot(toLSLVec(args, 0), toLSLFloat(args, 1)))
	}
	m["llRot2Fwd"] = func(_ *Sim, args []Value) Value {
		return fromLSLVec(lsl.LLRot2Fwd(toLSLRot(args, 0)))
	}
	m["llRot2Left"] = func(_ *Sim, args []Value) Value {
		return fromLSLVec(lsl.LLRot2Left(toLSLRot(args, 0)))
	}
	m["llRot2Up"] = func(_ *Sim, args []Value) Value {
		return fromLSLVec(lsl.LLRot2Up(toLSLRot(args, 0)))
	}
	m["llRotBetween"] = func(_ *Sim, args []Value) Value {
		return fromLSLRot(lsl.LLRotBetween(toLSLVec(args, 0), toLSLVec(args, 1)))
	}
	m["llLinear2sRGB"] = func(_ *Sim, args []Value) Value {
		return fromLSLVec(lsl.LLLinear2sRGB(toLSLVec(args, 0)))
	}
	m["llsRGB2Linear"] = func(_ *Sim, args []Value) Value {
		return fromLSLVec(lsl.LLsRGB2Linear(toLSLVec(args, 0)))
	}

	// -- Time ----------------------------------------------------------------
	// All wall-clock functions read the virtual clock (clock.go), never the
	// host clock, so time-dependent scripts are deterministic under
	// simSetTime / simAutoAdvance / llSleep / tick.
	m["llGetTime"] = func(s *Sim, _ []Value) Value {
		return FloatVal(s.Elapsed())
	}
	m["llGetAndResetTime"] = func(s *Sim, _ []Value) Value {
		t := s.Elapsed()
		s.resetElapsed()
		return FloatVal(t)
	}
	m["llResetTime"] = func(s *Sim, _ []Value) Value {
		s.resetElapsed()
		return Value{}
	}
	m["llGetWallclock"] = func(s *Sim, _ []Value) Value {
		now := s.SimTime().In(sltLocation)
		secs := float64(now.Hour()*3600+now.Minute()*60+now.Second()) + float64(now.Nanosecond())/1e9
		return FloatVal(secs)
	}
	m["llGetDate"] = func(s *Sim, _ []Value) Value {
		return StringVal(s.SimTime().UTC().Format("2006-01-02"))
	}
	m["llGetTimestamp"] = func(s *Sim, _ []Value) Value {
		return StringVal(s.SimTime().UTC().Format("2006-01-02T15:04:05.000000Z"))
	}
	m["llGetUnixTime"] = func(s *Sim, _ []Value) Value {
		return IntVal(int32(s.SimTime().Unix()))
	}
	m["llSleep"] = func(s *Sim, args []Value) Value {
		if s.dying.Load() {
			// Its item is gone: this is where the script stops (D75).
			s.destroy()
			s.checkAbort()
		}
		// A sleep after a sleep a reset cut short is not slept (D77).
		s.graceCheckpoint()
		// The sleep ends the frame: the scripts reset in it are told (D80).
		s.endFrame()
		dt := farg(args, 0)
		// An async world runs on the real-time ticker: sleep for real and let
		// the ticker advance the clock, matching SL.  Synchronous runs advance
		// the virtual clock instead, so time-dependent tests are fast and
		// deterministic (in SL, llGetTimestamp advances across llSleep).
		if s.World != nil && s.World.Async() {
			s.sleepFor(secsToDuration(dt))
		} else {
			s.AdvanceClock(dt)
		}
		return Value{}
	}
	// llSetTimerEvent schedules a repeating timer event on the virtual clock
	// (Phase 3 G10); 0 cancels it.  Worldless sims service the schedule in
	// AdvanceClock.
	m["llSetTimerEvent"] = func(s *Sim, args []Value) Value {
		interval := farg(args, 0)
		next := 0.0
		if interval > 0 {
			next = s.clockNow() + interval
		}
		s.schedMu.Lock()
		s.timer = interval
		s.timerNext = next
		s.schedMu.Unlock()
		return Value{}
	}
	m["llMinEventDelay"] = func(s *Sim, args []Value) Value {
		s.schedMu.Lock()
		s.minDelay = farg(args, 0)
		s.schedMu.Unlock()
		return Value{}
	}

	// -- Simulator-only builtins ---------------------------------------------
	// These exist only inside elslsim and elslrund: AddSimFunctions registers
	// them with the parser, so plain elslc (and real SL) never accepts them.
	m["simSetTime"] = func(s *Sim, args []Value) Value {
		ts := sarg(args, 0)
		t, err := ParseSimTime(ts)
		if err != nil {
			fmt.Fprintf(s.Out, "[sim] simSetTime: cannot parse %q\n", ts)
			return Value{}
		}
		s.SetSimTime(t)
		return Value{}
	}
	m["simAutoAdvance"] = func(s *Sim, args []Value) Value {
		s.autoAdvance = farg(args, 0)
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
		// key id = args[0], list params = args[1].  The key may name a prim or an
		// avatar (Category F); the OBJECT_* params span both entity kinds.
		id := sarg(args, 0)
		params := larg(args, 1)
		var prim Prim
		var agent *Agent
		if s.World != nil {
			prim, agent = s.World.Resolve(id)
		} else if s.Object != nil {
			prim = FindPrim(id, []*Object{s.Object})
		}
		switch {
		case agent != nil:
			return ListVal(agentObjectDetails(agent, params))
		case prim != nil:
			return ListVal(primObjectDetails(prim, params))
		default:
			// id names neither a prim nor an avatar -- empty list (SL behavior).
			return ListVal(nil)
		}
	}
	// -- Agents / avatars (Category F) ---------------------------------------

	// llGetAgentSize returns an avatar's bounding box, or ZERO_VECTOR if the key
	// is not a present avatar.
	m["llGetAgentSize"] = func(s *Sim, args []Value) Value {
		if s.World != nil {
			if a := s.World.FindAgent(sarg(args, 0)); a != nil {
				a.Lock()
				sz := a.Size
				a.Unlock()
				return PrimVecToVal(sz)
			}
		}
		return VectorVal(0, 0, 0)
	}

	// llGetOwnerKey returns the owner of the object with the given key: a prim's
	// owner, an avatar's own key, or the key itself if it names neither.
	m["llGetOwnerKey"] = func(s *Sim, args []Value) Value {
		id := sarg(args, 0)
		if s.World != nil {
			if prim, agent := s.World.Resolve(id); prim != nil {
				return KeyVal(prim.Base().Owner)
			} else if agent != nil {
				return KeyVal(agent.UUID)
			}
		}
		return KeyVal(id)
	}

	// llKey2Name returns the name of the prim or avatar with the given key, or ""
	// if the key is not in the region.
	m["llKey2Name"] = func(s *Sim, args []Value) Value {
		if s.World == nil {
			return StringVal("")
		}
		prim, agent := s.World.Resolve(sarg(args, 0))
		switch {
		case agent != nil:
			agent.Lock()
			name := agent.Name
			agent.Unlock()
			return StringVal(name)
		case prim != nil:
			pb := prim.Base()
			pb.Lock()
			name := pb.Name
			pb.Unlock()
			return StringVal(name)
		}
		return StringVal("")
	}

	// llGetDisplayName / llGetUsername return an avatar's display / login name,
	// or "" for a non-avatar key.
	m["llGetDisplayName"] = func(s *Sim, args []Value) Value {
		if s.World != nil {
			if a := s.World.FindAgent(sarg(args, 0)); a != nil {
				a.Lock()
				d := a.Display
				a.Unlock()
				return StringVal(d)
			}
		}
		return StringVal("")
	}
	m["llGetUsername"] = func(s *Sim, args []Value) Value {
		if s.World != nil {
			if a := s.World.FindAgent(sarg(args, 0)); a != nil {
				a.Lock()
				u := a.Username
				a.Unlock()
				return StringVal(u)
			}
		}
		return StringVal("")
	}

	// llGetAgentInfo returns the AGENT_* info bitmask for a present avatar, or 0.
	m["llGetAgentInfo"] = func(s *Sim, args []Value) Value {
		if s.World != nil {
			if a := s.World.FindAgent(sarg(args, 0)); a != nil {
				return IntVal(s.World.agentInfo(a))
			}
		}
		return IntVal(0)
	}

	// llGetAttached returns the ATTACH_* point this object is attached at, or 0
	// if it is an in-world object.
	m["llGetAttached"] = func(s *Sim, _ []Value) Value {
		if s.Object != nil {
			if a, point := s.Object.Attachment(); a != nil {
				return IntVal(int32(point))
			}
		}
		return IntVal(0)
	}

	// llAttachToAvatar / llAttachToAvatarTemp attach this object to the avatar
	// that granted PERMISSION_ATTACH, at the given ATTACH_* point.  Without the
	// permission (Category D) or a resolvable agent it is a no-op.
	attach := func(s *Sim, args []Value) Value {
		if s.permGranted&permissionAttach == 0 || s.World == nil || s.Object == nil {
			return Value{}
		}
		if agent := s.World.FindAgent(s.permAgent); agent != nil {
			s.Object.Attach(agent, int(iarg(args, 0)))
		}
		return Value{}
	}
	m["llAttachToAvatar"] = attach
	m["llAttachToAvatarTemp"] = attach

	// llDetachFromAvatar detaches this object from the avatar wearing it, gated by
	// PERMISSION_ATTACH (Category D).  Headless, the object simply returns to the
	// world (the attachment relation is cleared).
	m["llDetachFromAvatar"] = func(s *Sim, _ []Value) Value {
		if s.permGranted&permissionAttach == 0 || s.Object == nil {
			return Value{}
		}
		s.Object.Detach()
		return Value{}
	}

	// -- Dynamic linking (Category C) ----------------------------------------
	// All three require PERMISSION_CHANGE_LINKS and fire changed(CHANGED_LINK).

	m["llCreateLink"] = func(s *Sim, args []Value) Value {
		s.createLink(sarg(args, 0), iarg(args, 1) != 0)
		return Value{}
	}
	m["llBreakLink"] = func(s *Sim, args []Value) Value {
		s.breakLink(iarg(args, 0))
		return Value{}
	}
	m["llBreakAllLinks"] = func(s *Sim, _ []Value) Value {
		s.breakAllLinks()
		return Value{}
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
		params := larg(args, 1)
		for _, p := range s.primsForLink(iarg(args, 0)) {
			setPrimParams(s, p, params)
		}
		return Value{}
	}
	m["llSetLinkPrimitiveParamsFast"] = func(s *Sim, args []Value) Value {
		params := larg(args, 1)
		for _, p := range s.primsForLink(iarg(args, 0)) {
			setPrimParams(s, p, params)
		}
		return Value{}
	}

	// -- Appearance (visual data, not rendered) ------------------------------
	m["llSetTexture"] = func(s *Sim, args []Value) Value {
		setFaceTexture(s.PrimFull, sarg(args, 0), int(iarg(args, 1)))
		return Value{}
	}
	m["llSetLinkTexture"] = func(s *Sim, args []Value) Value {
		tex, face := sarg(args, 1), int(iarg(args, 2))
		for _, p := range s.primsForLink(iarg(args, 0)) {
			setFaceTexture(p, tex, face)
		}
		return Value{}
	}
	m["llScaleTexture"] = func(s *Sim, args []Value) Value {
		h, v, face := float32(farg(args, 0)), float32(farg(args, 1)), int(iarg(args, 2))
		s.Prim.Lock()
		ensureFaces(s.PrimFull)
		for _, i := range s.Prim.faceIndices(face) {
			s.Prim.Faces[i].Repeats = Vector{h, v, 0}
		}
		s.Prim.Unlock()
		return Value{}
	}
	m["llOffsetTexture"] = func(s *Sim, args []Value) Value {
		h, v, face := float32(farg(args, 0)), float32(farg(args, 1)), int(iarg(args, 2))
		s.Prim.Lock()
		ensureFaces(s.PrimFull)
		for _, i := range s.Prim.faceIndices(face) {
			s.Prim.Faces[i].Offsets = Vector{h, v, 0}
		}
		s.Prim.Unlock()
		return Value{}
	}
	m["llRotateTexture"] = func(s *Sim, args []Value) Value {
		rot, face := float32(farg(args, 0)), int(iarg(args, 1))
		s.Prim.Lock()
		ensureFaces(s.PrimFull)
		for _, i := range s.Prim.faceIndices(face) {
			s.Prim.Faces[i].Rotation = rot
		}
		s.Prim.Unlock()
		return Value{}
	}
	m["llSetAlpha"] = func(s *Sim, args []Value) Value {
		setFaceAlpha(s.PrimFull, float32(farg(args, 0)), int(iarg(args, 1)))
		return Value{}
	}
	m["llSetLinkAlpha"] = func(s *Sim, args []Value) Value {
		alpha, face := float32(farg(args, 1)), int(iarg(args, 2))
		for _, p := range s.primsForLink(iarg(args, 0)) {
			setFaceAlpha(p, alpha, face)
		}
		return Value{}
	}
	m["llSetColor"] = func(s *Sim, args []Value) Value {
		c := varg(args, 0)
		setFaceColor(s.PrimFull, Vector{float32(c[0]), float32(c[1]), float32(c[2])}, int(iarg(args, 1)))
		return Value{}
	}
	m["llSetLinkColor"] = func(s *Sim, args []Value) Value {
		c := varg(args, 1)
		col, face := Vector{float32(c[0]), float32(c[1]), float32(c[2])}, int(iarg(args, 2))
		for _, p := range s.primsForLink(iarg(args, 0)) {
			setFaceColor(p, col, face)
		}
		return Value{}
	}
	m["llGetColor"] = func(s *Sim, args []Value) Value {
		face := int(iarg(args, 0))
		s.Prim.Lock()
		defer s.Prim.Unlock()
		ensureFaces(s.PrimFull)
		if face == AllSides && len(s.Prim.Faces) > 0 {
			// llGetColor(ALL_SIDES) returns the AVERAGE color over all faces
			// (in-world confirmed).
			var r, g, b float64
			for _, f := range s.Prim.Faces {
				r += float64(f.Color[0])
				g += float64(f.Color[1])
				b += float64(f.Color[2])
			}
			n := float64(len(s.Prim.Faces))
			return VectorVal(r/n, g/n, b/n)
		}
		return PrimVecToVal(s.Prim.faceFor(face).Color)
	}
	m["llGetAlpha"] = func(s *Sim, args []Value) Value {
		face := int(iarg(args, 0))
		s.Prim.Lock()
		defer s.Prim.Unlock()
		ensureFaces(s.PrimFull)
		if face == AllSides {
			// llGetAlpha(ALL_SIDES) returns the SUM of every face's alpha, not
			// the average (a long-standing SL quirk, in-world confirmed).
			var sum float64
			for _, f := range s.Prim.Faces {
				sum += float64(f.Alpha)
			}
			return FloatVal(sum)
		}
		return FloatVal(float64(s.Prim.faceFor(face).Alpha))
	}
	m["llGetTexture"] = func(s *Sim, args []Value) Value {
		face := int(iarg(args, 0))
		s.Prim.Lock()
		defer s.Prim.Unlock()
		ensureFaces(s.PrimFull)
		return StringVal(s.Prim.faceFor(face).Texture)
	}
	m["llSetClickAction"] = func(s *Sim, args []Value) Value {
		s.Prim.Lock()
		defer s.Prim.Unlock()
		if s.Prim.params == nil {
			s.Prim.params = map[int32][]Value{}
		}
		s.Prim.params[43] = []Value{IntVal(iarg(args, 0))} // PRIM_CLICK_ACTION
		return Value{}
	}
	m["llTargetOmega"] = func(s *Sim, args []Value) Value {
		// Stores PRIM_OMEGA [axis, spinrate, gain]; readable via PRIM_OMEGA.
		c := varg(args, 0)
		s.Prim.Lock()
		defer s.Prim.Unlock()
		if s.Prim.params == nil {
			s.Prim.params = map[int32][]Value{}
		}
		s.Prim.params[32] = []Value{VectorVal(c[0], c[1], c[2]), FloatVal(farg(args, 1)), FloatVal(farg(args, 2))}
		return Value{}
	}
	m["llGetTextureOffset"] = func(s *Sim, args []Value) Value {
		face := int(iarg(args, 0))
		s.Prim.Lock()
		ensureFaces(s.PrimFull)
		f := s.Prim.faceFor(face)
		s.Prim.Unlock()
		return PrimVecToVal(f.Offsets)
	}
	m["llGetTextureScale"] = func(s *Sim, args []Value) Value {
		face := int(iarg(args, 0))
		s.Prim.Lock()
		ensureFaces(s.PrimFull)
		f := s.Prim.faceFor(face)
		s.Prim.Unlock()
		return PrimVecToVal(f.Repeats)
	}
	m["llGetCreator"] = func(s *Sim, _ []Value) Value {
		return KeyVal(s.Prim.Creator)
	}
	m["llGetNumberOfSides"] = func(s *Sim, _ []Value) Value {
		return IntVal(int32(primNumSides(s.PrimFull)))
	}
	m["llGetLinkNumber"] = func(s *Sim, _ []Value) Value {
		return IntVal(primLinkNum(s.Prim, s.Object))
	}
	m["llGetLinkName"] = func(s *Sim, args []Value) Value {
		p := s.primForLink(iarg(args, 0))
		if p == nil {
			return StringVal(NullKey) // out-of-bounds link -> NULL_KEY (per wiki)
		}
		pb := p.Base()
		pb.Lock()
		name := pb.Name
		pb.Unlock()
		return StringVal(name)
	}
	// -- Region / simulator metadata (Phase 1 G2) ----------------------------
	m["llGetRegionName"] = func(s *Sim, _ []Value) Value {
		return StringVal(s.region().Name)
	}
	m["llGetSimulatorHostname"] = func(s *Sim, _ []Value) Value {
		return StringVal(s.region().Hostname)
	}
	m["llGetRegionTimeDilation"] = func(s *Sim, _ []Value) Value {
		return FloatVal(s.region().TimeDilation)
	}
	m["llGetRegionFPS"] = func(s *Sim, _ []Value) Value {
		return FloatVal(s.region().FPS)
	}
	m["llGetRegionCorner"] = func(s *Sim, _ []Value) Value {
		return PrimVecToVal(s.region().Corner)
	}
	m["llGetRegionFlags"] = func(s *Sim, _ []Value) Value {
		return IntVal(s.region().Flags)
	}
	m["llGetRegionAgentCount"] = func(s *Sim, _ []Value) Value {
		if s.World != nil {
			return IntVal(int32(len(s.World.Agents())))
		}
		return IntVal(0)
	}
	m["llGetSimStats"] = func(_ *Sim, _ []Value) Value {
		return FloatVal(0) // no region statistics modeled
	}
	m["llGetGMTclock"] = func(s *Sim, _ []Value) Value {
		now := s.SimTime().UTC()
		secs := now.Hour()*3600 + now.Minute()*60 + now.Second()
		return FloatVal(float64(secs))
	}

	// -- Script memory model (Phase 1 G1) ------------------------------------
	m["llGetFreeMemory"] = func(s *Sim, _ []Value) Value {
		return IntVal(s.memLimit - monoUsedMemory)
	}
	m["llGetUsedMemory"] = func(_ *Sim, _ []Value) Value {
		return IntVal(monoUsedMemory)
	}
	m["llGetSPMaxMemory"] = func(_ *Sim, _ []Value) Value {
		return IntVal(monoUsedMemory)
	}
	m["llGetMemoryLimit"] = func(s *Sim, _ []Value) Value {
		return IntVal(s.memLimit)
	}
	m["llSetMemoryLimit"] = func(s *Sim, args []Value) Value {
		// Mono only; the limit may only be lowered, never raised.
		limit := iarg(args, 0)
		if limit > 0 && limit <= s.memLimit {
			s.memLimit = limit
			return IntVal(1) // TRUE
		}
		return IntVal(0) // FALSE
	}

	// noop registers each named builtin as a void no-op (store-or-log functions
	// the headless simulator does not model: sound, particles, media, ...).
	noop := func(names ...string) {
		for _, n := range names {
			m[n] = func(_ *Sim, _ []Value) Value { return Value{} }
		}
	}

	// -- Render material / texture animation (Phase 1 G3) --------------------
	m["llGetTextureRot"] = func(s *Sim, args []Value) Value {
		face := int(iarg(args, 0))
		s.Prim.Lock()
		ensureFaces(s.PrimFull)
		rot := s.Prim.faceFor(face).Rotation
		s.Prim.Unlock()
		return FloatVal(float64(rot))
	}
	m["llGetRenderMaterial"] = func(s *Sim, args []Value) Value {
		face := int(iarg(args, 0))
		s.Prim.Lock()
		ensureFaces(s.PrimFull)
		mat := s.Prim.faceFor(face).Material
		s.Prim.Unlock()
		return StringVal(mat)
	}
	m["llSetRenderMaterial"] = func(s *Sim, args []Value) Value {
		setFaceMaterial(s.PrimFull, sarg(args, 0), int(iarg(args, 1)))
		return Value{}
	}
	m["llSetLinkRenderMaterial"] = func(s *Sim, args []Value) Value {
		mat, face := sarg(args, 1), int(iarg(args, 2))
		for _, p := range s.primsForLink(iarg(args, 0)) {
			setFaceMaterial(p, mat, face)
		}
		return Value{}
	}
	m["llIsLinkGLTFMaterial"] = func(_ *Sim, _ []Value) Value {
		return IntVal(0) // GLTF materials are not modeled
	}
	noop("llSetTextureAnim", "llSetLinkTextureAnim", "llSetLinkGLTFOverrides")

	// -- Prim media (Phase 1 G3): store-or-log; setters report STATUS_OK (0),
	// getters return an empty list, clears are no-ops.
	statusOK := func(_ *Sim, _ []Value) Value { return IntVal(0) }
	emptyList := func(_ *Sim, _ []Value) Value { return ListVal(nil) }
	m["llSetPrimMediaParams"] = statusOK
	m["llClearPrimMedia"] = statusOK
	m["llSetLinkMedia"] = statusOK
	m["llClearLinkMedia"] = statusOK
	m["llGetPrimMediaParams"] = emptyList
	m["llGetLinkMedia"] = emptyList
	m["llParcelMediaQuery"] = emptyList
	noop("llSetPrimURL", "llRefreshPrimURL", "llParcelMediaCommandList")

	// -- Sound & particles (Phase 1 G4): all unmodeled void no-ops -----------
	noop(
		"llPlaySound", "llPlaySoundSlave", "llLoopSound", "llLoopSoundMaster",
		"llLoopSoundSlave", "llTriggerSound", "llTriggerSoundLimited", "llStopSound",
		"llPreloadSound", "llSound", "llSoundPreload", "llSetSoundQueueing",
		"llSetSoundRadius", "llAdjustSoundVolume",
		"llLinkPlaySound", "llLinkStopSound", "llLinkSetSoundQueueing",
		"llLinkSetSoundRadius", "llLinkAdjustSoundVolume",
		"llParticleSystem", "llLinkParticleSystem",
		"llMakeExplosion", "llMakeFire", "llMakeFountain", "llMakeSmoke",
	)

	// -- Status flags & data-only physics setters (Phase 1 G5) ---------------
	m["llSetStatus"] = func(s *Sim, args []Value) Value {
		flags, on := iarg(args, 0), iarg(args, 1)
		s.Prim.Lock()
		if on != 0 {
			s.Prim.StatusFlags |= flags
		} else {
			s.Prim.StatusFlags &^= flags
		}
		s.Prim.Unlock()
		return Value{}
	}
	m["llGetStatus"] = func(s *Sim, args []Value) Value {
		flag := iarg(args, 0)
		s.Prim.Lock()
		set := s.Prim.StatusFlags & flag
		s.Prim.Unlock()
		if flag != 0 && set == flag {
			return IntVal(1)
		}
		return IntVal(0)
	}
	m["llSetForce"] = func(s *Sim, args []Value) Value {
		f := varg(args, 0)
		s.Prim.Lock()
		s.Prim.Force = Vector{float32(f[0]), float32(f[1]), float32(f[2])}
		s.Prim.Unlock()
		return Value{}
	}
	m["llGetForce"] = func(s *Sim, _ []Value) Value {
		s.Prim.Lock()
		f := s.Prim.Force
		s.Prim.Unlock()
		return PrimVecToVal(f)
	}
	m["llSetTorque"] = func(s *Sim, args []Value) Value {
		t := varg(args, 0)
		s.Prim.Lock()
		s.Prim.Torque = Vector{float32(t[0]), float32(t[1]), float32(t[2])}
		s.Prim.Unlock()
		return Value{}
	}
	m["llGetTorque"] = func(s *Sim, _ []Value) Value {
		s.Prim.Lock()
		t := s.Prim.Torque
		s.Prim.Unlock()
		return PrimVecToVal(t)
	}
	m["llSetBuoyancy"] = func(s *Sim, args []Value) Value {
		s.Prim.Lock()
		s.Prim.Buoyancy = float32(farg(args, 0))
		s.Prim.Unlock()
		return Value{}
	}
	// Vehicle params have no LSL getters, so storing is unobservable -- no-op
	// until Phase 5 adds vehicle dynamics.
	noop(
		"llSetVehicleType", "llSetVehicleFloatParam", "llSetVehicleVectorParam",
		"llSetVehicleRotationParam", "llSetVehicleFlags", "llRemoveVehicleFlags",
	)

	// -- Type checking --------------------------------------------------------
	m["llGetListEntryType"] = func(_ *Sim, args []Value) Value {
		return fromLSLInt(lsl.LLGetListEntryType(toLSLList(args, 0), toLSLInt(args, 1)))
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
		// Restart in the DEFAULT state with globals re-initialized, and drop
		// any state change a function left pending -- see resetScript for the
		// in-world measurement (probe V13, divergence D52).
		s.resetScript()
		// resetSignal, not returnSignal: a returnSignal is caught at the
		// nearest function boundary, which let the CALLER carry on and try to
		// use a value the call never produced.
		panic(resetSignal{})
	}
	// Script run-state control over scripts in the same prim (Phase 2 G7).
	m["llSetScriptState"] = func(s *Sim, args []Value) Value {
		on := iarg(args, 1) != 0
		if t := s.scriptInPrim(sarg(args, 0)); t != nil {
			t.running.Store(on)
		} else if on && s.World != nil {
			// A script item that arrived stopped (llRemoteLoadScriptPin with
			// running=FALSE) has no running instance to flip: starting it
			// runs it from the top with the start parameter it carries.
			// Measured in live SL 2026-12-13 (D75, 2 runs): state_entry ran
			// with the parameter the sender passed.
			s.World.StartStoppedScript(s.PrimFull, sarg(args, 0))
		}
		return Value{}
	}
	m["llGetScriptState"] = func(s *Sim, args []Value) Value {
		if t := s.scriptInPrim(sarg(args, 0)); t != nil {
			if t.running.Load() {
				return IntVal(1)
			}
			return IntVal(0)
		}
		return IntVal(0) // no such script
	}
	m["llResetOtherScript"] = func(s *Sim, args []Value) Value {
		// Measured in live SL 2026-12-13 (D75): a running script is reset as
		// llResetScript would -- globals, timer, listens, queued events and
		// start parameter gone, state_entry in default -- even in the middle
		// of a handler; a stopped one is left alone (not started, not reset);
		// naming the calling script is llResetScript itself.
		t := s.scriptInPrim(sarg(args, 0))
		switch {
		case t == nil:
		case t == s:
			s.resetScript()
			panic(resetSignal{})
		case t.running.Load():
			// Sent when this script's frame ends: see requestReset (D80).
			s.frameResets = append(s.frameResets, t)
		}
		return Value{}
	}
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
		return fromLSLKey(lsl.LLGenerateKey())
	}

	// Printf-style output (elslc extension)
	m["llOwnerSayf"] = func(s *Sim, args []Value) Value {
		if len(args) >= 1 {
			fmt.Fprintln(s.Out, args[0].String())
		}
		return Value{}
	}

	// llDetected* family (Category G): read the current event's detection
	// context, installed by dispatch.  An out-of-range index returns the
	// per-function default.  detKey/detVec/detInt cut the repetition.
	detKey := func(name string, get func(DetectedRecord) string) {
		m[name] = func(s *Sim, args []Value) Value {
			if r, ok := s.detectedAt(iarg(args, 0)); ok {
				return KeyVal(get(r))
			}
			return KeyVal(NullKey)
		}
	}
	detVec := func(name string, fallback Value, get func(DetectedRecord) Vector) {
		m[name] = func(s *Sim, args []Value) Value {
			if r, ok := s.detectedAt(iarg(args, 0)); ok {
				return PrimVecToVal(get(r))
			}
			return fallback
		}
	}
	detInt := func(name string, fallback int32, get func(DetectedRecord) int32) {
		m[name] = func(s *Sim, args []Value) Value {
			if r, ok := s.detectedAt(iarg(args, 0)); ok {
				return IntVal(get(r))
			}
			return IntVal(fallback)
		}
	}
	detKey("llDetectedKey", func(r DetectedRecord) string { return r.Key })
	detKey("llDetectedOwner", func(r DetectedRecord) string { return r.Owner })
	detKey("llDetectedGroup", func(r DetectedRecord) string { return r.Group })
	m["llDetectedName"] = func(s *Sim, args []Value) Value {
		if r, ok := s.detectedAt(iarg(args, 0)); ok {
			return StringVal(r.Name)
		}
		return StringVal("")
	}
	detInt("llDetectedType", 0, func(r DetectedRecord) int32 { return r.Type })
	detInt("llDetectedLinkNumber", 0, func(r DetectedRecord) int32 { return r.LinkNumber })
	detInt("llDetectedTouchFace", TouchInvalidFace, func(r DetectedRecord) int32 { return r.TouchFace })
	detVec("llDetectedPos", VectorVal(0, 0, 0), func(r DetectedRecord) Vector { return r.Pos })
	detVec("llDetectedVel", VectorVal(0, 0, 0), func(r DetectedRecord) Vector { return r.Vel })
	detVec("llDetectedGrab", VectorVal(0, 0, 0), func(r DetectedRecord) Vector { return r.Grab })
	detVec("llDetectedTouchPos", VectorVal(0, 0, 0), func(r DetectedRecord) Vector { return r.TouchPos })
	detVec("llDetectedTouchST", PrimVecToVal(touchInvalidTexcoord), func(r DetectedRecord) Vector { return r.TouchST })
	detVec("llDetectedTouchUV", PrimVecToVal(touchInvalidTexcoord), func(r DetectedRecord) Vector { return r.TouchUV })
	detVec("llDetectedTouchNormal", VectorVal(0, 0, 0), func(r DetectedRecord) Vector { return r.TouchNormal })
	detVec("llDetectedTouchBinormal", VectorVal(0, 0, 0), func(r DetectedRecord) Vector { return r.TouchBinormal })
	m["llDetectedRot"] = func(s *Sim, args []Value) Value {
		if r, ok := s.detectedAt(iarg(args, 0)); ok {
			return PrimRotToVal(r.Rot)
		}
		return RotationVal(0, 0, 0, 1)
	}

	// Permission system (Category D).
	m["llRequestPermissions"] = func(s *Sim, args []Value) Value {
		s.grantPermissions(sarg(args, 0), iarg(args, 1))
		return Value{}
	}
	m["llGetPermissions"] = func(s *Sim, _ []Value) Value {
		return IntVal(s.permGranted)
	}
	m["llGetPermissionsKey"] = func(s *Sim, _ []Value) Value {
		return KeyVal(s.permAgent)
	}

	// llWhile-like (infinite-loop guard not needed -- user's problem)
	// llHTTPRequest stub
	m["llHTTPRequest"] = func(s *Sim, args []Value) Value {
		fmt.Fprintf(s.Out, "[sim] HTTP %s\n", sarg(args, 0))
		return KeyVal("00000000-0000-0000-0000-000000000000")
	}

	// JSON functions (stubs)
	m["llJsonGetValue"] = func(_ *Sim, args []Value) Value {
		return StringVal(jsonGetValue(args[0].String(), args[1].lval))
	}
	m["llJsonSetValue"] = func(_ *Sim, args []Value) Value {
		return StringVal(jsonSetValue(args[0].String(), args[1].lval, args[2].String()))
	}
	m["llJsonValueType"] = func(_ *Sim, args []Value) Value {
		return StringVal(jsonValueType(args[0].String(), args[1].lval))
	}
	m["llList2Json"] = func(_ *Sim, args []Value) Value {
		return StringVal(jsonList2Json(sarg(args, 0), larg(args, 1)))
	}
	m["llJson2List"] = func(_ *Sim, args []Value) Value {
		return ListVal(jsonJson2List(sarg(args, 0)))
	}

	// -- Test helpers --------------------------------------------------------
	m["_new_integer"] = func(_ *Sim, args []Value) Value { return args[0] }
	m["_new_float"] = func(_ *Sim, args []Value) Value { return args[0] }
	m["_new_string"] = func(_ *Sim, args []Value) Value { return args[0] }
	m["_new_key"] = func(_ *Sim, args []Value) Value { return args[0] }
	m["_new_vector"] = func(_ *Sim, args []Value) Value { return args[0] }
	m["_new_quaternion"] = func(_ *Sim, args []Value) Value { return args[0] }
	m["_new_list"] = func(_ *Sim, args []Value) Value { return args[0] }

	addLinksetDataBuiltins(m)
	addInventoryBuiltins(m)
	addPhase4Builtins(m)
	addPhysicsBuiltins(m)
	addCombatBuiltins(m)
	addNetworkBuiltins(m)
	addPathfindingBuiltins(m)
	addExperienceBuiltins(m)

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

// clampUnit clamps v to the [0, 1] range used by alpha and color components.
func clampUnit(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// setFaceColor / setFaceAlpha / setFaceTexture write one appearance attribute
// to the selected face(s) of p (AllSides hits every face).  These back the
// llSetColor/llSetAlpha/llSetTexture convenience wrappers and their link forms.
func setFaceColor(p Prim, color Vector, face int) {
	pb := p.Base()
	pb.Lock()
	defer pb.Unlock()
	ensureFaces(p)
	for _, i := range pb.faceIndices(face) {
		pb.Faces[i].Color = color
	}
}

func setFaceAlpha(p Prim, alpha float32, face int) {
	pb := p.Base()
	pb.Lock()
	defer pb.Unlock()
	ensureFaces(p)
	a := clampUnit(alpha)
	for _, i := range pb.faceIndices(face) {
		pb.Faces[i].Alpha = a
	}
}

func setFaceTexture(p Prim, tex string, face int) {
	pb := p.Base()
	pb.Lock()
	defer pb.Unlock()
	ensureFaces(p)
	for _, i := range pb.faceIndices(face) {
		pb.Faces[i].Texture = tex
	}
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

// primParamSpec describes a PRIM_* parameter that the simulator stores and
// retrieves generically (i.e. it has no dedicated prim field and no behavior
// beyond round-tripping its values).  The position/size/rotation/type/name/
// desc/text/texture/color parameters are NOT in the table -- they map to real
// prim state and are handled explicitly by getPrimParams / setPrimParams.
type primParamSpec struct {
	face      bool    // a leading integer face selector precedes the values
	args      int     // number of value arguments (after the optional face)
	writeOnly bool    // settable, but llGetPrimitiveParams returns nothing
	def       []Value // values a get returns when the parameter was never set
}

// texLayerDef is the default [texture, repeats, offsets, rotation] of an unset
// material texture layer (specular/normal/GLTF maps): a blank texture, 1:1
// repeats, no offset, no rotation.
func texLayerDef() []Value {
	return []Value{StringVal(NullKey), VectorVal(1, 1, 0), VectorVal(0, 0, 0), FloatVal(0)}
}

// primParamSpecs maps each generically-stored PRIM_* code to its layout and
// default.  Argument signatures and defaults follow the LSL wiki pages for
// llSetPrimitiveParams / llGetPrimitiveParams.
var primParamSpecs = map[int32]primParamSpec{
	// -- Whole-prim flags / scalars --
	PRIM_MATERIAL:           {args: 1, def: []Value{IntVal(3)}}, // (default PRIM_MATERIAL_WOOD on a fresh cube, D16)
	PRIM_PHYSICS:            {args: 1, def: []Value{IntVal(0)}},
	PRIM_TEMP_ON_REZ:        {args: 1, def: []Value{IntVal(0)}},
	PRIM_PHANTOM:            {args: 1, def: []Value{IntVal(0)}},
	PRIM_CAST_SHADOWS:       {args: 1, def: []Value{IntVal(0)}}, // (deprecated)
	PRIM_PHYSICS_SHAPE_TYPE: {args: 1, def: []Value{IntVal(0)}},
	PRIM_CLICK_ACTION:       {args: 1, def: []Value{IntVal(0)}},
	PRIM_ALLOW_UNSIT:        {args: 1, def: []Value{IntVal(1)}}, // (default TRUE)
	PRIM_SCRIPTED_SIT_ONLY:  {args: 1, def: []Value{IntVal(0)}},
	PRIM_SIT_FLAGS:          {args: 1, def: []Value{IntVal(0)}},
	PRIM_HEALTH:             {args: 1, def: []Value{FloatVal(0)}},
	PRIM_SLICE:              {args: 1, def: []Value{VectorVal(0, 1, 0)}}, // (default <0,1,0>)

	// -- Whole-prim structured --
	PRIM_FLEXIBLE:         {args: 7, def: []Value{IntVal(0), IntVal(0), FloatVal(0), FloatVal(0), FloatVal(0), FloatVal(0), VectorVal(0, 0, 0)}},
	PRIM_POINT_LIGHT:      {args: 5, def: []Value{IntVal(0), VectorVal(0, 0, 0), FloatVal(0), FloatVal(0), FloatVal(0)}}, // (off: all zero, D16)
	PRIM_OMEGA:            {args: 3, def: []Value{VectorVal(0, 0, 0), FloatVal(0), FloatVal(0)}},
	PRIM_REFLECTION_PROBE: {args: 4, def: []Value{IntVal(0), FloatVal(0), FloatVal(0), IntVal(0)}},
	PRIM_SIT_TARGET:       {args: 3, def: []Value{IntVal(0), VectorVal(0, 0, 0), RotationVal(0, 0, 0, 1)}},
	PRIM_DAMAGE:           {args: 2, def: []Value{FloatVal(0), IntVal(0)}},
	PRIM_PROJECTOR:        {args: 4, writeOnly: true}, // (write-only)

	// -- Per-face --
	PRIM_BUMP_SHINY:              {face: true, args: 2, def: []Value{IntVal(0), IntVal(0)}},
	PRIM_FULLBRIGHT:              {face: true, args: 1, def: []Value{IntVal(0)}},
	PRIM_TEXGEN:                  {face: true, args: 1, def: []Value{IntVal(0)}},
	PRIM_GLOW:                    {face: true, args: 1, def: []Value{FloatVal(0)}},
	PRIM_RENDER_MATERIAL:         {face: true, args: 1, def: []Value{StringVal("")}},
	PRIM_ALPHA_MODE:              {face: true, args: 2, def: []Value{IntVal(1), IntVal(0)}}, // (default BLEND)
	PRIM_NORMAL:                  {face: true, args: 4, def: texLayerDef()},
	PRIM_GLTF_NORMAL:             {face: true, args: 4, def: texLayerDef()},
	PRIM_SPECULAR:                {face: true, args: 7, def: append(texLayerDef(), VectorVal(1, 1, 1), IntVal(0), IntVal(0))},
	PRIM_GLTF_EMISSIVE:           {face: true, args: 5, def: append(texLayerDef(), VectorVal(0, 0, 0))},
	PRIM_GLTF_METALLIC_ROUGHNESS: {face: true, args: 6, def: append(texLayerDef(), FloatVal(1), FloatVal(1))},
	PRIM_GLTF_BASE_COLOR:         {face: true, args: 9, def: append(texLayerDef(), VectorVal(1, 1, 1), FloatVal(1), IntVal(0), FloatVal(0), IntVal(0))},
}

// getPrimParams implements the llGetPrimitiveParams / llGetLinkPrimitiveParams
// logic for a specific Prim.
func getPrimParams(_ *Sim, primIface Prim, params []Value) Value {
	p := primIface.Base()
	p.Lock()
	defer p.Unlock()
	ensureFaces(primIface)
	var result []Value
	i := 0
	for i < len(params) {
		code := params[i].ToInt().ival
		i++
		switch code {
		case PRIM_POSITION:
			result = append(result, PrimVecToVal(p.Pos))
		case PRIM_SIZE:
			result = append(result, PrimVecToVal(p.Size))
		case PRIM_ROTATION:
			result = append(result, PrimRotToVal(p.Rot))
		case PRIM_TYPE: // returns [type, <shape fields in prim:"N" tag order>]
			result = append(result, primTypeGetParams(primIface)...)
		case PRIM_TEXTURE: // [face] -> [texture, repeats, offsets, rotation]
			face := AllSides
			if i < len(params) {
				face = int(params[i].ToInt().ival)
				i++
			}
			f := p.faceFor(face)
			result = append(result,
				StringVal(f.Texture),
				PrimVecToVal(f.Repeats),
				PrimVecToVal(f.Offsets),
				FloatVal(float64(f.Rotation)),
			)
		case PRIM_COLOR: // [face] -> [color, alpha]
			face := AllSides
			if i < len(params) {
				face = int(params[i].ToInt().ival)
				i++
			}
			f := p.faceFor(face)
			result = append(result, PrimVecToVal(f.Color), FloatVal(float64(f.Alpha)))
		case PRIM_TEXT: // [text, color, alpha]
			result = append(result, StringVal(p.Text), PrimVecToVal(p.TextColor), FloatVal(float64(p.TextAlpha)))
		case PRIM_NAME:
			result = append(result, StringVal(p.Name))
		case PRIM_DESC:
			result = append(result, StringVal(p.Desc))
		case PRIM_ROT_LOCAL:
			result = append(result, PrimRotToVal(p.Rot))
		case PRIM_POS_LOCAL:
			result = append(result, PrimVecToVal(p.Pos))
		case PRIM_LINK_TARGET: // consume link arg; sim does not retarget mid-list
			if i < len(params) {
				i++
			}
		default:
			// Generically-stored parameters: return the stored values, or the
			// per-code default if never set.
			spec, ok := primParamSpecs[code]
			if !ok {
				break // unknown param
			}
			face := AllSides
			if spec.face && i < len(params) {
				face = int(params[i].ToInt().ival)
				i++
			}
			if spec.writeOnly {
				break
			}
			var vals []Value
			if spec.face {
				vals = p.faceFor(face).params[code]
			} else {
				vals = p.params[code]
			}
			if vals == nil {
				vals = spec.def
			}
			result = append(result, vals...)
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
	ensureFaces(primIface)
	i := 0
	for i < len(params) {
		code := params[i].ToInt().ival
		i++
		switch code {
		case PRIM_POSITION:
			if i < len(params) {
				p.Pos = ValToPrimVec(params[i])
				i++
			}
		case PRIM_SIZE:
			if i < len(params) {
				p.Size = ValToPrimVec(params[i])
				i++
			}
		case PRIM_ROTATION:
			if i < len(params) {
				p.Rot = ValToPrimRot(params[i])
				i++
			}
		case PRIM_TYPE: // [type, <shape fields in prim:"N" tag order>]
			consumed := primTypeSetParams(primIface, params[i:])
			i += consumed
		case PRIM_TEXTURE: // [face, tex, repeats, offsets, rot]
			const texArgs = 5
			if i+texArgs <= len(params) {
				face := int(params[i].ToInt().ival)
				tex := params[i+1].String()
				repeats := ValToPrimVec(params[i+2])
				offsets := ValToPrimVec(params[i+3])
				rot := float32(params[i+4].ToFloat().fval)
				ensureFaces(primIface)
				for _, fi := range p.faceIndices(face) {
					p.Faces[fi].Texture = tex
					p.Faces[fi].Repeats = repeats
					p.Faces[fi].Offsets = offsets
					p.Faces[fi].Rotation = rot
				}
			}
			i += texArgs
			if i > len(params) {
				i = len(params)
			}
		case PRIM_COLOR: // [face, color, alpha]
			const colArgs = 3
			if i+colArgs <= len(params) {
				face := int(params[i].ToInt().ival)
				color := ValToPrimVec(params[i+1])
				alpha := clampUnit(float32(params[i+2].ToFloat().fval))
				ensureFaces(primIface)
				for _, fi := range p.faceIndices(face) {
					p.Faces[fi].Color = color
					p.Faces[fi].Alpha = alpha
				}
			}
			i += colArgs
			if i > len(params) {
				i = len(params)
			}
		case PRIM_TEXT: // [text, color, alpha]
			const textArgs = 3
			if i+textArgs <= len(params) {
				p.Text = params[i].String()
				p.TextColor = ValToPrimVec(params[i+1])
				p.TextAlpha = float32(params[i+2].ToFloat().fval)
			}
			i += textArgs
			if i > len(params) {
				i = len(params)
			}
		case PRIM_NAME:
			if i < len(params) {
				p.Name = params[i].String()
				i++
			}
		case PRIM_DESC:
			if i < len(params) {
				p.Desc = params[i].String()
				i++
			}
		case PRIM_ROT_LOCAL:
			if i < len(params) {
				p.Rot = ValToPrimRot(params[i])
				i++
			}
		case PRIM_POS_LOCAL:
			if i < len(params) {
				p.Pos = ValToPrimVec(params[i])
				i++
			}
		case PRIM_LINK_TARGET: // consume link arg; sim does not retarget mid-list
			if i < len(params) {
				i++
			}
		default:
			// Generically-stored parameters: record the value arguments under
			// the PRIM_* code (per face for face params), to be read back by
			// getPrimParams.  Unknown codes skip a single argument.
			spec, ok := primParamSpecs[code]
			if !ok {
				if i < len(params) {
					i++
				}
				break
			}
			face := AllSides
			if spec.face && i < len(params) {
				face = int(params[i].ToInt().ival)
				i++
			}
			end := i + spec.args
			if end > len(params) {
				end = len(params)
			}
			vals := append([]Value(nil), params[i:end]...)
			i = end
			if spec.face {
				for _, fi := range p.faceIndices(face) {
					if p.Faces[fi].params == nil {
						p.Faces[fi].params = map[int32][]Value{}
					}
					p.Faces[fi].params[code] = vals
				}
			} else {
				if p.params == nil {
					p.params = map[int32][]Value{}
				}
				p.params[code] = vals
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
			if !exists {
				// Writing "" is a delete, and deleting a key that is not there
				// is NOTFOUND (4), as for llLinksetDataDelete (measured
				// 2026-12-13, audit finding K2, D73).
				obj.ldMu.Unlock()
				return IntVal(LINKSETDATA_NOTFOUND)
			}
			if entry.Pass != "" {
				obj.ldMu.Unlock()
				return IntVal(LINKSETDATA_EPROTECTED)
			}
			delete(obj.LinksetData, name)
			obj.ldMu.Unlock()
			fireLinksetDataEvent(s, LINKSETDATA_DELETE, name, "")
			return IntVal(LINKSETDATA_OK)
		}
		obj.ldMu.Lock()
		if obj.LinksetData == nil {
			obj.LinksetData = make(map[string]LinksetEntry)
		}
		existing, exists := obj.LinksetData[name]
		if exists && existing.Pass != "" {
			obj.ldMu.Unlock()
			return IntVal(LINKSETDATA_EPROTECTED)
		}
		if exists && existing.Value == value {
			// Rewriting a key with the value it already has changes nothing:
			// NOUPDATE (5), and no linkset_data event (measured 2026-12-13, D73).
			obj.ldMu.Unlock()
			return IntVal(LINKSETDATA_NOUPDATE)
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
			return IntVal(LINKSETDATA_EMEMORY)
		}
		obj.LinksetData[name] = LinksetEntry{Value: value}
		obj.ldMu.Unlock()
		fireLinksetDataEvent(s, LINKSETDATA_UPDATE, name, value)
		return IntVal(LINKSETDATA_OK)
	}

	m["llLinksetDataWriteProtected"] = func(s *Sim, args []Value) Value {
		name, value, pass := sarg(args, 0), sarg(args, 1), sarg(args, 2)
		obj := s.Object
		if value == "" {
			obj.ldMu.Lock()
			existing, exists := obj.LinksetData[name]
			if exists && existing.Pass != pass {
				obj.ldMu.Unlock()
				return IntVal(LINKSETDATA_EPROTECTED)
			}
			if !exists {
				obj.ldMu.Unlock()
				return IntVal(LINKSETDATA_NOTFOUND) // as llLinksetDataDeleteProtected
			}
			delete(obj.LinksetData, name)
			obj.ldMu.Unlock()
			fireLinksetDataEvent(s, LINKSETDATA_DELETE, name, "")
			return IntVal(LINKSETDATA_OK)
		}
		obj.ldMu.Lock()
		if obj.LinksetData == nil {
			obj.LinksetData = make(map[string]LinksetEntry)
		}
		existing, exists := obj.LinksetData[name]
		if exists && existing.Pass != pass {
			obj.ldMu.Unlock()
			return IntVal(LINKSETDATA_EPROTECTED)
		}
		if exists && existing.Value == value {
			obj.ldMu.Unlock()
			return IntVal(LINKSETDATA_NOUPDATE) // as llLinksetDataWrite (D73)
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
			return IntVal(LINKSETDATA_EMEMORY)
		}
		obj.LinksetData[name] = LinksetEntry{Value: value, Pass: pass}
		obj.ldMu.Unlock()
		// The event of a protected key carries no value: SL delivers
		// linkset_data(1, name, "") whatever was written (measured
		// 2026-12-13 with "x" and then "z" under a password).
		fireLinksetDataEvent(s, LINKSETDATA_UPDATE, name, "")
		return IntVal(LINKSETDATA_OK)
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
		// Returns an integer status (measured in-world 2026-07-27, raw source):
		// LINKSETDATA_NOTFOUND for a key that does not exist, LINKSETDATA_EPROTECTED
		// for a password-protected key, otherwise LINKSETDATA_OK.  (Unlike
		// llLinksetDataWrite(name, ""), a missing key is NOT a silent OK here.)
		name := sarg(args, 0)
		obj := s.Object
		obj.ldMu.Lock()
		existing, exists := obj.LinksetData[name]
		if !exists {
			obj.ldMu.Unlock()
			return IntVal(LINKSETDATA_NOTFOUND)
		}
		if existing.Pass != "" {
			obj.ldMu.Unlock()
			return IntVal(LINKSETDATA_EPROTECTED)
		}
		delete(obj.LinksetData, name)
		obj.ldMu.Unlock()
		fireLinksetDataEvent(s, LINKSETDATA_DELETE, name, "")
		return IntVal(LINKSETDATA_OK)
	}

	m["llLinksetDataDeleteProtected"] = func(s *Sim, args []Value) Value {
		// Same status contract as llLinksetDataDelete, but the supplied password
		// must match the key's: LINKSETDATA_NOTFOUND for a missing key,
		// LINKSETDATA_EPROTECTED on a password mismatch, else LINKSETDATA_OK
		// (missing-key -> NOTFOUND verified in-world 2026-07-27).
		name, pass := sarg(args, 0), sarg(args, 1)
		obj := s.Object
		obj.ldMu.Lock()
		existing, exists := obj.LinksetData[name]
		if !exists {
			obj.ldMu.Unlock()
			return IntVal(LINKSETDATA_NOTFOUND)
		}
		if existing.Pass != pass {
			obj.ldMu.Unlock()
			return IntVal(LINKSETDATA_EPROTECTED)
		}
		delete(obj.LinksetData, name)
		obj.ldMu.Unlock()
		fireLinksetDataEvent(s, LINKSETDATA_DELETE, name, "")
		return IntVal(LINKSETDATA_OK)
	}

	m["llLinksetDataDeleteFound"] = func(s *Sim, args []Value) Value {
		pattern, pass := sarg(args, 0), sarg(args, 1)
		re, err := lsdCompile(pattern)
		if err != nil {
			return ListVal([]Value{IntVal(0), IntVal(0)})
		}
		obj := s.Object
		obj.ldMu.Lock()
		var deleted []string
		var skipped int32
		for k, entry := range obj.LinksetData {
			if !lsdMatch(re, k) {
				continue
			}
			// The pass must match each key's protection EXACTLY: an open key
			// (empty Pass) is deleted only when pass is "", and a protected key
			// only when pass equals its stored password.  Supplying a non-empty
			// pass does NOT delete open keys (live-confirmed, verify-lsddf.lsl).
			if entry.Pass != pass {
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
			fireLinksetDataEvent(s, LINKSETDATA_MULTIDELETE, strings.Join(deleted, ","), "")
		}
		return ListVal([]Value{IntVal(int32(len(deleted))), IntVal(skipped)})
	}

	m["llLinksetDataReset"] = func(s *Sim, args []Value) Value {
		obj := s.Object
		obj.ldMu.Lock()
		obj.LinksetData = make(map[string]LinksetEntry)
		obj.ldMu.Unlock()
		fireLinksetDataEvent(s, LINKSETDATA_RESET, "", "")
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
		re, err := lsdCompile(pattern)
		if err != nil {
			return IntVal(0)
		}
		obj := s.Object
		obj.ldMu.RLock()
		var n int32
		for k := range obj.LinksetData {
			if lsdMatch(re, k) {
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
		re, err := lsdCompile(pattern)
		if err != nil {
			return ListVal(nil)
		}
		obj := s.Object
		obj.ldMu.RLock()
		var keys []string
		for k := range obj.LinksetData {
			if lsdMatch(re, k) {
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

// The llLinksetData* "Found" matchers (DeleteFound / CountFound / FindKeys) run
// Boost.Regex in POSIX-Extended mode over raw UTF-8 BYTES with ASCII-only
// classes and case-folding (live-probed on Agni 2026-07-15; see the
// reference_lsd_regex_engine memory and sl_bench/verify-lsdre*.lsl). Go's RE2 is
// rune-oriented and Unicode-aware and lacks Boost's escape extensions, so a raw
// regexp.Compile diverges on two axes: (1) '.', anchors and quantifiers count
// runes not bytes, wrong for any multi-byte key; (2) \l \u \e \< \> are invalid
// in RE2. lsdCompile bridges both: it rewrites the Boost escapes to RE2
// equivalents, then maps each pattern byte to a rune so RE2 matches byte-by-byte
// (Boost narrow-char semantics). Keys must be matched through lsdMatch, which
// applies the same byte->rune mapping. Backreferences and lookahead are left
// alone: RE2 rejects them, and so does SL (both yield an empty result). Known
// residual: RE2's (?i) folds Latin-1 letters 0xC0-0xFF that SL leaves alone --
// only observable with (?i) against a raw high-byte literal.
func lsdCompile(pattern string) (*regexp.Regexp, error) {
	// Reject the patterns SL/Boost rejects but RE2 would accept (see
	// lsdBoostRejects); a rejected pattern yields an empty result, matching SL.
	if lsdBoostRejects(pattern) {
		return nil, fmt.Errorf("lsd: pattern rejected by SL's regex grammar")
	}
	re, err := regexp.Compile(lsdByteRunes(translateBoostRegex(pattern)))
	if err != nil {
		return nil, err
	}
	// Boost POSIX-Extended is leftmost-LONGEST; Go RE2 defaults to leftmost-
	// first. The distinction is visible when an alternation can match empty at a
	// position where another branch matches non-empty (e.g. `^[[:punct:]]*|...`
	// on "foo_bar"): leftmost-first takes the empty branch and lsdMatch's
	// non-empty check then misses the real match. Longest mode matches SL and
	// keeps the non-empty scan reliable.
	re.Longest()
	return re, nil
}

// lsdBoostRejects reports whether a pattern is one SL/Boost rejects as a compile
// error (yielding an empty result) even though RE2 accepts it (probed
// 2026-07-15, verify-lsdre4.lsl / verify-lsdre5.lsl):
//   - an inline "(?i)" flag anywhere other than offset 0 (SL allows it only as a
//     whole-pattern prefix; RE2 honours it anywhere), and
//   - a zero-width assertion escape (\< \> \b \B \A \z \Z) immediately followed
//     by a quantifier (SL rejects quantifying an assertion; RE2 folds it away).
//
// The scan skips escaped characters and tracks [...] bracket-expression context
// (where "(?i)" is literal text and \b is a backspace member, not an assertion).
func lsdBoostRejects(pattern string) bool {
	r := []rune(pattern)
	n := len(r)
	inClass := false
	for i := 0; i < n; i++ {
		c := r[i]
		if c == '\\' && i+1 < n {
			if !inClass && lsdAssertionEsc(r[i+1]) && lsdQuantAt(r, i+2) {
				return true
			}
			i++ // skip the escaped character
			continue
		}
		if inClass {
			if c == ']' {
				inClass = false
			}
			continue
		}
		switch {
		case c == '[':
			inClass = true
			if i+1 < n && r[i+1] == '^' { // negation, then an optional literal ]
				i++
			}
			if i+1 < n && r[i+1] == ']' { // a ] right after [ or [^ is a member
				i++
			}
		case c == '(' && i+3 < n && r[i+1] == '?' && r[i+2] == 'i' && r[i+3] == ')':
			if i != 0 {
				return true
			}
			i += 3
		}
	}
	return false
}

// lsdAssertionEsc reports whether \<e> is a zero-width assertion escape.
func lsdAssertionEsc(e rune) bool {
	switch e {
	case '<', '>', 'b', 'B', 'A', 'z', 'Z':
		return true
	}
	return false
}

// lsdQuantAt reports whether r[i] begins a quantifier (*, +, ?, or {digit).
func lsdQuantAt(r []rune, i int) bool {
	if i >= len(r) {
		return false
	}
	switch r[i] {
	case '*', '+', '?':
		return true
	case '{':
		return i+1 < len(r) && r[i+1] >= '0' && r[i+1] <= '9'
	}
	return false
}

// lsdMatch reports whether key matches the compiled LSD pattern, applying the
// byte->rune mapping so matching is byte-oriented like SL. SL/Boost's Found
// matchers require a NON-EMPTY match (match_not_null): a pattern that can only
// match the empty string does not select a key -- e.g. `0*` matches "a0"
// (the "0" at index 1) but not "abc" (probed 2026-07-15, verify-lsdre4.lsl).
// RE2's MatchString counts empty matches, so scan for any match span of length
// > 0 instead. FindAllStringIndex visits every position, so it surfaces a
// non-empty match wherever one exists.
func lsdMatch(re *regexp.Regexp, key string) bool {
	for _, loc := range re.FindAllStringIndex(lsdByteRunes(key), -1) {
		if loc[1] > loc[0] {
			return true
		}
	}
	return false
}

// lsdByteRunes maps each byte of s to the rune U+00XX with that value, so a
// rune-oriented engine (RE2) treats the string one byte at a time -- '.' matches
// a single UTF-8 byte, not a codepoint, matching Boost's narrow-char engine.
func lsdByteRunes(s string) string {
	bs := []byte(s)
	rs := make([]rune, len(bs))
	for i, b := range bs {
		rs[i] = rune(b)
	}
	return string(rs)
}

// translateBoostRegex rewrites the Boost/GNU regex escapes SL supports but RE2
// does not, into RE2-equivalent syntax: \l -> [[:lower:]], \u -> [[:upper:]],
// \e -> \x1b, and the directional word boundaries \< and \> -> \b. All other
// escapes (including \d \w \s \A \z \b, backreferences, and lookahead) pass
// through unchanged. Character-class context is tracked so \l/\u/\e inside a
// bracket expression translate to their in-class forms ([:lower:] etc.).
// lsdLiteralizeEsc reports whether \<e>, outside a character class, is an escape
// that SL/Boost turns into the literal character e but RE2 rejects. That is any
// ASCII letter that is not one of RE2's recognized escapes (the C-style escapes
// a f n r t v x, the class shorthands d D s S w W, and the boundary/anchor
// escapes b B A z Z). Non-letters are left untouched: RE2 treats \<punct> as the
// literal punctuation, as Boost does. l, u, e, < and > are handled before this.
func lsdLiteralizeEsc(e rune) bool {
	if !(e >= 'a' && e <= 'z' || e >= 'A' && e <= 'Z') {
		return false
	}
	switch e {
	case 'a', 'f', 'n', 'r', 't', 'v', 'x',
		'd', 'D', 's', 'S', 'w', 'W',
		'b', 'B', 'A', 'z', 'Z':
		return false
	}
	return true
}

func translateBoostRegex(pattern string) string {
	r := []rune(pattern)
	n := len(r)
	var b strings.Builder
	for i := 0; i < n; {
		switch c := r[i]; {
		case c == '\\' && i+1 < n:
			switch r[i+1] {
			case 'l':
				b.WriteString("[[:lower:]]")
			case 'u':
				b.WriteString("[[:upper:]]")
			case 'e':
				b.WriteString(`\x1b`)
			case '<', '>':
				b.WriteString(`\b`)
			default:
				if lsdLiteralizeEsc(r[i+1]) {
					// Boost makes an unrecognized escape the literal character
					// (probed: \q -> "q", \y -> "y"); RE2 would reject it.
					b.WriteRune(r[i+1])
				} else {
					b.WriteRune(c)
					b.WriteRune(r[i+1])
				}
			}
			i += 2
		case c == '[':
			i = translateBoostClass(&b, r, i)
		default:
			b.WriteRune(c)
			i++
		}
	}
	return b.String()
}

// translateBoostClass copies the bracket expression starting at r[i]=='[' to b,
// translating \l/\u/\e to their in-class forms, and returns the index just past
// the closing ']'. It steps over the POSIX [:...:], [.....] and [=...=] sub-
// brackets (which themselves contain ']') so it finds the true class end. An
// unterminated class is copied as-is; RE2 then reports the error, and the caller
// treats a compile error as "no matches", matching SL.
func translateBoostClass(b *strings.Builder, r []rune, i int) int {
	n := len(r)
	b.WriteRune(r[i]) // '['
	i++
	if i < n && r[i] == '^' { // negation
		b.WriteRune(r[i])
		i++
	}
	if i < n && r[i] == ']' { // a ']' right after '[' or '[^' is a literal member
		b.WriteRune(r[i])
		i++
	}
	for i < n {
		c := r[i]
		if c == ']' {
			b.WriteRune(c)
			return i + 1
		}
		// POSIX sub-bracket [:name:], [.name.], [=name=]: copy verbatim.
		if c == '[' && i+1 < n && (r[i+1] == ':' || r[i+1] == '.' || r[i+1] == '=') {
			delim := r[i+1]
			b.WriteRune(r[i])
			b.WriteRune(r[i+1])
			i += 2
			for i+1 < n && !(r[i] == delim && r[i+1] == ']') {
				b.WriteRune(r[i])
				i++
			}
			if i+1 < n {
				b.WriteRune(r[i])
				b.WriteRune(r[i+1])
				i += 2
			}
			continue
		}
		if c == '\\' && i+1 < n {
			switch e := r[i+1]; e {
			case 'l':
				b.WriteString("[:lower:]")
			case 'u':
				b.WriteString("[:upper:]")
			case 'd', 'w', 's':
				// Recognized class shorthands; RE2 accepts them inside a class.
				b.WriteRune('\\')
				b.WriteRune(e)
			default:
				// POSIX bracket expressions treat backslash as a LITERAL member,
				// so an unrecognized in-class escape \X is the two members '\'
				// and X -- e.g. [\e] = {'\','e'} (probed 2026-07-15,
				// verify-lsdre6.lsl H3). \\ is a literal backslash in RE2.
				b.WriteString(`\\`)
				b.WriteRune(e)
			}
			i += 2
			continue
		}
		b.WriteRune(c)
		i++
	}
	return i // unterminated; RE2 will reject -> empty result, like SL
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

// invNamesByType returns the names of pb's inventory items of the given type
// (InventoryAll = any type), sorted case-sensitive ASCII ascending -- the order
// live SL returns them via llGetInventoryName (D14, verified live 2026-06-20:
// INVENTORY_ALL is a single global name sort, NOT grouped by type).  Caller
// holds pb's lock.
func invNamesByType(pb *PrimBase, invType int) []string {
	var names []string
	for _, item := range pb.Inventory {
		if invType == InventoryAll || item.Type == invType {
			names = append(names, item.Name)
		}
	}
	sort.Strings(names)
	return names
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
		names := invNamesByType(pb, invType)
		pb.Unlock()
		if number < 0 || number >= len(names) {
			return StringVal("")
		}
		return StringVal(names[number])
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
		isScript := true
		for i, item := range pb.Inventory {
			if item.Name == name {
				isScript = item.Type == InventoryScript
				pb.Inventory = append(pb.Inventory[:i], pb.Inventory[i+1:]...)
				break
			}
		}
		// A script under that name goes with its item, running or not.
		var gone, kept []*Sim
		for _, sim := range pb.Scripts {
			if isScript && sim.ScriptName == name {
				gone = append(gone, sim)
			} else {
				kept = append(kept, sim)
			}
		}
		pb.Scripts = kept
		pb.Unlock()
		for _, sim := range gone {
			if s.World != nil {
				s.World.retire(sim)
			}
			if sim == s {
				// It finishes what it is doing, up to its next llSleep.
				s.retireSelf()
			} else {
				// Another script is destroyed on the spot: mid-handler, mid
				// llSleep or mid-loop, with everything it had queued, its
				// timer and its listens (measured in live SL 2026-12-13,
				// D75, 3 runs).  It is not told about it, and neither are
				// the others: no changed(CHANGED_INVENTORY) followed.
				sim.destroy()
			}
		}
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

	// llAllowInventoryDrop lets non-owners drop inventory into this prim (Phase 2
	// G7); the simulator stores the flag.
	m["llAllowInventoryDrop"] = func(s *Sim, args []Value) Value {
		s.Prim.Lock()
		s.Prim.AllowDrop = iarg(args, 0) != 0
		s.Prim.Unlock()
		return Value{}
	}

	// llGiveAgentInventory moves items into the target avatar's inventory (Phase
	// 2 G8): integer llGiveAgentInventory(key agent, string folder, list items,
	// list options).  Returns TRUE if the avatar is present.
	m["llGiveAgentInventory"] = func(s *Sim, args []Value) Value {
		if s.World == nil {
			return IntVal(0)
		}
		agent := s.World.FindAgent(sarg(args, 0))
		if agent == nil {
			return IntVal(0)
		}
		for _, item := range larg(args, 2) {
			name := item.String()
			if !s.giveAgentInventory(agent, name) {
				shoutDebug(s, "llGiveAgentInventory: item not found: "+name)
			}
		}
		return IntVal(1)
	}

	// llGiveInventory moves a copy of an inventory item into the target prim
	// (Category E).  Arriving scripts are disabled (do not auto-run); the target
	// receives changed(CHANGED_INVENTORY).
	m["llGiveInventory"] = func(s *Sim, args []Value) Value {
		targetID := sarg(args, 0)
		name := sarg(args, 1)
		if s.World == nil {
			return Value{}
		}
		target := s.World.FindPrim(targetID)
		if target == nil {
			shoutDebug(s, "llGiveInventory: target not found: "+targetID)
			return Value{}
		}
		if !s.giveInventory(target.Base(), name, true) {
			shoutDebug(s, "llGiveInventory: item not found: "+name)
		}
		return Value{}
	}

	// llGiveInventoryList moves a list of inventory items into the target prim
	// (Category E).  Arriving scripts are disabled; the target receives a single
	// changed(CHANGED_INVENTORY) once all items are delivered.
	m["llGiveInventoryList"] = func(s *Sim, args []Value) Value {
		targetID := sarg(args, 0)
		items := larg(args, 2)
		if s.World == nil {
			return Value{}
		}
		target := s.World.FindPrim(targetID)
		if target == nil {
			shoutDebug(s, "llGiveInventoryList: target not found: "+targetID)
			return Value{}
		}
		gave := false
		for _, v := range items {
			name := v.String()
			if s.giveInventory(target.Base(), name, false) {
				gave = true
			} else {
				shoutDebug(s, "llGiveInventoryList: item not found: "+name)
			}
		}
		if gave {
			target.Base().DeliverEvent("changed", IntVal(changedInventory))
		}
		return Value{}
	}

	// llDie removes this object from the world and stops its scripts (Category E).
	m["llDie"] = func(s *Sim, _ []Value) Value {
		s.die()
		return Value{} // unreachable; die panics to interrupt the script
	}

	// llRezObject / llRezAtRoot instantiate an inventory object into the world
	// (Category E).  Headless, the two differ only in placement semantics, which
	// the simulator does not distinguish.
	rez := func(s *Sim, args []Value) Value {
		s.rezObject(sarg(args, 0), varg(args, 1), rarg(args, 3), iarg(args, 4))
		return Value{}
	}
	m["llRezObject"] = rez
	m["llRezAtRoot"] = rez

	// llSetRemoteScriptAccessPin stores the pin that authorizes llRemoteLoadScriptPin.
	m["llSetRemoteScriptAccessPin"] = func(s *Sim, args []Value) Value {
		s.Prim.Lock()
		s.Prim.ScriptPin = iarg(args, 0)
		s.Prim.Unlock()
		return Value{}
	}

	// llRemoteLoadScriptPin copies a script from this prim into the target prim
	// (Phase 2 G7) when the pin matches the target's set pin.  Arriving scripts
	// run when `running` is true, otherwise they are added disabled.
	m["llRemoteLoadScriptPin"] = func(s *Sim, args []Value) Value {
		s.remoteLoadScriptPin(sarg(args, 0), sarg(args, 1), iarg(args, 2), iarg(args, 3) != 0, iarg(args, 4))
		return Value{}
	}

	// llRemoteLoadScript is the obsolete (pin-less) predecessor; SL no-ops it
	// (always blocked), so the simulator does too.
	m["llRemoteLoadScript"] = func(_ *Sim, _ []Value) Value { return Value{} }

	// -- Rez / lifecycle extras (Phase 2 G6) ---------------------------------
	m["llGetStartParameter"] = func(s *Sim, _ []Value) Value { return IntVal(s.startParam) }
	m["llGetStartString"] = func(_ *Sim, _ []Value) Value { return StringVal("") } // deprecated
	m["llRezObjectWithParams"] = func(s *Sim, args []Value) Value {
		s.Prim.Lock()
		cp, cr := s.Prim.Pos, s.Prim.Rot
		s.Prim.Unlock()
		defPos := [3]float64{float64(cp[0]), float64(cp[1]), float64(cp[2])}
		defRot := [4]float64{float64(cr[0]), float64(cr[1]), float64(cr[2]), float64(cr[3])}
		pos, rot, param := parseRezParams(larg(args, 1), defPos, defRot)
		key := s.rezObjectCore(sarg(args, 0), pos, rot, param)
		if key == "" {
			return KeyVal(NullKey)
		}
		return KeyVal(key)
	}
	m["llDerezObject"] = func(s *Sim, args []Value) Value {
		if s.World != nil {
			if p := s.World.FindPrim(sarg(args, 0)); p != nil && p.Base().Object != nil {
				destroyObject(s.World, p.Base().Object)
				return IntVal(1)
			}
		}
		return IntVal(0)
	}
	m["llDetectedRezzer"] = func(s *Sim, args []Value) Value {
		if r, ok := s.detectedAt(iarg(args, 0)); ok {
			return KeyVal(r.Rezzer)
		}
		return KeyVal(NullKey)
	}
	// llGodLikeRezObject rezzes from an asset UUID; with no asset store it no-ops.
	m["llGodLikeRezObject"] = func(_ *Sim, _ []Value) Value { return Value{} }

	// -- Script & object management (Phase 2 G7) -----------------------------
	m["llGetObjectPermMask"] = func(s *Sim, args []Value) Value {
		return IntVal(int32(s.Prim.permMask(int(iarg(args, 0)))))
	}
	m["llSetObjectPermMask"] = func(s *Sim, args []Value) Value {
		s.Prim.setPermMask(int(iarg(args, 0)), int(iarg(args, 1)))
		return Value{}
	}
	m["llGetObjectLinkKey"] = func(s *Sim, args []Value) Value {
		if s.World != nil {
			if p := s.World.FindPrim(sarg(args, 0)); p != nil {
				if k := objectPrimKey(p.Base().Object, iarg(args, 1)); k != "" {
					return KeyVal(k)
				}
			}
		}
		return KeyVal(NullKey)
	}
	m["llGetObjectPrimCount"] = func(s *Sim, args []Value) Value {
		if s.World != nil {
			if p := s.World.FindPrim(sarg(args, 0)); p != nil && p.Base().Object != nil {
				return IntVal(int32(len(p.Base().Object.Prims)))
			}
		}
		return IntVal(0)
	}
	m["llReturnObjectsByID"] = func(s *Sim, args []Value) Value {
		if s.World == nil {
			return IntVal(0)
		}
		seen := map[*Object]bool{}
		var n int32
		for _, v := range larg(args, 0) {
			if p := s.World.FindPrim(v.String()); p != nil && p.Base().Object != nil {
				if obj := p.Base().Object; !seen[obj] {
					seen[obj] = true
					destroyObject(s.World, obj)
					n++
				}
			}
		}
		return IntVal(n)
	}
	m["llReturnObjectsByOwner"] = func(s *Sim, args []Value) Value {
		if s.World == nil {
			return IntVal(0)
		}
		owner := sarg(args, 0)
		var n int32
		for _, obj := range s.World.Objects() {
			if rootOwner(obj) == owner {
				destroyObject(s.World, obj)
				n++
			}
		}
		return IntVal(n)
	}

	// -- Avatar data, lookup & the dataserver pattern (Phase 2 G8) -----------
	m["llName2Key"] = func(s *Sim, args []Value) Value {
		name := sarg(args, 0)
		if s.World != nil {
			for _, a := range s.World.Agents() {
				a.Lock()
				an := a.Name
				a.Unlock()
				if an == name {
					return KeyVal(a.UUID)
				}
			}
		}
		return KeyVal(NullKey)
	}
	m["llRequestUserKey"] = func(s *Sim, args []Value) Value {
		username := sarg(args, 0)
		res := NullKey
		if s.World != nil {
			for _, a := range s.World.Agents() {
				a.Lock()
				u := a.Username
				a.Unlock()
				if u == username {
					res = a.UUID
					break
				}
			}
		}
		return s.dataserverRequest(res)
	}
	m["llRequestAgentData"] = func(s *Sim, args []Value) Value {
		var a *Agent
		if s.World != nil {
			a = s.World.FindAgent(sarg(args, 0))
		}
		res := ""
		switch iarg(args, 1) {
		case dataOnline:
			if a != nil {
				res = "1"
			} else {
				res = "0"
			}
		case dataName:
			if a != nil {
				a.Lock()
				res = a.Name
				a.Unlock()
			}
		case dataBorn:
			if a != nil {
				a.Lock()
				res = a.Born
				a.Unlock()
			}
		case dataRating:
			res = "0, 0, 0, 0, 0, 0"
		case dataPayinfo:
			res = "0"
		}
		return s.dataserverRequest(res)
	}
	m["llRequestUsername"] = func(s *Sim, args []Value) Value {
		res := ""
		if s.World != nil {
			if a := s.World.FindAgent(sarg(args, 0)); a != nil {
				a.Lock()
				res = a.Username
				a.Unlock()
			}
		}
		return s.dataserverRequest(res)
	}
	m["llRequestDisplayName"] = func(s *Sim, args []Value) Value {
		res := ""
		if s.World != nil {
			if a := s.World.FindAgent(sarg(args, 0)); a != nil {
				a.Lock()
				res = a.Display
				a.Unlock()
			}
		}
		return s.dataserverRequest(res)
	}
	m["llGetAgentLanguage"] = func(s *Sim, args []Value) Value {
		if s.World != nil {
			if a := s.World.FindAgent(sarg(args, 0)); a != nil {
				a.Lock()
				l := a.Language
				a.Unlock()
				return StringVal(l)
			}
		}
		return StringVal("")
	}
	m["llGetAgentList"] = func(s *Sim, _ []Value) Value {
		var out []Value
		if s.World != nil {
			for _, a := range s.World.Agents() {
				out = append(out, KeyVal(a.UUID))
			}
		}
		return ListVal(out)
	}
	attachedList := func(s *Sim, avatarID string) []Value {
		var out []Value
		if s.World == nil {
			return out
		}
		agent := s.World.FindAgent(avatarID)
		if agent == nil {
			return out
		}
		for _, obj := range s.World.Objects() {
			if att, _ := obj.Attachment(); att == agent && len(obj.Prims) > 0 {
				out = append(out, KeyVal(obj.Prims[0].Base().UUID))
			}
		}
		return out
	}
	m["llGetAttachedList"] = func(s *Sim, args []Value) Value {
		return ListVal(attachedList(s, sarg(args, 0)))
	}
	m["llGetAttachedListFiltered"] = func(s *Sim, args []Value) Value {
		return ListVal(attachedList(s, sarg(args, 0)))
	}

	// -- Geometry helpers (Phase 2 G9) ---------------------------------------
	m["llGetBoundingBox"] = func(s *Sim, args []Value) Value {
		id := sarg(args, 0)
		var sz Vector
		if s.World != nil {
			if p, a := s.World.Resolve(id); a != nil {
				a.Lock()
				sz = a.Size
				a.Unlock()
			} else if p != nil {
				sz = objectSize(p.Base().Object)
			}
		} else if s.Object != nil {
			sz = objectSize(s.Object)
		}
		half := Vector{sz[0] / 2, sz[1] / 2, sz[2] / 2}
		return ListVal([]Value{
			PrimVecToVal(Vector{-half[0], -half[1], -half[2]}),
			PrimVecToVal(half),
		})
	}
	m["llGetGeometricCenter"] = func(s *Sim, _ []Value) Value {
		if s.Object == nil || len(s.Object.Prims) <= 1 {
			return VectorVal(0, 0, 0)
		}
		var sum Vector
		for _, p := range s.Object.Prims[1:] { // root is the origin of its own frame
			pb := p.Base()
			pb.Lock()
			pp := pb.Pos
			pb.Unlock()
			sum = Vector{sum[0] + pp[0], sum[1] + pp[1], sum[2] + pp[2]}
		}
		n := float32(len(s.Object.Prims))
		return PrimVecToVal(Vector{sum[0] / n, sum[1] / n, sum[2] / n})
	}
	m["llGetMaxScaleFactor"] = func(s *Sim, _ []Value) Value {
		mx, _ := scaleLimits(objectSize(s.Object))
		return FloatVal(mx)
	}
	m["llGetMinScaleFactor"] = func(s *Sim, _ []Value) Value {
		_, mn := scaleLimits(objectSize(s.Object))
		return FloatVal(mn)
	}
	m["llScaleByFactor"] = func(s *Sim, args []Value) Value {
		if scaleObjectBy(s.Object, farg(args, 0)) {
			return IntVal(1)
		}
		return IntVal(0)
	}
	m["llGetLinkNumberOfSides"] = func(s *Sim, args []Value) Value {
		p := s.primForLink(iarg(args, 0))
		if p == nil {
			return IntVal(0)
		}
		return IntVal(int32(primNumSides(p)))
	}

	// -- Notecard reading (Phase 3 G11) --------------------------------------
	m["llGetNumberOfNotecardLines"] = func(s *Sim, args []Value) Value {
		lines, ok := s.notecardLines(sarg(args, 0))
		if !ok {
			shoutDebug(s, "llGetNumberOfNotecardLines: no notecard "+sarg(args, 0))
			return s.dataserverRequest("")
		}
		return s.dataserverRequest(strconv.Itoa(len(lines)))
	}
	m["llGetNotecardLine"] = func(s *Sim, args []Value) Value {
		line, ok := s.notecardLine(sarg(args, 0), iarg(args, 1))
		if !ok {
			shoutDebug(s, "llGetNotecardLine: no notecard "+sarg(args, 0))
			line = ncEOF
		}
		return s.dataserverRequest(line)
	}
	m["llGetNotecardLineSync"] = func(s *Sim, args []Value) Value {
		line, ok := s.notecardLine(sarg(args, 0), iarg(args, 1))
		if !ok {
			return StringVal(ncEOF)
		}
		return StringVal(line)
	}
	m["llFindNotecardTextCount"] = func(s *Sim, args []Value) Value {
		// Total OCCURRENCES (not matching-line count), delivered async via the
		// dataserver (D12).
		matches := s.findNotecardText(sarg(args, 0), sarg(args, 1))
		return s.dataserverRequest(strconv.Itoa(len(matches)))
	}
	m["llFindNotecardTextSync"] = func(s *Sim, args []Value) Value {
		matches := s.findNotecardText(sarg(args, 0), sarg(args, 1))
		start := iarg(args, 2)
		count := iarg(args, 3)
		// start = OCCURRENCE index to begin at; out of range -> no matches.
		if start < 0 || int(start) >= len(matches) {
			return ListVal(nil)
		}
		sel := matches[start:]
		// count: 0 -> all remaining, <0 -> 1, >0 -> at most count (D12).
		limit := len(sel)
		if count < 0 {
			limit = 1
		} else if count > 0 && int(count) < limit {
			limit = int(count)
		}
		out := make([]Value, 0, limit*3)
		for _, mt := range sel[:limit] {
			out = append(out, IntVal(mt.line), IntVal(mt.pos), IntVal(mt.length))
		}
		return ListVal(out)
	}
	m["llRequestInventoryData"] = func(s *Sim, args []Value) Value {
		pb := s.Prim
		pb.Lock()
		idx := invFindItem(pb, sarg(args, 0))
		landmark := idx >= 0 && pb.Inventory[idx].Type == InventoryLandmark
		pb.Unlock()
		res := ""
		if landmark {
			res = "<0.000000, 0.000000, 0.000000>" // no landmark coordinates modeled
		}
		return s.dataserverRequest(res)
	}

	// -- Sit system (Phase 3 G12) --------------------------------------------
	setSitTarget := func(p Prim, v [3]float64, r [4]float64) {
		pb := p.Base()
		pb.Lock()
		pb.SitTarget = Vector{float32(v[0]), float32(v[1]), float32(v[2])}
		pb.SitRot = Rotation{float32(r[0]), float32(r[1]), float32(r[2]), float32(r[3])}
		pb.Unlock()
	}
	m["llSitTarget"] = func(s *Sim, args []Value) Value {
		setSitTarget(s.PrimFull, varg(args, 0), rarg(args, 1))
		return Value{}
	}
	m["llLinkSitTarget"] = func(s *Sim, args []Value) Value {
		v, r := varg(args, 1), rarg(args, 2)
		for _, p := range s.primsForLink(iarg(args, 0)) {
			setSitTarget(p, v, r)
		}
		return Value{}
	}
	m["llAvatarOnSitTarget"] = func(s *Sim, _ []Value) Value {
		return KeyVal(seatedOn(s.PrimFull))
	}
	m["llAvatarOnLinkSitTarget"] = func(s *Sim, args []Value) Value {
		return KeyVal(seatedOn(s.primForLink(iarg(args, 0))))
	}
	m["llUnSit"] = func(s *Sim, args []Value) Value {
		s.unseatAgent(sarg(args, 0))
		return Value{}
	}
	m["llSitOnLink"] = func(s *Sim, args []Value) Value {
		p := s.primForLink(iarg(args, 1))
		if p != nil && s.seatAgent(p, sarg(args, 0)) {
			return IntVal(1)
		}
		return IntVal(0)
	}
	m["llGetLinkSitFlags"] = func(s *Sim, args []Value) Value {
		p := s.primForLink(iarg(args, 0))
		if p == nil {
			return IntVal(0)
		}
		pb := p.Base()
		pb.Lock()
		f := pb.SitFlags
		pb.Unlock()
		return IntVal(f)
	}
	m["llSetLinkSitFlags"] = func(s *Sim, args []Value) Value {
		f := iarg(args, 1)
		for _, p := range s.primsForLink(iarg(args, 0)) {
			pb := p.Base()
			pb.Lock()
			pb.SitFlags = f
			pb.Unlock()
		}
		return Value{}
	}
	m["llSetSitText"] = func(s *Sim, args []Value) Value {
		s.Prim.Lock()
		s.Prim.SitText = sarg(args, 0)
		s.Prim.Unlock()
		return Value{}
	}
	m["llSetTouchText"] = func(s *Sim, args []Value) Value {
		s.Prim.Lock()
		s.Prim.TouchText = sarg(args, 0)
		s.Prim.Unlock()
		return Value{}
	}

	// -- Sensors & collisions (Phase 3 G13) ----------------------------------
	m["llSensor"] = func(s *Sim, args []Value) Value {
		s.startSensor(&sensorRequest{
			name: sarg(args, 0), id: sarg(args, 1), typ: iarg(args, 2),
			rng: farg(args, 3), arc: farg(args, 4),
		})
		return Value{}
	}
	m["llSensorRepeat"] = func(s *Sim, args []Value) Value {
		s.startSensorRepeat(&sensorRequest{
			name: sarg(args, 0), id: sarg(args, 1), typ: iarg(args, 2),
			rng: farg(args, 3), arc: farg(args, 4), rate: farg(args, 5),
		})
		return Value{}
	}
	m["llSensorRemove"] = func(s *Sim, _ []Value) Value {
		s.removeSensor()
		return Value{}
	}
	// Collision tuning has no observable headless effect.
	for _, n := range []string{"llCollisionFilter", "llCollisionSound",
		"llCollisionSprite", "llPassCollisions", "llVolumeDetect"} {
		m[n] = func(_ *Sim, _ []Value) Value { return Value{} }
	}
}
