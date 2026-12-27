package std

import "unicode/utf8"

type Node struct {
	children map[rune]*Node
	isLeaf   bool
}

func NewNode() *Node {
	return &Node{children: make(map[rune]*Node)}
}

// eachRune calls fn for every character of s until it returns false. A byte
// that is not valid UTF-8 counts as a character of its own (a negative one):
// decoding them all to U+FFFD made distinct keys collide.
func eachRune(s string, fn func(rune) bool) bool {
	for i := 0; i < len(s); {
		r, width := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && width == 1 {
			r = -1 - rune(s[i])
		}
		if !fn(r) {
			return false
		}
		i += width
	}
	return true
}

func (n *Node) insert(s string) {
	eachRune(s, func(r rune) bool {
		next, ok := n.children[r]
		if !ok {
			next = NewNode()
			n.children[r] = next
		}
		n = next
		return true
	})
	n.isLeaf = true
}

func (n *Node) Insert(s ...string) {
	for _, ss := range s {
		n.insert(ss)
	}
}

// lookup returns the node s leads to, or nil.
func (n *Node) lookup(s string) *Node {
	if !eachRune(s, func(r rune) bool { n = n.children[r]; return n != nil }) {
		return nil
	}
	return n
}

func (n *Node) Find(s string) bool {
	end := n.lookup(s)
	return end != nil && end.isLeaf
}

func (n *Node) remove(s string) {
	if end := n.lookup(s); end != nil {
		end.isLeaf = false
	}
}

func (n *Node) Remove(s ...string) {
	for _, ss := range s {
		n.remove(ss)
	}
}

type link struct {
	parent *Node
	char   rune
	node   *Node
}

// links lists every node after its parent. The trie is as deep as its longest
// key, so walking it recursively could overflow the stack.
func (n *Node) links() []link {
	all := []link{{node: n}}
	for i := 0; i < len(all); i++ {
		for r, child := range all[i].node.children {
			all = append(all, link{all[i].node, r, child})
		}
	}
	return all
}

func (n *Node) Capacity() int { return len(n.links()) }

func (n *Node) Size() int {
	size := 0
	for _, l := range n.links() {
		if l.node.isLeaf {
			size++
		}
	}
	return size
}

// Compact drops the branches that no longer lead to a key.
func (n *Node) Compact() {
	all := n.links()
	for i := len(all) - 1; i > 0; i-- {
		if l := all[i]; !l.node.isLeaf && len(l.node.children) == 0 {
			delete(l.parent.children, l.char)
		}
	}
}
