package script

// AddLLOwnerSayPrefix prepends prefix to ever llOwnerSay call.
// This is used by automated systems that need to be able to
// identify which statements in chat.txt come from which script.
func (s *Script) AddLLOwnerSayPrefix(prefix string) {
	defer s.bailOnFailure()
	s.Walk(SelfFirst, nil, func(n Node, chain []Node, m int) bool {
		switch t := n.(type) {
		case *Call:
			if t.Name != "llOwnerSay" {
				return false
			}
			if len(t.Parameters) != 1 {
				return false
			}
			Replace(t.Parameters[0], &Binop{
				yy:    t.yy,
				Op:    '+',
				Left:  &StringConstant{yy: t.yy, Val: prefix},
				Right: t.Parameters[0],
			})
			return false
		default:
			return true
		}
	})
}
