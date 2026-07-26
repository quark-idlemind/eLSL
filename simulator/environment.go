package simulator

import "strconv"

// Phase 4 G14: environment / terrain / sky.  The headless region is flat and
// has a fixed day cycle; most readers return configured constants, and the
// time-of-day derives from the World clock.  Setters are accepted no-ops.

// Environment holds the world's sky/terrain constants.
type Environment struct {
	SunDir       Vector // llGetSunDirection
	SunRot       Rotation
	MoonDir      Vector // llGetMoonDirection
	MoonRot      Rotation
	DayLength    int32   // seconds in a day cycle (llGetDayLength)
	DayOffset    int32   // llGetDayOffset
	WaterHeight  float64 // llWater
	GroundHeight float64 // llGround
}

var defaultEnvironment = Environment{
	SunDir:       Vector{0, 0, 1},
	SunRot:       Rotation{0, 0, 0, 1},
	MoonDir:      Vector{0, 0, -1},
	MoonRot:      Rotation{0, 0, 0, 1},
	DayLength:    14400, // SL's default 4-hour day
	DayOffset:    0,
	WaterHeight:  20.0,
	GroundHeight: 21.0,
}

// Environment returns the world's sky/terrain settings.
func (w *World) Environment() Environment {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.env
}

// SetEnvironment replaces the world's sky/terrain settings.
func (w *World) SetEnvironment(e Environment) {
	w.mu.Lock()
	w.env = e
	w.mu.Unlock()
}

// env returns the script's environment, defaulting when there is no World.
func (s *Sim) env() Environment {
	if s.World != nil {
		return s.World.Environment()
	}
	return defaultEnvironment
}

// timeOfDay returns the seconds elapsed in the current day cycle.
func (s *Sim) timeOfDay() float64 {
	e := s.env()
	if e.DayLength <= 0 {
		return 0
	}
	t := float64(e.DayOffset)
	if s.World != nil {
		t += s.World.Now()
	}
	return mod(t, float64(e.DayLength))
}

// mod is a positive floating-point modulo.
func mod(a, b float64) float64 {
	if b == 0 {
		return 0
	}
	r := a - float64(int64(a/b))*b
	if r < 0 {
		r += b
	}
	return r
}

// getEnv answers llGetEnv(name) with plausible region constants.
func (s *Sim) getEnv(name string) string {
	switch name {
	case "sim_channel":
		return "Second Life Server"
	case "sim_version":
		return "2024.0.0"
	case "region_product_name":
		return "Estate / Full Region"
	case "region_product_sku":
		return "1015"
	case "region_max_prims":
		return "15000"
	case "region_object_bonus":
		return "1.000000"
	case "agent_limit":
		return "40"
	case "dynamic_pathfinding":
		return "disabled"
	case "estate_id":
		return "1"
	case "estate_name":
		return "elslsim"
	case "frame_number":
		return strconv.Itoa(int(s.Elapsed() * 45))
	case "region_cpu_ratio":
		return "1"
	case "region_idle":
		return "0"
	case "region_start_time":
		return "0"
	case "whisper_range", "say_range", "shout_range":
		return map[string]string{"whisper_range": "10", "say_range": "20", "shout_range": "100"}[name]
	}
	return ""
}
