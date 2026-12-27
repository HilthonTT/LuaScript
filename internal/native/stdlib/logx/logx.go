package logx

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/hilthontt/luascript/v3/internal/native"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

type Level int

const (
	LevelTrace Level = iota
	LevelDebug
	LevelInfo
	LevelWarn
	LevelError
	LevelFatal
)

var levelName = [...]string{
	LevelTrace: "TRACE",
	LevelDebug: "DEBUG",
	LevelInfo:  "INFO",
	LevelWarn:  "WARN",
	LevelError: "ERROR",
	LevelFatal: "FATAL",
}

var levelByName = map[string]Level{
	"trace": LevelTrace, "TRACE": LevelTrace,
	"debug": LevelDebug, "DEBUG": LevelDebug,
	"info": LevelInfo, "INFO": LevelInfo,
	"warn": LevelWarn, "WARN": LevelWarn, "warning": LevelWarn, "WARNING": LevelWarn,
	"error": LevelError, "ERROR": LevelError,
	"fatal": LevelFatal, "FATAL": LevelFatal,
}

type state struct {
	level   Level
	prefix  string
	out     io.Writer
	owned   io.Closer
	outName string
}

func RegisterLogPreload(v *vm.VM) {
	native.Preload(v, "log", newLog)
}

func newLog() *vm.Table {
	s := &state{level: LevelInfo, out: os.Stderr, outName: "stderr"}
	methods := native.NewMethods("log:")

	levels := vm.NewTable(0, 6)
	for lvl := LevelTrace; lvl <= LevelFatal; lvl++ {
		name := strings.ToLower(levelName[lvl])
		levels.Set(name, int64(lvl))
		methods.Add(name, func(v *vm.VM, args []vm.Value) []vm.Value {
			s.emit(v, lvl, args)
			if lvl == LevelFatal {
				os.Exit(1)
			}
			return nil
		})
	}

	levelArg := func(site string, args []vm.Value) Level {
		if len(args) < 1 {
			panic(vm.Errorf("bad argument #1 to '%s' (level expected)", site))
		}
		lvl, err := coerceLevel(args[0])
		native.Must(site, err)
		return lvl
	}
	methods.Add("log", func(v *vm.VM, args []vm.Value) []vm.Value {
		s.emit(v, levelArg("log.log", args), args[1:])
		return nil
	})
	methods.Add("set_level", func(_ *vm.VM, args []vm.Value) []vm.Value {
		s.level = levelArg("log.set_level", args)
		return nil
	})
	methods.Add("get_level", func(*vm.VM, []vm.Value) []vm.Value {
		return []vm.Value{strings.ToLower(levelName[s.level])}
	})
	methods.Add("set_prefix", func(_ *vm.VM, args []vm.Value) []vm.Value {
		s.prefix = vm.OptString("log.set_prefix", 1, args, "")
		return nil
	})
	methods.Add("set_output", func(_ *vm.VM, args []vm.Value) []vm.Value {
		switch dest := vm.StringArg("log.set_output", 1, args); dest {
		case "stderr":
			s.redirect(dest, os.Stderr, nil)
		case "stdout":
			s.redirect(dest, os.Stdout, nil)
		default:
			f, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
			native.Must("log.set_output", err)
			s.redirect(dest, f, f)
		}
		return nil
	})
	methods.Add("get_output", func(*vm.VM, []vm.Value) []vm.Value { return []vm.Value{s.outName} })
	methods.Add("close", func(*vm.VM, []vm.Value) []vm.Value {
		if s.owned != nil {
			s.redirect("stderr", os.Stderr, nil)
		}
		return nil
	})

	m := methods.Module("0.1.0")
	m.Set("LEVELS", levels)
	return m.Table
}

// redirect changes the output, closing the file the logger opened before.
func (s *state) redirect(name string, out io.Writer, owned io.Closer) {
	if s.owned != nil {
		_ = s.owned.Close()
	}
	s.outName, s.out, s.owned = name, out, owned
}

func (s *state) emit(vmRef *vm.VM, lvl Level, args []vm.Value) {
	if lvl < s.level {
		return
	}

	var b strings.Builder
	b.WriteString(time.Now().Format("2006-01-02T15:04:05"))
	b.WriteString(" [")
	b.WriteString(levelName[lvl])
	b.WriteString("] ")
	if s.prefix != "" {
		b.WriteString(s.prefix)
		b.WriteByte(' ')
	}
	for i, a := range args {
		if i > 0 {
			b.WriteByte('\t')
		}
		b.WriteString(vm.ToStringMM(vmRef, a))
	}
	b.WriteByte('\n')

	_, _ = io.WriteString(s.out, b.String())
}

func coerceLevel(v vm.Value) (Level, error) {
	switch x := v.(type) {
	case string:
		if l, ok := levelByName[x]; ok {
			return l, nil
		}
		return 0, fmt.Errorf("unknown level %q (use trace|debug|info|warn|error|fatal)", x)
	case int64:
		if x < int64(LevelTrace) || x > int64(LevelFatal) {
			return 0, fmt.Errorf("level %d out of range (0..5)", x)
		}
		return Level(x), nil
	case float64:
		i := int64(x)
		if float64(i) != x || i < int64(LevelTrace) || i > int64(LevelFatal) {
			return 0, fmt.Errorf("level %v out of range (0..5)", x)
		}
		return Level(i), nil
	}
	return 0, fmt.Errorf("level must be a string or integer, got %s", vm.TypeName(v))
}
