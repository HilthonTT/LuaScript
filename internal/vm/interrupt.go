package vm

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hilthontt/luascript/v3/internal/compiler/bytecode"
)

type interruption struct {
	reason atomic.Pointer[string]

	mu   sync.Mutex
	done chan struct{}
}

func (i *interruption) reset() {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.done == nil || i.reason.Load() != nil {
		i.done = make(chan struct{})
	}
	i.reason.Store(nil)
}

func (v *VM) Interrupt(reason string) {
	v.interrupt.mu.Lock()
	defer v.interrupt.mu.Unlock()
	if v.interrupt.reason.Load() == nil {
		v.interrupt.reason.Store(&reason)
		close(v.interrupt.done)
	}
}

func (v *VM) ClearInterrupt() { v.interrupt.reset() }

func (v *VM) checkInterrupt() {
	if reason := v.interrupt.reason.Load(); reason != nil {
		panic(LuaError(*reason))
	}
}

func (v *VM) Sleep(d time.Duration) {
	v.interrupt.mu.Lock()
	done := v.interrupt.done
	v.interrupt.mu.Unlock()
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-done:
		v.checkInterrupt()
	}
}

func (v *VM) InterruptOn(ctx context.Context) (stop func()) {
	fired := make(chan struct{})
	cancel := context.AfterFunc(ctx, func() {
		defer close(fired)
		v.Interrupt(context.Cause(ctx).Error())
	})
	return func() {
		if !cancel() {
			<-fired
		}
		v.ClearInterrupt()
	}
}

func (v *VM) RunContext(ctx context.Context, main *bytecode.InstructionSet) error {
	defer v.InterruptOn(ctx)()
	return v.Run(main)
}
