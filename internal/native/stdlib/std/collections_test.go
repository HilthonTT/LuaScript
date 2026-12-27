package std

import (
	"math"
	"math/rand"
	"slices"
	"strings"
	"testing"

	"github.com/hilthontt/luascript/v3/internal/native"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

func call(m native.Methods, name string, args ...vm.Value) vm.Value {
	out := m.Get(name).(*vm.GoFunc).Fn(nil, append([]vm.Value{nil}, args...))
	if len(out) == 0 {
		return nil
	}
	return out[0]
}

func want(t *testing.T, what string, got, want vm.Value) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %v (%T), want %v (%T)", what, got, got, want, want)
	}
}

// The key's hash came from formatting the table, so changing it lost the entry.
func TestHashMapKeyIdentity(t *testing.T) {
	m, key := newHashMap(), vm.NewTable(0, 0)
	call(m, "put", key, "v")
	key.Set("x", int64(1))
	want(t, "get(mutated table)", call(m, "get", key), "v")
	call(m, "put", int64(1), "one")
	want(t, "get(1.0)", call(m, "get", 1.0), "one")
	call(m, "put", 1.0, "uno")
	want(t, "size", call(m, "size"), int64(2))
}

func TestSetTreatsEqualNumbersAlike(t *testing.T) {
	s := newSet()
	want(t, "add(1)", call(s, "add", int64(1)), true)
	want(t, "add(1.0)", call(s, "add", 1.0), false)
	want(t, "remove(1.0)", call(s, "remove", 1.0), true)
	want(t, "empty", call(s, "empty"), true)
}

func TestBTreeKeepsLargeIntegersApart(t *testing.T) {
	b := newBTree(3)
	const big = int64(1)<<53 + 1
	call(b, "insert", big)
	want(t, "max", call(b, "max"), big)
	want(t, "search(2^53)", call(b, "search", big-1), false)
	want(t, "search(2^53 as float)", call(b, "search", math.Pow(2, 53)), false)
	call(b, "insert", 0.5, 2.0)
	want(t, "min", call(b, "min"), 0.5)
	want(t, "search(2)", call(b, "search", int64(2)), true)
}

func TestBTreeAgainstSortedSlice(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	for _, maxKeys := range []int{3, 4, 7} {
		b := newBTree(maxKeys)
		var model []int64
		for range 4000 {
			k := rng.Int63n(200)
			at, found := slices.BinarySearch(model, k)
			want(t, "search", call(b, "search", k), found)
			if rng.Intn(2) == 0 {
				call(b, "insert", k)
				model = slices.Insert(model, at, k)
			} else {
				want(t, "remove", call(b, "remove", k), found)
				if found {
					model = slices.Delete(model, at, at+1)
				}
			}
			want(t, "size", call(b, "size"), int64(len(model)))
			if len(model) > 0 {
				want(t, "min", call(b, "min"), model[0])
				want(t, "max", call(b, "max"), model[len(model)-1])
			}
			if t.Failed() {
				return
			}
		}
	}
}

func TestTrieEdgeKeys(t *testing.T) {
	n := NewNode()
	n.Insert("\xff", "")
	if n.Find("\xfe") {
		t.Error("two different invalid bytes were treated as the same key")
	}
	n.Remove("")
	if n.Find("") || !n.Find("\xff") {
		t.Error("removing the empty key must remove it and nothing else")
	}
	n.Remove("\xff")
	n.Compact()
	if got := n.Capacity(); got != 1 {
		t.Errorf("Capacity after removing everything = %d, want 1 (the root)", got)
	}
}

// Size, Capacity and Compact recursed once per character of the longest key.
func TestTrieSurvivesLongKeys(t *testing.T) {
	const length = 200_000
	n := NewNode()
	n.Insert(strings.Repeat("a", length))
	if n.Size() != 1 || n.Capacity() != length+1 {
		t.Errorf("Size, Capacity = %d, %d", n.Size(), n.Capacity())
	}
	n.Remove(strings.Repeat("a", length))
	n.Compact()
	if n.Capacity() != 1 {
		t.Error("Compact left dead nodes")
	}
}

func TestDequeAgainstSlice(t *testing.T) {
	rng := rand.New(rand.NewSource(2))
	d := &Deque{}
	var model []vm.Value
	for i := range 5000 {
		v := vm.Value(int64(i))
		switch op := rng.Intn(9); {
		case op < 3:
			d.PushBack(v)
			model = append(model, v)
		case op < 5:
			d.PushFront(v)
			model = slices.Insert(model, 0, v)
		case op < 7 && len(model) > 0:
			want(t, "PopFront", d.PopFront(), model[0])
			model = model[1:]
		case len(model) > 0:
			want(t, "PopBack", d.PopBack(), model[len(model)-1])
			model = model[:len(model)-1]
		}
		if !slices.Equal(d.Values(), model) {
			t.Fatalf("step %d: %v, want %v", i, d.Values(), model)
		}
	}
	want(t, "PopFront on empty", (&Deque{}).PopFront(), nil)
}

func TestHeapOrder(t *testing.T) {
	h := newHeap(func(a, b vm.Value) bool { return a.(int64) < b.(int64) })
	for _, v := range rand.New(rand.NewSource(3)).Perm(100) {
		call(h, "push", int64(v))
	}
	for i := range 100 {
		want(t, "top", call(h, "top"), int64(i))
		want(t, "pop", call(h, "pop"), int64(i))
	}
	want(t, "pop on empty", call(h, "pop"), nil)
}
