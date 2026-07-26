package simulator

import (
	"sort"
	"strconv"
	"strings"
)

// Phase 6 G22: the Experience system.  The World hosts one shared experience
// (key + name) with a key-value store and a set of agents that have accepted
// it.  The KV functions are asynchronous: each returns a query key now and
// delivers its result through the dataserver pattern, with the SL convention
// that the data is "1"-prefixed on success or "0\n<XP_ERROR>" on failure.  Not
// in-world validated -- the automate object is not in an experience.

const defaultExperienceKey = "5e5e5e5e-0000-0000-0000-000000000001"

// XP error codes used in dataserver failure payloads (from the SL definitions).
const (
	xpErrNone      = 0
	xpErrStorage   = 13 // XP_ERROR_STORAGE_EXCEPTION (key already exists)
	xpErrKeyNotFnd = 14 // XP_ERROR_KEY_NOT_FOUND
	xpErrRetry     = 15 // XP_ERROR_RETRY_UPDATE (checked update mismatch)
)

func kvFail(code int) string { return "0\n" + strconv.Itoa(code) }

// kvCreate stores k=v if absent.  "1" on success, storage error if it exists.
func (w *World) kvCreate(k, v string) string {
	w.expMu.Lock()
	defer w.expMu.Unlock()
	if _, ok := w.expKV[k]; ok {
		return kvFail(xpErrStorage)
	}
	w.expKV[k] = v
	return "1"
}

// kvRead returns "1\n<value>" or a key-not-found failure.
func (w *World) kvRead(k string) string {
	w.expMu.Lock()
	defer w.expMu.Unlock()
	if v, ok := w.expKV[k]; ok {
		return "1\n" + v
	}
	return kvFail(xpErrKeyNotFnd)
}

// kvUpdate sets k=v.  When checked, it only updates an existing key whose value
// equals orig (else a retry failure); unchecked, it updates or creates.
func (w *World) kvUpdate(k, v string, checked bool, orig string) string {
	w.expMu.Lock()
	defer w.expMu.Unlock()
	if checked {
		if cur, ok := w.expKV[k]; !ok || cur != orig {
			return kvFail(xpErrRetry)
		}
	}
	w.expKV[k] = v
	return "1"
}

// kvDelete removes k.  "1" on success, key-not-found failure otherwise.
func (w *World) kvDelete(k string) string {
	w.expMu.Lock()
	defer w.expMu.Unlock()
	if _, ok := w.expKV[k]; !ok {
		return kvFail(xpErrKeyNotFnd)
	}
	delete(w.expKV, k)
	return "1"
}

// kvCount returns "1\n<n>".
func (w *World) kvCount() string {
	w.expMu.Lock()
	defer w.expMu.Unlock()
	return "1\n" + strconv.Itoa(len(w.expKV))
}

// kvDataSize returns "1\n<bytes>" over all keys and values.
func (w *World) kvDataSize() string {
	w.expMu.Lock()
	defer w.expMu.Unlock()
	n := 0
	for k, v := range w.expKV {
		n += len(k) + len(v)
	}
	return "1\n" + strconv.Itoa(n)
}

// kvKeys returns "1\n<key>\n<key>..." for the count keys starting at first (keys
// sorted for determinism), or a key-not-found failure if the range is empty.
func (w *World) kvKeys(first, count int) string {
	w.expMu.Lock()
	keys := make([]string, 0, len(w.expKV))
	for k := range w.expKV {
		keys = append(keys, k)
	}
	w.expMu.Unlock()
	sort.Strings(keys)
	if first < 0 || first >= len(keys) {
		return kvFail(xpErrKeyNotFnd)
	}
	end := first + count
	if count < 0 || end > len(keys) {
		end = len(keys)
	}
	return "1\n" + strings.Join(keys[first:end], "\n")
}

// acceptExperience records that agent has accepted the experience.
func (w *World) acceptExperience(agent string) {
	w.expMu.Lock()
	w.expAgents[agent] = true
	w.expMu.Unlock()
}

// clearExperience revokes an agent's acceptance.
func (w *World) clearExperience(agent string) {
	w.expMu.Lock()
	delete(w.expAgents, agent)
	w.expMu.Unlock()
}

// agentInExperience reports whether agent has accepted the experience.
func (w *World) agentInExperience(agent string) bool {
	w.expMu.Lock()
	defer w.expMu.Unlock()
	return w.expAgents[agent]
}

// experienceErrorMessage maps an XP_ERROR_* code to a human-readable string.
func experienceErrorMessage(code int32) string {
	switch code {
	case 0:
		return "no error"
	case 1:
		return "exceeded throttle"
	case 2:
		return "experiences are disabled"
	case 3:
		return "invalid parameters"
	case 4:
		return "operation was not permitted"
	case 5:
		return "script not associated with an experience"
	case 6:
		return "not found"
	case 7:
		return "invalid experience"
	case 8:
		return "experience is disabled"
	case 9:
		return "experience is suspended"
	case 13:
		return "experience data storage failed"
	case 14:
		return "key doesn't exist"
	case 15:
		return "retry update"
	default:
		return "unknown error id"
	}
}

// addExperienceBuiltins registers the G22 experience functions.
func addExperienceBuiltins(m map[string]func(*Sim, []Value) Value) {
	kv := func(fn func(*Sim, []Value) string) func(*Sim, []Value) Value {
		return func(s *Sim, args []Value) Value {
			if s.World == nil {
				return s.dataserverRequest(kvFail(xpErrNone))
			}
			return s.dataserverRequest(fn(s, args))
		}
	}
	m["llCreateKeyValue"] = kv(func(s *Sim, a []Value) string { return s.World.kvCreate(sarg(a, 0), sarg(a, 1)) })
	m["llReadKeyValue"] = kv(func(s *Sim, a []Value) string { return s.World.kvRead(sarg(a, 0)) })
	m["llUpdateKeyValue"] = kv(func(s *Sim, a []Value) string {
		return s.World.kvUpdate(sarg(a, 0), sarg(a, 1), iarg(a, 2) != 0, sarg(a, 3))
	})
	m["llDeleteKeyValue"] = kv(func(s *Sim, a []Value) string { return s.World.kvDelete(sarg(a, 0)) })
	m["llKeyCountKeyValue"] = kv(func(s *Sim, _ []Value) string { return s.World.kvCount() })
	m["llDataSizeKeyValue"] = kv(func(s *Sim, _ []Value) string { return s.World.kvDataSize() })
	m["llKeysKeyValue"] = kv(func(s *Sim, a []Value) string { return s.World.kvKeys(int(iarg(a, 0)), int(iarg(a, 1))) })

	// Experience permissions: headless auto-grant, mirroring Category D.
	m["llRequestExperiencePermissions"] = func(s *Sim, args []Value) Value {
		agent := sarg(args, 0)
		if s.World != nil {
			s.World.acceptExperience(agent)
		}
		s.EnqueueEvent("experience_permissions", KeyVal(agent))
		return Value{}
	}
	m["llAgentInExperience"] = func(s *Sim, args []Value) Value {
		if s.World != nil && s.World.agentInExperience(sarg(args, 0)) {
			return IntVal(1)
		}
		return IntVal(0)
	}
	m["llClearExperiencePermissions"] = func(s *Sim, args []Value) Value {
		if s.World != nil {
			s.World.clearExperience(sarg(args, 0))
		}
		return Value{}
	}
	m["llClearExperience"] = func(_ *Sim, _ []Value) Value { return Value{} }

	m["llGetExperienceDetails"] = func(s *Sim, _ []Value) Value {
		key, name := defaultExperienceKey, "elslsim Experience"
		if s.World != nil {
			s.World.expMu.Lock()
			key, name = s.World.expKey, s.World.expName
			s.World.expMu.Unlock()
		}
		// [name, owner_id, group_id, experience_id, state, state_message, public_id]
		return ListVal([]Value{
			StringVal(name), KeyVal(NullKey), KeyVal(NullKey), KeyVal(key),
			IntVal(1), StringVal(""), KeyVal(key),
		})
	}
	m["llGetExperienceErrorMessage"] = func(_ *Sim, args []Value) Value {
		return StringVal(experienceErrorMessage(iarg(args, 0)))
	}
	m["llGetExperienceList"] = func(s *Sim, args []Value) Value {
		if s.World != nil && s.World.agentInExperience(sarg(args, 0)) {
			s.World.expMu.Lock()
			key := s.World.expKey
			s.World.expMu.Unlock()
			return ListVal([]Value{KeyVal(key)})
		}
		return ListVal(nil)
	}
	m["llSetExperienceKey"] = func(s *Sim, args []Value) Value {
		if s.World != nil {
			s.World.expMu.Lock()
			s.World.expKey = sarg(args, 0)
			s.World.expMu.Unlock()
		}
		return IntVal(xpErrNone)
	}
}
