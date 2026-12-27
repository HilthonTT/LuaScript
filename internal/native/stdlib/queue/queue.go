package queue

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/hilthontt/luascript/v3/internal/native"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

func RegisterQueuePreload(v *vm.VM) {
	native.Preload(v, "queue", newModule)
}

func newModule() *vm.Table {
	methods := native.NewMethods("queue:")

	methods.Add("new", func(_ *vm.VM, args []vm.Value) []vm.Value {
		opts := native.OptTable("queue.new", 1, args)
		capacity := 0
		var onError vm.Value
		if opts != nil {
			capacity = int(optIntField(opts, "capacity", 0))
			if f := opts.Get("on_error"); f != nil {
				onError = callableField("queue.new", "on_error", f)
			}
		}
		return []vm.Value{wrapQueue(NewDispatcher(capacity), onError)}
	})

	methods.Add("channel", func(_ *vm.VM, args []vm.Value) []vm.Value {
		capacity := vm.OptInt("queue.channel", 1, args, 0)
		// The buffer is allocated up front: make(chan, 1e12) is a fatal
		// out-of-memory that pcall cannot catch.
		if capacity > maxChannelCapacity {
			panic(vm.Errorf("queue.channel: capacity must be at most %d, got %d", int64(maxChannelCapacity), capacity))
		}
		return []vm.Value{wrapChannel(NewChannel(int(capacity)), false, nil)}
	})

	methods.Add("after", func(_ *vm.VM, args []vm.Value) []vm.Value {
		ms := vm.IntArg("queue.after", 1, args)
		var val vm.Value = true
		if len(args) > 1 && args[1] != nil {
			val = args[1]
		}
		c := NewChannel(1)
		go func() {
			t := time.NewTimer(durationMS(ms))
			defer t.Stop()
			select {
			case <-t.C:
				c.Send(val, 0)
				c.Close()
			case <-c.done:
			}
		}()
		return []vm.Value{wrapChannel(c, true, nil)}
	})

	methods.Add("tick", func(_ *vm.VM, args []vm.Value) []vm.Value {
		ms := vm.IntArg("queue.tick", 1, args)
		if ms <= 0 {
			panic(vm.Errorf("bad argument #1 to 'queue.tick' (interval must be > 0, got %d)", ms))
		}
		c := NewChannel(1)
		go func() {
			t := time.NewTicker(durationMS(ms))
			defer t.Stop()
			for {
				select {
				case <-t.C:
					c.Send(true, 0)
				case <-c.done:
					return
				}
			}
		}()
		return []vm.Value{wrapChannel(c, true, c.Close)}
	})

	return methods.Module("0.1.0").Table
}

func wrapQueue(d *Dispatcher, onError vm.Value) *vm.Table {
	methods := native.NewMethods("queue:")
	var nextID uint64

	methods.Method("push", func(_ *vm.VM, args []vm.Value) []vm.Value {
		fn := native.FuncArg("queue:push", 2, args)

		opts := native.OptTable("queue:push", 3, args)

		j := &Job{Fn: fn}
		if opts != nil {
			j.Priority = optIntField(opts, "priority", 0)
			j.Retries = int(optIntField(opts, "retries", 0))
			j.Timeout = durationMS(optIntField(opts, "timeout_ms", 0))
			j.Backoff = durationMS(optIntField(opts, "backoff_ms", 0))
			j.Payload = opts.Get("payload")
			if d := optIntField(opts, "delay_ms", 0); d > 0 {
				j.ReadyAt = time.Now().Add(durationMS(d))
			}
			if id, ok := opts.Get("id").(string); ok {
				j.ID = id
			}
			if t, ok := opts.Get("args").(*vm.Table); ok {
				n := t.Len()
				j.Args = make([]vm.Value, 0, n)
				for i := int64(1); i <= n; i++ {
					j.Args = append(j.Args, t.Get(i))
				}
			}
		}
		if j.ID == "" {
			nextID++
			j.ID = "job-" + strconv.FormatUint(nextID, 10)
		}

		if err := d.Submit(j); err != nil {
			return []vm.Value{nil, err.Error()}
		}
		return []vm.Value{j.ID}
	})

	methods.Method("run", func(machine *vm.VM, _ []vm.Value) []vm.Value {
		return []vm.Value{pump(machine, d, onError, true, 0)}
	})

	methods.Method("poll", func(machine *vm.VM, args []vm.Value) []vm.Value {
		max := vm.OptInt("queue:poll", 2, args, 0)
		return []vm.Value{pump(machine, d, onError, false, max)}
	})

	methods.Method("stop", func(*vm.VM, []vm.Value) []vm.Value {
		d.Stop()
		return nil
	})
	methods.Method("is_stopped", func(*vm.VM, []vm.Value) []vm.Value {
		return []vm.Value{d.Stopped()}
	})
	methods.Method("size", func(*vm.VM, []vm.Value) []vm.Value {
		return []vm.Value{int64(d.Len())}
	})
	methods.Method("empty", func(*vm.VM, []vm.Value) []vm.Value {
		return []vm.Value{d.Len() == 0}
	})
	methods.Method("clear", func(*vm.VM, []vm.Value) []vm.Value {
		return []vm.Value{int64(d.Clear())}
	})
	methods.Method("metrics", func(*vm.VM, []vm.Value) []vm.Value {
		return []vm.Value{metricsTable(d)}
	})

	o, mt := methods.Object()
	mt.Add("__len", func(*vm.VM, []vm.Value) []vm.Value {
		return []vm.Value{int64(d.Len())}
	})
	mt.Add("__tostring", func(*vm.VM, []vm.Value) []vm.Value {
		if d.Stopped() {
			return []vm.Value{fmt.Sprintf("queue(pending=%d, stopped)", d.Len())}
		}
		return []vm.Value{fmt.Sprintf("queue(pending=%d)", d.Len())}
	})
	return o.Table
}

func pump(machine *vm.VM, d *Dispatcher, onError vm.Value, blocking bool, max int64) int64 {
	var processed int64

	for {
		if max > 0 && processed >= max {
			return processed
		}

		now := time.Now()
		job, wait, ok := d.NextDue(now)
		if !ok {
			if !blocking || wait <= 0 {
				return processed
			}
			t := time.NewTimer(wait)
			select {
			case <-t.C:
			case <-d.Wake():
			}
			t.Stop()
			continue
		}

		if job.Expired(now) {
			d.MarkExpired()
			report(machine, onError, job, fmt.Sprintf("job %q expired before it ran", job.ID), true)
			continue
		}

		waited := now.Sub(job.ReadyAt)
		if waited < 0 {
			waited = 0
		}

		start := time.Now()
		_, errVal, failed := machine.SafeCall(job.Fn, job.Args)
		exec := time.Since(start)

		if d.Complete(job, failed, waited, exec) == Failed {
			report(machine, onError, job, vm.ToString(errVal), false)
		}
		processed++

		if d.Stopped() {
			return processed
		}
	}
}

func report(machine *vm.VM, onError vm.Value, job *Job, msg string, expired bool) {
	if onError == nil {
		return
	}
	info := vm.NewTable(0, 5)
	info.Set("id", job.ID)
	info.Set("priority", job.Priority)
	info.Set("attempts", int64(job.Attempts))
	info.Set("retries", int64(job.Retries))
	info.Set("expired", expired)
	if job.Payload != nil {
		info.Set("payload", job.Payload)
	}

	if _, errVal, failed := machine.SafeCall(onError, []vm.Value{msg, info}); failed {
		fmt.Fprintf(os.Stderr, "queue: on_error handler failed: %s\n", vm.ToString(errVal))
	}
}

func metricsTable(d *Dispatcher) *vm.Table {
	m := d.Snapshot()
	t := vm.NewTable(0, 12)
	t.Set("enqueued", m.Enqueued)
	t.Set("processed", m.Processed)
	t.Set("succeeded", m.Succeeded)
	t.Set("failed", m.Failed)
	t.Set("retried", m.Retried)
	t.Set("expired", m.Expired)
	t.Set("dropped", m.Dropped)
	t.Set("pending", int64(d.Len()))
	t.Set("avg_wait_ms", millis(m.AvgWait()))
	t.Set("avg_exec_ms", millis(m.AvgExec()))
	t.Set("max_wait_ms", millis(m.MaxWait))
	t.Set("max_exec_ms", millis(m.MaxExec))
	return t
}

// wrapChannel exposes c to scripts. Everything that can touch a channel from a
// script runs on this one goroutine, so a wait without a timeout only ends if
// c has a Go producer (fed); any other would hang the process for good.
func wrapChannel(c *Channel, fed bool, stop func()) *vm.Table {
	methods := native.NewMethods("channel:")

	methods.Method("send", func(_ *vm.VM, args []vm.Value) []vm.Value {
		v := sendValue("channel:send", args)
		wait := len(args) > 2 && args[2] != nil
		var timeout time.Duration
		if wait {
			timeout = durationMS(vm.IntArg("channel:send", 3, args))
		}
		switch c.Send(v, timeout) {
		case OK:
			return []vm.Value{true}
		case Closed:
			panic(vm.Errorf("channel:send: send on closed channel"))
		default:
			if !wait {
				panic(vm.Errorf("channel:send: deadlock: the channel is full and nothing else can receive (pass a timeout or use try_send)"))
			}
			return []vm.Value{false, "timeout"}
		}
	})

	methods.Method("try_send", func(_ *vm.VM, args []vm.Value) []vm.Value {
		v := sendValue("channel:try_send", args)
		switch c.Send(v, 0) {
		case OK:
			return []vm.Value{true}
		case Closed:
			return []vm.Value{false, "closed"}
		default:
			return []vm.Value{false, "full"}
		}
	})

	methods.Method("receive", func(_ *vm.VM, args []vm.Value) []vm.Value {
		timeout := time.Duration(-1)
		if len(args) > 1 && args[1] != nil {
			timeout = durationMS(vm.IntArg("channel:receive", 2, args))
		} else if !fed {
			v, r := c.Receive(0)
			if r == Timeout {
				panic(vm.Errorf("channel:receive: deadlock: the channel is empty and nothing else can send (pass a timeout or use try_receive)"))
			}
			return receiveResults(v, r)
		}
		return receiveResults(c.Receive(timeout))
	})

	methods.Method("try_receive", func(*vm.VM, []vm.Value) []vm.Value {
		return receiveResults(c.Receive(0))
	})

	methods.Method("close", func(*vm.VM, []vm.Value) []vm.Value {
		c.Close()
		return nil
	})
	methods.Method("is_closed", func(*vm.VM, []vm.Value) []vm.Value {
		return []vm.Value{c.IsClosed()}
	})
	methods.Method("len", func(*vm.VM, []vm.Value) []vm.Value {
		return []vm.Value{int64(c.Len())}
	})
	methods.Method("cap", func(*vm.VM, []vm.Value) []vm.Value {
		return []vm.Value{int64(c.Cap())}
	})
	if stop != nil {
		methods.Method("stop", func(*vm.VM, []vm.Value) []vm.Value {
			stop()
			return nil
		})
	}

	o, mt := methods.Object()
	mt.Add("__len", func(*vm.VM, []vm.Value) []vm.Value {
		return []vm.Value{int64(c.Len())}
	})
	mt.Add("__tostring", func(*vm.VM, []vm.Value) []vm.Value {
		if c.IsClosed() {
			return []vm.Value{fmt.Sprintf("channel(%d/%d, closed)", c.Len(), c.Cap())}
		}
		return []vm.Value{fmt.Sprintf("channel(%d/%d)", c.Len(), c.Cap())}
	})
	return o.Table
}

func receiveResults(v vm.Value, r Result) []vm.Value {
	if r == OK {
		return []vm.Value{v, true}
	}
	return []vm.Value{nil, false, r.String()}
}

func sendValue(site string, args []vm.Value) vm.Value {
	if len(args) < 2 {
		panic(vm.Errorf("bad argument #1 to '%s' (value expected)", site))
	}
	if args[1] == nil {
		panic(vm.Errorf("bad argument #1 to '%s' (cannot send nil; use false or a sentinel)", site))
	}
	return args[1]
}

func callableField(site, field string, v vm.Value) vm.Value {
	if !native.IsFunction(v) {
		panic(vm.Errorf("bad option '%s' to '%s' (function expected, got %s)", field, site, vm.TypeName(v)))
	}
	return v
}

func optIntField(t *vm.Table, field string, dflt int64) int64 {
	v := t.Get(field)
	if v == nil {
		return dflt
	}
	switch n := v.(type) {
	case int64:
		return n
	case float64:
		if n != float64(int64(n)) {
			panic(vm.Errorf("bad option '%s' (integer expected, got float %g)", field, n))
		}
		return int64(n)
	}
	panic(vm.Errorf("bad option '%s' (number expected, got %s)", field, vm.TypeName(v)))
}

func durationMS(ms int64) time.Duration {
	return native.Duration(float64(ms), time.Millisecond)
}

func millis(d time.Duration) float64 {
	return float64(d) / float64(time.Millisecond)
}
