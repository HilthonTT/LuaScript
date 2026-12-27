package std

import "github.com/hilthontt/luascript/v3/internal/vm"

// Deque is a growable ring; its length is always a power of two.
type Deque struct {
	buf  []vm.Value
	head int
	size int
}

func (d *Deque) Size() int { return d.size }

// at is the buffer index of element i, counting from the front.
func (d *Deque) at(i int) int { return (d.head + i) & (len(d.buf) - 1) }

func (d *Deque) PushBack(v vm.Value) {
	d.growIfFull()
	d.buf[d.at(d.size)] = v
	d.size++
}

func (d *Deque) PushFront(v vm.Value) {
	d.growIfFull()
	d.head = d.at(-1)
	d.buf[d.head] = v
	d.size++
}

func (d *Deque) PopFront() vm.Value {
	v := d.Front()
	if d.size > 0 {
		d.buf[d.head] = nil
		d.head = d.at(1)
		d.size--
	}
	return v
}

func (d *Deque) PopBack() vm.Value {
	v := d.Back()
	if d.size > 0 {
		d.size--
		d.buf[d.at(d.size)] = nil
	}
	return v
}

func (d *Deque) Front() vm.Value {
	if d.size == 0 {
		return nil
	}
	return d.buf[d.head]
}

func (d *Deque) Back() vm.Value {
	if d.size == 0 {
		return nil
	}
	return d.buf[d.at(d.size-1)]
}

func (d *Deque) Values() []vm.Value {
	out := make([]vm.Value, d.size)
	for i := range out {
		out[i] = d.buf[d.at(i)]
	}
	return out
}

func (d *Deque) growIfFull() {
	if d.size == len(d.buf) {
		grown := make([]vm.Value, max(8, 2*len(d.buf)))
		copy(grown, d.Values())
		d.buf, d.head = grown, 0
	}
}
