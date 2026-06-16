package simulator

// Phase 3 G13: the sensor sweep.  llSensor performs one immediate sweep;
// llSensorRepeat registers a repeating sweep on the World clock (see
// scheduler.go).  A sweep gathers matching agents/objects within range, builds
// the detection context (reusing Category G), and delivers sensor(num) or
// no_sensor.

// maxSensed is SL's cap on the number of entities a single sensor reports.
const maxSensed = 16

// sensorRequest holds the parameters of an llSensor / llSensorRepeat sweep.
type sensorRequest struct {
	name string  // required entity name, or "" for any
	id   string  // required entity key, or "" / NullKey for any
	typ  int32   // AGENT|ACTIVE|PASSIVE|SCRIPTED bitmask
	rng  float64 // detection radius in metres
	arc  float64 // half-angle; not enforced (headless has no facing)
	rate float64 // repeat period in seconds (0 = one-shot)
}

// startSensor performs a one-shot sweep (llSensor): it runs immediately and
// queues the resulting sensor / no_sensor event.
func (s *Sim) startSensor(req *sensorRequest) {
	s.fireSensor(req)
}

// startSensorRepeat registers a repeating sweep (llSensorRepeat); the first
// sweep fires one period from now on the World clock.
func (s *Sim) startSensorRepeat(req *sensorRequest) {
	s.schedMu.Lock()
	s.sensorReq = req
	if s.World != nil && req.rate > 0 {
		s.sensorNext = s.World.Now() + req.rate
	}
	s.schedMu.Unlock()
}

// removeSensor cancels any repeating sweep (llSensorRemove).
func (s *Sim) removeSensor() {
	s.schedMu.Lock()
	s.sensorReq = nil
	s.sensorNext = 0
	s.schedMu.Unlock()
}

// fireSensor runs req's sweep and delivers sensor(num) with the detection
// context, or no_sensor when nothing matches.
func (s *Sim) fireSensor(req *sensorRequest) {
	recs := s.sweep(req)
	if len(recs) == 0 {
		s.EnqueueEvent("no_sensor")
		return
	}
	s.EnqueueEventDetected("sensor", recs, IntVal(int32(len(recs))))
}

// sweep collects the detection records matching req within range of this prim.
func (s *Sim) sweep(req *sensorRequest) []DetectedRecord {
	if s.World == nil {
		return nil
	}
	origin := s.Prim.WorldPos()
	rngSq := float32(req.rng * req.rng)
	var recs []DetectedRecord

	if req.typ&DetectAgent != 0 {
		for _, a := range s.World.Agents() {
			a.Lock()
			rec := DetectedRecord{
				Key: a.UUID, Name: a.Name, Owner: a.UUID, Group: a.Group,
				Type: DetectAgent, Pos: a.Pos, Vel: a.Velocity, Rot: a.Rot, Rezzer: NullKey,
			}
			pos := a.Pos
			a.Unlock()
			if !sensorMatch(req, rec.Name, rec.Key) || distanceSq(origin, pos) > rngSq {
				continue
			}
			recs = append(recs, rec)
			if len(recs) >= maxSensed {
				return recs
			}
		}
	}

	if req.typ&(DetectActive|DetectPassive|DetectScripted) != 0 {
		for _, obj := range s.World.Objects() {
			if obj == s.Object || len(obj.Prims) == 0 {
				continue
			}
			rb := obj.Prims[0].Base()
			rb.Lock()
			name, owner, group, pos, rot := rb.Name, rb.Owner, rb.Group, rb.Pos, rb.Rot
			physics := rb.StatusFlags&0x1 != 0
			rb.Unlock()
			otype := objectDetectType(obj, physics)
			if req.typ&otype == 0 || !sensorMatch(req, name, rb.UUID) || distanceSq(origin, pos) > rngSq {
				continue
			}
			recs = append(recs, DetectedRecord{
				Key: rb.UUID, Name: name, Owner: owner, Group: group,
				Type: otype, Pos: pos, Rot: rot, Rezzer: NullKey,
			})
			if len(recs) >= maxSensed {
				return recs
			}
		}
	}
	return recs
}

// sensorMatch applies the name and key filters of a sweep.
func sensorMatch(req *sensorRequest, name, key string) bool {
	if req.name != "" && req.name != name {
		return false
	}
	if req.id != "" && req.id != NullKey && req.id != key {
		return false
	}
	return true
}

// objectDetectType classifies an object for sensor type matching: SCRIPTED if it
// carries a script, ACTIVE if physical, otherwise PASSIVE.  A scripted physical
// object reports both SCRIPTED and ACTIVE.
func objectDetectType(obj *Object, physics bool) int32 {
	var t int32
	if objectHasScript(obj) {
		t |= DetectScripted
	}
	if physics {
		t |= DetectActive
	}
	if t == 0 {
		t = DetectPassive
	}
	return t
}
