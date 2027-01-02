package typecheck

type relation struct {
	known map[typePair]bool
	trail []typePair
}

type typePair struct {
	from, to   any
	assignable bool
}

func (r *relation) assume(p typePair, compare func() bool) bool {
	if result, ok := r.known[p]; ok {
		return result
	}
	if r.known == nil {
		r.known = map[typePair]bool{}
	}
	mark := len(r.trail)
	r.known[p] = true
	r.trail = append(r.trail, p)
	if compare() {
		return true
	}
	for _, q := range r.trail[mark:] {
		delete(r.known, q)
	}
	r.trail = r.trail[:mark]
	r.known[p] = false
	return false
}

func Same(a, b *Type) bool { return new(relation).same(a, b) }

func assignable(from, to *Type) bool { return new(relation).assignable(from, to) }
