package script

import "fmt"

// CheckDeprecated warns about a call to a builtin Linden Lab has deprecated.
//
// These still COMPILE in Second Life, so this is a warning and not an error --
// but several of them do nothing except complain at runtime, and elslc used to
// accept them in silence.  That silence shipped a real bug to in-world testing
// once (llRemoteLoadScript in the Backdrop Script Sender), which is what this
// exists to prevent.
//
// The list is not ours: it comes from the definitions file
// (`deprecated: true`), so it tracks upstream instead of drifting.  14 builtins
// carry the flag today, llRemoteLoadScript among them.
//
// Runs LATE, next to CheckStates, for the same reason: a call that dead-code
// elimination removed is not in the emitted script, so warning about it would
// be noise.  One warning per call site.
func (s *Script) CheckDeprecated() {
	defer s.TraceIn()()
	if s == nil || s.lexer == nil || (len(s.lexer.deprecated) == 0 && len(s.lexer.deprecatedBy) == 0) {
		return
	}
	seen := map[string]bool{}
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		c, ok := n.(*Call)
		if !ok {
			return true
		}
		// Two sources, two messages.  A builtin is deprecated by Linden Lab and
		// the caveat about runtime-only failure applies; a name marked by
		// $deprecated is the script author's own, so repeating LL's caveat
		// there would be wrong.
		byUser := s.lexer.deprecatedBy[c.Name]
		if !byUser && !s.lexer.deprecated[c.Name] {
			return true
		}
		where := fmt.Sprintf("%s:%d", c.yy.file, c.yy.line)
		key := c.Name + "@" + where
		if seen[key] {
			return true
		}
		seen[key] = true
		if byUser {
			s.lexer.Warnf(W9202, "%s is deprecated (%s): marked by a $deprecated declaration in this script", c.Name, where)
		} else {
			s.lexer.Warnf(W9203, "%s is deprecated (%s): Second Life still compiles it, but several deprecated builtins only report an error at runtime", c.Name, where)
		}
		return true
	})
}
