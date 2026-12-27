package std

import (
	"container/heap"
	"math"

	"github.com/hilthontt/luascript/v3/internal/native"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

func RegisterStdPreload(v *vm.VM) {
	native.Preload(v, "std", newStdModule)
}

func newStdModule() *vm.Table {
	methods := native.NewMethods("std:")
	add := func(name string, build func() native.Methods) {
		methods.Add(name, func(*vm.VM, []vm.Value) []vm.Value { return object(build()) })
	}

	add("new_stack", func() native.Methods {
		return newSequence("stack:", map[string]pushFn{"push": (*Deque).PushBack},
			map[string]popFn{"pop": (*Deque).PopBack, "peek": (*Deque).Back})
	})
	add("new_queue", func() native.Methods {
		return newSequence("queue:", map[string]pushFn{"push": (*Deque).PushBack},
			map[string]popFn{"pop": (*Deque).PopFront, "peek": (*Deque).Front})
	})
	bothEnds := func(prefix string) native.Methods {
		return newSequence(prefix,
			map[string]pushFn{"push_front": (*Deque).PushFront, "push_back": (*Deque).PushBack},
			map[string]popFn{
				"pop_front": (*Deque).PopFront, "pop_back": (*Deque).PopBack,
				"front": (*Deque).Front, "back": (*Deque).Back,
			})
	}
	add("new_deque", func() native.Methods { return bothEnds("deque:") })
	add("new_list", func() native.Methods { return bothEnds("list:") })
	add("new_set", newSet)
	add("new_hashmap", newHashMap)
	add("new_trie", newTrie)

	methods.Add("new_heap", func(v *vm.VM, args []vm.Value) []vm.Value {
		if len(args) == 0 {
			args = []vm.Value{nil}
		}
		cmp := native.FuncArg("std.new_heap", 1, args)
		return object(newHeap(func(a, b vm.Value) bool {
			r := v.CallValue(cmp, []vm.Value{a, b}, 1)
			return len(r) > 0 && vm.IsTruthy(r[0])
		}))
	})
	methods.Add("new_btree", func(_ *vm.VM, args []vm.Value) []vm.Value {
		maxKeys := vm.OptInt("std.new_btree", 1, args, 3)
		if maxKeys < 3 {
			panic(vm.Errorf("bad argument #1 to 'std.new_btree' (max_keys must be >= 3)"))
		}
		if maxKeys > 1<<16 {
			panic(vm.Errorf("bad argument #1 to 'std.new_btree' (max_keys must be <= %d)", 1<<16))
		}
		return object(newBTree(int(maxKeys)))
	})
	return methods.Module("0.1.0").Table
}

func object(methods native.Methods) []vm.Value {
	o, _ := methods.Object()
	return []vm.Value{o.Table}
}

// addSize adds the size and empty methods every collection shares.
func addSize(methods native.Methods, size func() int) {
	methods.Add("size", func(*vm.VM, []vm.Value) []vm.Value { return []vm.Value{int64(size())} })
	methods.Add("empty", func(*vm.VM, []vm.Value) []vm.Value { return []vm.Value{size() == 0} })
}

type (
	pushFn = func(*Deque, vm.Value)
	popFn  = func(*Deque) vm.Value
)

// newSequence exposes the ends of a deque under a collection's own names.
func newSequence(prefix string, pushes map[string]pushFn, pops map[string]popFn) native.Methods {
	d := &Deque{}
	methods := native.NewMethods(prefix)
	for name, push := range pushes {
		methods.Add(name, func(_ *vm.VM, args []vm.Value) []vm.Value {
			push(d, vm.AnyArg(prefix+name, 2, args))
			return nil
		})
	}
	for name, pop := range pops {
		methods.Add(name, func(*vm.VM, []vm.Value) []vm.Value { return []vm.Value{pop(d)} })
	}
	addSize(methods, d.Size)
	methods.Add("clear", func(*vm.VM, []vm.Value) []vm.Value {
		*d = Deque{}
		return nil
	})
	if prefix == "list:" {
		methods.Add("to_array", func(*vm.VM, []vm.Value) []vm.Value { return []vm.Value{native.Array(d.Values())} })
	}
	return methods
}

func newSet() native.Methods {
	set := map[vm.Value]struct{}{}
	methods := native.NewMethods("set:")
	has := func(v vm.Value) bool { _, ok := set[native.MapKey(v)]; return ok }

	methods.Add("add", func(_ *vm.VM, args []vm.Value) []vm.Value {
		v := vm.AnyArg("set:add", 2, args)
		if has(v) {
			return []vm.Value{false}
		}
		set[native.MapKey(v)] = struct{}{}
		return []vm.Value{true}
	})
	methods.Add("remove", func(_ *vm.VM, args []vm.Value) []vm.Value {
		v := vm.AnyArg("set:remove", 2, args)
		present := has(v)
		delete(set, native.MapKey(v))
		return []vm.Value{present}
	})
	methods.Add("contains", func(_ *vm.VM, args []vm.Value) []vm.Value {
		return []vm.Value{has(vm.AnyArg("set:contains", 2, args))}
	})
	methods.Add("values", func(*vm.VM, []vm.Value) []vm.Value {
		out := vm.NewTable(len(set), 0)
		i := int64(0)
		for v := range set {
			i++
			out.Set(i, v)
		}
		return []vm.Value{out}
	})
	methods.Add("clear", func(*vm.VM, []vm.Value) []vm.Value {
		clear(set)
		return nil
	})
	addSize(methods, func() int { return len(set) })
	return methods
}

func newHashMap() native.Methods {
	m := map[vm.Value]vm.Value{}
	methods := native.NewMethods("hashmap:")
	methods.Add("put", func(_ *vm.VM, args []vm.Value) []vm.Value {
		m[native.MapKey(vm.AnyArg("hashmap:put", 2, args))] = vm.AnyArg("hashmap:put", 3, args)
		return nil
	})
	methods.Add("get", func(_ *vm.VM, args []vm.Value) []vm.Value {
		return []vm.Value{m[native.MapKey(vm.AnyArg("hashmap:get", 2, args))]}
	})
	methods.Add("contains", func(_ *vm.VM, args []vm.Value) []vm.Value {
		_, ok := m[native.MapKey(vm.AnyArg("hashmap:contains", 2, args))]
		return []vm.Value{ok}
	})
	methods.Add("size", func(*vm.VM, []vm.Value) []vm.Value { return []vm.Value{int64(len(m))} })
	return methods
}

type valueHeap struct {
	items []vm.Value
	less  func(a, b vm.Value) bool
}

func (h *valueHeap) Len() int           { return len(h.items) }
func (h *valueHeap) Less(i, j int) bool { return h.less(h.items[i], h.items[j]) }
func (h *valueHeap) Swap(i, j int)      { h.items[i], h.items[j] = h.items[j], h.items[i] }
func (h *valueHeap) Push(v any)         { h.items = append(h.items, v) }
func (h *valueHeap) Pop() any {
	last := len(h.items) - 1
	v := h.items[last]
	h.items[last] = nil
	h.items = h.items[:last]
	return v
}

func newHeap(less func(a, b vm.Value) bool) native.Methods {
	h := &valueHeap{less: less}
	methods := native.NewMethods("heap:")
	methods.Add("push", func(_ *vm.VM, args []vm.Value) []vm.Value {
		heap.Push(h, vm.AnyArg("heap:push", 2, args))
		return nil
	})
	methods.Add("pop", func(*vm.VM, []vm.Value) []vm.Value {
		if h.Len() == 0 {
			return []vm.Value{nil}
		}
		return []vm.Value{heap.Pop(h)}
	})
	methods.Add("top", func(*vm.VM, []vm.Value) []vm.Value {
		if h.Len() == 0 {
			return []vm.Value{nil}
		}
		return []vm.Value{h.items[0]}
	})
	addSize(methods, h.Len)
	return methods
}

func newTrie() native.Methods {
	n := NewNode()
	methods := native.NewMethods("trie:")
	forEach := func(name string, fn func(string)) {
		methods.Add(name, func(_ *vm.VM, args []vm.Value) []vm.Value {
			for i := 2; i <= len(args); i++ {
				fn(vm.StringArg("trie:"+name, i, args))
			}
			return nil
		})
	}
	forEach("insert", n.insert)
	forEach("remove", n.remove)
	methods.Add("find", func(_ *vm.VM, args []vm.Value) []vm.Value {
		return []vm.Value{n.Find(vm.StringArg("trie:find", 2, args))}
	})
	methods.Add("compact", func(*vm.VM, []vm.Value) []vm.Value {
		n.Compact()
		return nil
	})
	methods.Add("size", func(*vm.VM, []vm.Value) []vm.Value { return []vm.Value{int64(n.Size())} })
	methods.Add("capacity", func(*vm.VM, []vm.Value) []vm.Value { return []vm.Value{int64(n.Capacity())} })
	return methods
}

func newBTree(maxKeys int) native.Methods {
	tree := &BTree{maxKeys: maxKeys}
	count := 0
	methods := native.NewMethods("btree:")

	key := func(name string, idx int, args []vm.Value) vm.Value {
		v := vm.AnyArg(name, idx, args)
		switch k := v.(type) {
		case int64, string:
			return v
		case float64:
			if !math.IsNaN(k) {
				return native.MapKey(k)
			}
			panic(vm.Errorf("bad argument #%d to '%s' (key is NaN)", idx, name))
		}
		panic(vm.Errorf("bad argument #%d to '%s' (number or string expected, got %s)", idx, name, vm.TypeName(v)))
	}
	// kind is the key type the first insert settled on, even once emptied.
	kind := ""
	keyKind := func(k vm.Value) string {
		if _, ok := k.(string); ok {
			return "string"
		}
		return "number"
	}

	methods.Add("insert", func(_ *vm.VM, args []vm.Value) []vm.Value {
		for i := 2; i <= len(args); i++ {
			k := key("btree:insert", i, args)
			if kind == "" {
				kind = keyKind(k)
			}
			if got := keyKind(k); got != kind {
				panic(vm.Errorf("bad argument #%d to 'btree:insert' (btree holds %s keys, got %s)", i, kind, got))
			}
			tree.Insert(k)
			count++
		}
		return nil
	})
	has := func(k vm.Value) bool { return keyKind(k) == kind && tree.Search(k) }
	methods.Add("search", func(_ *vm.VM, args []vm.Value) []vm.Value {
		return []vm.Value{has(key("btree:search", 2, args))}
	})
	methods.Add("remove", func(_ *vm.VM, args []vm.Value) []vm.Value {
		k := key("btree:remove", 2, args)
		if !has(k) {
			return []vm.Value{false}
		}
		tree.Delete(k)
		count--
		return []vm.Value{true}
	})
	end := func(name string, get func(*BTreeNode) vm.Value) {
		methods.Add(name, func(*vm.VM, []vm.Value) []vm.Value {
			if tree.root == nil {
				return []vm.Value{nil}
			}
			return []vm.Value{get(tree.root)}
		})
	}
	end("min", (*BTreeNode).Min)
	end("max", (*BTreeNode).Max)
	addSize(methods, func() int { return count })
	return methods
}
