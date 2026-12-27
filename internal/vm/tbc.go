package vm

import "slices"

// To-be-closed variables (`local x <close> = v`, Lua 5.4 §3.3.8) and the
// unwinding that errors share with them.
//
// A `<close>` declaration registers its value with the current call frame; the
// value's __close metamethod runs when the declaring block is left, whether
// that happens by falling off the end, by break/continue, by return, or by an
// error unwinding through the frame. __close receives the value itself plus the
// error that caused the exit (nil on a normal exit).

// markTBC registers val as a to-be-closed value of f. nil and false need no
// closing but still take a slot, because CloseTBC counts declarations.
func (v *VM) markTBC(f *CallFrame, val Value, name string) {
	if IsTruthy(val) && v.getMetamethod(val, "__close") == nil {
		panic(Errorf("variable '%s' got a non-closable value (%s)", name, TypeName(val)))
	}
	f.tbc = append(f.tbc, val)
}

// owesCleanup reports whether leaving f must run any __close or deferred call.
// Every generic `for` registers its (usually nil) closing value.
func (f *CallFrame) owesCleanup() bool {
	return len(f.Deferred) > 0 || slices.ContainsFunc(f.tbc, IsTruthy)
}

// closeTBC closes the innermost n to-be-closed values of f, most recent first.
// If a __close raises, the values still pending are left on f for the unwinder.
func (v *VM) closeTBC(f *CallFrame, n int, errVal Value) {
	for ; n > 0 && len(f.tbc) > 0; n-- {
		last := len(f.tbc) - 1
		val := f.tbc[last]
		f.tbc[last] = nil
		f.tbc = f.tbc[:last]
		if !IsTruthy(val) {
			continue
		}
		if mm := v.getMetamethod(val, "__close"); mm != nil {
			v.CallValue(mm, []Value{val, errVal}, 0)
		}
	}
}

// vmMark records how deep the VM's stacks are, so an error can restore them.
type vmMark struct{ frames, stack, marks int }

func (v *VM) mark() vmMark {
	return vmMark{len(v.frames), len(v.Stack), len(v.callMarks)}
}

// unwindTo abandons everything above m while an error is in flight: innermost
// frame first, it runs the __close handlers and deferred calls each frame still
// owes, then drops the frames. It returns the error to report, which is a new
// one if a __close handler raised.
func (v *VM) unwindTo(m vmMark, errVal Value) Value {
	for i := len(v.frames) - 1; i >= m.frames; i-- {
		f := v.frames[i]
		v.frames = v.frames[:i+1]
		errVal = v.closeTBCOnError(f, 0, errVal)
		for len(f.Deferred) > 0 {
			// The original error matters more than one raised while cleaning up.
			v.protect(nil, func() { v.runDeferred(f) })
		}
	}
	v.closeUpvaluesAbove(m.stack)
	v.frames = v.frames[:m.frames]
	v.Stack = v.Stack[:m.stack]
	v.callMarks = v.callMarks[:m.marks]
	return errVal
}

// closeTBCOnError closes f's to-be-closed values down to depth keep. As in
// Lua, an error raised by a __close replaces the one being propagated.
func (v *VM) closeTBCOnError(f *CallFrame, keep int, errVal Value) Value {
	for len(f.tbc) > keep {
		errVal = v.protect(errVal, func() { v.closeTBC(f, len(f.tbc)-keep, errVal) })
	}
	return errVal
}

// protect runs fn. If fn raises, the VM is restored to its state before the
// call and the new error value is returned; otherwise errVal is.
func (v *VM) protect(errVal Value, fn func()) (out Value) {
	m := v.mark()
	defer func() {
		if r := recover(); r != nil {
			if isCloseSignal(r) {
				panic(r)
			}
			out = v.unwindTo(m, v.errorValue(r))
		}
	}()
	fn()
	return errVal
}
