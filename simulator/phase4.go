package simulator

// Phase 4 G14-G17: larger but mostly headless world models -- environment/sky,
// parcel/estate, avatar camera/controls/animation, and economy/social/teleport.
// Most readers return configured constants or stored parcel/environment data;
// the avatar-facing setters that have observable state (animations, teleport
// position, region move) mutate the Agent / prim they target.

// addPhase4Builtins registers the G14-G17 functions into m.
func addPhase4Builtins(m map[string]func(*Sim, []Value) Value) {
	addEnvironmentBuiltins(m)
	addParcelBuiltins(m)
	addAvatarUIBuiltins(m)
	addEconomyBuiltins(m)
}

// -- G14 Environment / terrain / sky -----------------------------------------

func addEnvironmentBuiltins(m map[string]func(*Sim, []Value) Value) {
	m["llGetSunDirection"] = func(s *Sim, _ []Value) Value { return PrimVecToVal(s.env().SunDir) }
	m["llGetRegionSunDirection"] = m["llGetSunDirection"]
	m["llGetMoonDirection"] = func(s *Sim, _ []Value) Value { return PrimVecToVal(s.env().MoonDir) }
	m["llGetRegionMoonDirection"] = m["llGetMoonDirection"]
	m["llGetSunRotation"] = func(s *Sim, _ []Value) Value { return PrimRotToVal(s.env().SunRot) }
	m["llGetRegionSunRotation"] = m["llGetSunRotation"]
	m["llGetMoonRotation"] = func(s *Sim, _ []Value) Value { return PrimRotToVal(s.env().MoonRot) }
	m["llGetRegionMoonRotation"] = m["llGetMoonRotation"]
	m["llGetTimeOfDay"] = func(s *Sim, _ []Value) Value { return FloatVal(s.timeOfDay()) }
	m["llGetRegionTimeOfDay"] = m["llGetTimeOfDay"]
	m["llGetDayLength"] = func(s *Sim, _ []Value) Value { return IntVal(s.env().DayLength) }
	m["llGetRegionDayLength"] = m["llGetDayLength"]
	m["llGetDayOffset"] = func(s *Sim, _ []Value) Value { return IntVal(s.env().DayOffset) }
	m["llGetRegionDayOffset"] = m["llGetDayOffset"]

	m["llWater"] = func(s *Sim, _ []Value) Value { return FloatVal(s.env().WaterHeight) }
	m["llGround"] = func(s *Sim, _ []Value) Value { return FloatVal(s.env().GroundHeight) }
	m["llGroundNormal"] = func(_ *Sim, _ []Value) Value { return VectorVal(0, 0, 1) } // flat region
	m["llGroundSlope"] = func(_ *Sim, _ []Value) Value { return VectorVal(0, 0, 0) }
	m["llGroundContour"] = func(_ *Sim, _ []Value) Value { return VectorVal(0, 0, 0) }
	m["llWind"] = func(_ *Sim, _ []Value) Value { return VectorVal(0, 0, 0) }
	m["llCloud"] = func(_ *Sim, _ []Value) Value { return FloatVal(0) }
	m["llEdgeOfWorld"] = func(_ *Sim, _ []Value) Value { return IntVal(1) } // no neighbour regions

	m["llGetEnv"] = func(s *Sim, args []Value) Value { return StringVal(s.getEnv(sarg(args, 0))) }
	m["llGetEnvironment"] = func(_ *Sim, _ []Value) Value { return ListVal(nil) }

	// Setters and unmodeled actions: accepted no-ops (return TRUE where typed).
	m["llModifyLand"] = func(_ *Sim, _ []Value) Value { return Value{} }
	m["llGroundRepel"] = func(_ *Sim, _ []Value) Value { return Value{} }
	m["llSetGroundTexture"] = func(_ *Sim, _ []Value) Value { return IntVal(1) }
	m["llSetEnvironment"] = func(_ *Sim, _ []Value) Value { return IntVal(1) }
	m["llReplaceEnvironment"] = func(_ *Sim, _ []Value) Value { return IntVal(1) }
	m["llSetAgentEnvironment"] = func(_ *Sim, _ []Value) Value { return IntVal(1) }
	m["llReplaceAgentEnvironment"] = func(_ *Sim, _ []Value) Value { return IntVal(1) }
}

// -- G15 Parcel / land / estate ----------------------------------------------

func addParcelBuiltins(m map[string]func(*Sim, []Value) Value) {
	m["llGetParcelDetails"] = func(s *Sim, args []Value) Value {
		p := s.parcel()
		var out []Value
		for _, code := range larg(args, 1) {
			switch code.ToInt().ival {
			case PARCEL_DETAILS_NAME:
				out = append(out, StringVal(p.Name))
			case PARCEL_DETAILS_DESC:
				out = append(out, StringVal(p.Desc))
			case PARCEL_DETAILS_OWNER:
				out = append(out, KeyVal(p.Owner))
			case PARCEL_DETAILS_GROUP:
				out = append(out, KeyVal(p.Group))
			case PARCEL_DETAILS_AREA:
				out = append(out, IntVal(p.Area))
			case PARCEL_DETAILS_ID:
				out = append(out, KeyVal(NullKey))
			default:
				out = append(out, IntVal(0))
			}
		}
		return ListVal(out)
	}
	m["llGetParcelFlags"] = func(s *Sim, _ []Value) Value { return IntVal(s.parcel().Flags) }
	m["llGetParcelMaxPrims"] = func(s *Sim, _ []Value) Value { return IntVal(s.parcel().MaxPrims) }
	m["llGetParcelPrimCount"] = func(s *Sim, _ []Value) Value {
		if s.World != nil {
			return IntVal(int32(len(s.World.Objects())))
		}
		return IntVal(0)
	}
	m["llGetParcelPrimOwners"] = func(s *Sim, _ []Value) Value {
		if s.World != nil {
			return ListVal(s.World.parcelPrimOwners())
		}
		return ListVal(nil)
	}
	m["llGetParcelMusicURL"] = func(s *Sim, _ []Value) Value { return StringVal(s.parcel().MusicURL) }
	m["llSetParcelMusicURL"] = func(s *Sim, args []Value) Value {
		url := sarg(args, 0)
		if s.World != nil {
			s.World.mutateParcel(func(p *Parcel) { p.MusicURL = url })
		}
		return Value{}
	}
	m["llSetParcelForSale"] = func(_ *Sim, _ []Value) Value { return IntVal(0) }
	m["llGetLandOwnerAt"] = func(s *Sim, _ []Value) Value { return KeyVal(s.parcel().Owner) }
	m["llOverMyLand"] = func(s *Sim, args []Value) Value {
		owner := s.ownerOf(sarg(args, 0))
		if owner != "" && owner == s.parcel().Owner {
			return IntVal(1)
		}
		return IntVal(0)
	}
	banAdd := func(field func(*Parcel) *[]string) func(*Sim, []Value) Value {
		return func(s *Sim, args []Value) Value {
			id := sarg(args, 0)
			if s.World != nil {
				s.World.mutateParcel(func(p *Parcel) {
					list := field(p)
					*list = append(listRemove(*list, id), id)
				})
			}
			return Value{}
		}
	}
	banDel := func(field func(*Parcel) *[]string) func(*Sim, []Value) Value {
		return func(s *Sim, args []Value) Value {
			id := sarg(args, 0)
			if s.World != nil {
				s.World.mutateParcel(func(p *Parcel) { list := field(p); *list = listRemove(*list, id) })
			}
			return Value{}
		}
	}
	banReset := func(field func(*Parcel) *[]string) func(*Sim, []Value) Value {
		return func(s *Sim, _ []Value) Value {
			if s.World != nil {
				s.World.mutateParcel(func(p *Parcel) { *field(p) = nil })
			}
			return Value{}
		}
	}
	banField := func(p *Parcel) *[]string { return &p.BanList }
	passField := func(p *Parcel) *[]string { return &p.PassList }
	m["llAddToLandBanList"] = banAdd(banField)
	m["llAddToLandPassList"] = banAdd(passField)
	m["llRemoveFromLandBanList"] = banDel(banField)
	m["llRemoveFromLandPassList"] = banDel(passField)
	m["llResetLandBanList"] = banReset(banField)
	m["llResetLandPassList"] = banReset(passField)

	m["llEjectFromLand"] = func(_ *Sim, _ []Value) Value { return Value{} }
	m["llManageEstateAccess"] = func(_ *Sim, _ []Value) Value { return IntVal(1) }
	m["llScriptDanger"] = func(_ *Sim, _ []Value) Value { return IntVal(0) } // scripts are safe here
	m["llSetRegionPos"] = func(s *Sim, args []Value) Value {
		p := varg(args, 0)
		if p[0] < 0 || p[0] > 256 || p[1] < 0 || p[1] > 256 {
			return IntVal(0) // outside region bounds
		}
		root := s.Object.Prims[0].Base()
		root.Lock()
		want := Vector{float32(p[0]), float32(p[1]), float32(p[2])}
		s.movePrim(root, want, 0)
		near := distanceSq(root.Pos, want) < 0.01 // not if the ground was in the way
		root.Unlock()
		return boolVal(near)
	}
}

// ownerOf resolves a key to its object owner / the avatar itself, "" if unknown.
func (s *Sim) ownerOf(id string) string {
	if s.World == nil {
		return ""
	}
	prim, agent := s.World.Resolve(id)
	switch {
	case agent != nil:
		return agent.UUID
	case prim != nil:
		return prim.Base().Owner
	}
	return ""
}

// groupOf resolves a key to its active group, "" if unknown.
func (s *Sim) groupOf(id string) string {
	if s.World == nil {
		return ""
	}
	prim, agent := s.World.Resolve(id)
	switch {
	case agent != nil:
		agent.Lock()
		g := agent.Group
		agent.Unlock()
		return g
	case prim != nil:
		pb := prim.Base()
		pb.Lock()
		g := pb.Group
		pb.Unlock()
		return g
	}
	return ""
}

// -- G16 Camera / controls / animation ---------------------------------------

func addAvatarUIBuiltins(m map[string]func(*Sim, []Value) Value) {
	noop := func(_ *Sim, _ []Value) Value { return Value{} }

	// Camera: no headless camera, so setters are no-ops and getters are defaults.
	for _, n := range []string{
		"llSetCameraParams", "llClearCameraParams", "llSetCameraAtOffset",
		"llSetCameraEyeOffset", "llSetLinkCamera", "llTakeCamera", "llReleaseCamera",
		"llForceMouselook", "llPointAt", "llStopPointAt", "llSetAgentRot",
	} {
		m[n] = noop
	}
	m["llGetCameraPos"] = func(_ *Sim, _ []Value) Value { return VectorVal(0, 0, 0) }
	m["llGetCameraRot"] = func(_ *Sim, _ []Value) Value { return RotationVal(0, 0, 0, 1) }
	m["llGetCameraAspect"] = func(_ *Sim, _ []Value) Value { return FloatVal(1.777778) }
	m["llGetCameraFOV"] = func(_ *Sim, _ []Value) Value { return FloatVal(1.047198) } // 60 degrees
	m["llWorldPosToHUD"] = func(_ *Sim, _ []Value) Value { return VectorVal(0, 0, 0) }

	// Controls: gated by PERMISSION_TAKE_CONTROLS; no input source feeds control
	// events in a headless sim, so these only validate and no-op.
	m["llTakeControls"] = noop
	m["llReleaseControls"] = func(s *Sim, _ []Value) Value {
		s.permGranted &^= permissionTakeControls // measured 2026-12-22, perm3.lsl
		return Value{}
	}

	// Animations apply to the avatar that granted PERMISSION_TRIGGER_ANIMATION.
	m["llStartAnimation"] = func(s *Sim, args []Value) Value {
		if a := s.animAgent(); a != nil {
			anim := sarg(args, 0)
			a.Lock()
			a.Anims = append(listRemove(a.Anims, anim), anim)
			a.Unlock()
		}
		return Value{}
	}
	m["llStopAnimation"] = func(s *Sim, args []Value) Value {
		if a := s.animAgent(); a != nil {
			anim := sarg(args, 0)
			a.Lock()
			a.Anims = listRemove(a.Anims, anim)
			a.Unlock()
		}
		return Value{}
	}
	m["llGetAnimationList"] = func(s *Sim, args []Value) Value {
		var out []Value
		if s.World != nil {
			if a := s.World.FindAgent(sarg(args, 0)); a != nil {
				a.Lock()
				for _, anim := range a.Anims {
					out = append(out, KeyVal(anim))
				}
				a.Unlock()
			}
		}
		return ListVal(out)
	}
	m["llGetAnimation"] = func(s *Sim, args []Value) Value {
		if s.World != nil && s.World.FindAgent(sarg(args, 0)) != nil {
			return StringVal("Standing")
		}
		return StringVal("")
	}
	m["llSetAnimationOverride"] = func(s *Sim, args []Value) Value {
		if a := s.animAgent(); a != nil {
			state, anim := sarg(args, 0), sarg(args, 1)
			a.Lock()
			if a.AnimOver == nil {
				a.AnimOver = map[string]string{}
			}
			a.AnimOver[state] = anim
			a.Unlock()
		}
		return Value{}
	}
	m["llResetAnimationOverride"] = func(s *Sim, args []Value) Value {
		if a := s.animAgent(); a != nil {
			a.Lock()
			delete(a.AnimOver, sarg(args, 0))
			a.Unlock()
		}
		return Value{}
	}
	m["llGetAnimationOverride"] = func(s *Sim, args []Value) Value {
		if a := s.animAgent(); a != nil {
			a.Lock()
			v := a.AnimOver[sarg(args, 0)]
			a.Unlock()
			return StringVal(v)
		}
		return StringVal("")
	}
	m["llStartObjectAnimation"] = func(s *Sim, args []Value) Value {
		anim := sarg(args, 0)
		s.needAsset(anim)
		s.Prim.Lock()
		s.Prim.ObjectAnims = append(listRemove(s.Prim.ObjectAnims, anim), anim)
		s.Prim.Unlock()
		return Value{}
	}
	m["llStopObjectAnimation"] = func(s *Sim, args []Value) Value {
		anim := sarg(args, 0)
		s.Prim.Lock()
		s.Prim.ObjectAnims = listRemove(s.Prim.ObjectAnims, anim)
		s.Prim.Unlock()
		return Value{}
	}
	m["llGetObjectAnimationNames"] = func(s *Sim, _ []Value) Value {
		s.Prim.Lock()
		anims := append([]string(nil), s.Prim.ObjectAnims...)
		s.Prim.Unlock()
		out := make([]Value, len(anims))
		for i, a := range anims {
			out[i] = StringVal(a)
		}
		return ListVal(out)
	}
	m["llGetVisualParams"] = func(_ *Sim, args []Value) Value {
		params := larg(args, 1)
		out := make([]Value, len(params))
		for i := range params {
			out[i] = FloatVal(0)
		}
		return ListVal(out)
	}
}

// animAgent returns the avatar PERMISSION_TRIGGER_ANIMATION was granted for, or
// nil if it was not granted or the agent is not present.
func (s *Sim) animAgent() *Agent {
	if s.permGranted&permissionTriggerAnim == 0 || s.World == nil {
		return nil
	}
	return s.World.FindAgent(s.permAgent)
}

// -- G17 Economy / social / teleport / map -----------------------------------

func addEconomyBuiltins(m map[string]func(*Sim, []Value) Value) {
	m["llGiveMoney"] = func(_ *Sim, _ []Value) Value { return IntVal(0) } // no economy (deprecated)
	m["llTransferLindenDollars"] = func(s *Sim, _ []Value) Value {
		id := NewUUID()
		// No economy: report failure through the transaction_result event.
		s.EnqueueEvent("transaction_result", KeyVal(id), IntVal(0), StringVal(""))
		return KeyVal(id)
	}
	m["llSetPayPrice"] = func(_ *Sim, _ []Value) Value { return Value{} }
	m["llTransferOwnership"] = func(_ *Sim, _ []Value) Value { return IntVal(1) }
	m["llIsFriend"] = func(_ *Sim, _ []Value) Value { return IntVal(0) } // no friend model
	m["llSameGroup"] = func(s *Sim, args []Value) Value {
		s.Prim.Lock()
		mine := s.Prim.Group
		s.Prim.Unlock()
		if s.groupOf(sarg(args, 0)) == mine {
			return IntVal(1)
		}
		return IntVal(0)
	}
	teleport := func(s *Sim, args []Value, posIdx int) Value {
		if s.permGranted&permissionTeleport != 0 && s.World != nil {
			if a := s.World.FindAgent(sarg(args, 0)); a != nil {
				p := varg(args, posIdx)
				a.Lock()
				a.Pos = Vector{float32(p[0]), float32(p[1]), float32(p[2])}
				a.Unlock()
			}
		}
		return Value{}
	}
	m["llTeleportAgent"] = func(s *Sim, args []Value) Value { return teleport(s, args, 2) }
	m["llTeleportAgentGlobalCoords"] = func(s *Sim, args []Value) Value { return teleport(s, args, 3) }
	m["llTeleportAgentHome"] = func(_ *Sim, _ []Value) Value { return Value{} }
	m["llMapDestination"] = func(_ *Sim, _ []Value) Value { return Value{} }
	m["llMapBeacon"] = func(_ *Sim, _ []Value) Value { return Value{} }
	m["llOpenFloater"] = func(_ *Sim, _ []Value) Value { return IntVal(0) }
}
