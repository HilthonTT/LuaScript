package os

import (
	"io"
	osStd "os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/hilthontt/luascript/v3/internal/native"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

var processStart = time.Now()

func RegisterOSPreload(v *vm.VM) {
	native.Preload(v, "os", newOS)
}

var constants = map[string]vm.Value{
	"platform": runtime.GOOS,
	"arch":     runtime.GOARCH,

	"o_rdonly": int64(osStd.O_RDONLY),
	"o_wronly": int64(osStd.O_WRONLY),
	"o_rdwr":   int64(osStd.O_RDWR),
	"o_append": int64(osStd.O_APPEND),
	"o_create": int64(osStd.O_CREATE),
	"o_excl":   int64(osStd.O_EXCL),
	"o_sync":   int64(osStd.O_SYNC),
	"o_trunc":  int64(osStd.O_TRUNC),

	"mode_dir":         int64(osStd.ModeDir),
	"mode_append":      int64(osStd.ModeAppend),
	"mode_exclusive":   int64(osStd.ModeExclusive),
	"mode_temporary":   int64(osStd.ModeTemporary),
	"mode_symlink":     int64(osStd.ModeSymlink),
	"mode_device":      int64(osStd.ModeDevice),
	"mode_named_pipe":  int64(osStd.ModeNamedPipe),
	"mode_socket":      int64(osStd.ModeSocket),
	"mode_setuid":      int64(osStd.ModeSetuid),
	"mode_setgid":      int64(osStd.ModeSetgid),
	"mode_char_device": int64(osStd.ModeCharDevice),
	"mode_sticky":      int64(osStd.ModeSticky),
	"mode_type":        int64(osStd.ModeType),
	"mode_perm":        int64(osStd.ModePerm),

	"path_separator":      string(osStd.PathSeparator),
	"path_list_separator": string(osStd.PathListSeparator),
	"dev_null":            osStd.DevNull,

	"seek_set": int64(io.SeekStart),
	"seek_cur": int64(io.SeekCurrent),
	"seek_end": int64(io.SeekEnd),
}

// must raises err under the name site.
func must(site string, err error) {
	if err != nil {
		panic(vm.Errorf("%s: %s", site, err.Error()))
	}
}

// result is the `true` or `nil, message` that most os functions return.
func result(err error) []vm.Value {
	if err != nil {
		return []vm.Value{nil, err.Error()}
	}
	return []vm.Value{true}
}

func newOS() *vm.Table {
	methods := native.NewMethods("os:")

	addText := func(name string, get func() (string, error)) {
		methods.Add(name, func(*vm.VM, []vm.Value) []vm.Value {
			s, err := get()
			must("os:"+name, err)
			return []vm.Value{s}
		})
	}
	addText("pwd", osStd.Getwd)
	addText("getcwd", osStd.Getwd)
	addText("hostname", osStd.Hostname)
	addText("tmpname", func() (string, error) {
		f, err := osStd.CreateTemp("", "lsc_tmp_*")
		if err != nil {
			return "", err
		}
		return f.Name(), f.Close()
	})

	methods.Add("exit", func(_ *vm.VM, args []vm.Value) []vm.Value {
		osStd.Exit(exitCode(args))
		return nil
	})

	methods.Add("create", func(_ *vm.VM, args []vm.Value) []vm.Value {
		f, err := osStd.Create(vm.StringArg("os:create", 1, args))
		must("os:create", err)
		return []vm.Value{newOSFile(f)}
	})
	methods.Add("open", func(_ *vm.VM, args []vm.Value) []vm.Value {
		path := vm.StringArg("os:open", 1, args)
		flag := vm.IntArg("os:open", 2, args)
		perm := vm.IntArg("os:open", 3, args)
		f, err := osStd.OpenFile(path, int(flag), osStd.FileMode(perm))
		must("os:open", err)
		return []vm.Value{newOSFile(f)}
	})
	methods.Add("remove", func(_ *vm.VM, args []vm.Value) []vm.Value {
		return result(osStd.Remove(vm.StringArg("os:remove", 1, args)))
	})
	methods.Add("rename", func(_ *vm.VM, args []vm.Value) []vm.Value {
		return result(osStd.Rename(vm.StringArg("rename", 1, args), vm.StringArg("rename", 2, args)))
	})
	methods.Add("mkdir", func(_ *vm.VM, args []vm.Value) []vm.Value {
		path := vm.StringArg("os:mkdir", 1, args)
		must("os:mkdir", osStd.Mkdir(path, osStd.FileMode(vm.IntArg("os:mkdir", 2, args))))
		return nil
	})

	methods.Add("getenv", func(_ *vm.VM, args []vm.Value) []vm.Value {
		if val, ok := osStd.LookupEnv(vm.StringArg("os:getenv", 1, args)); ok {
			return []vm.Value{val}
		}
		return []vm.Value{nil}
	})
	methods.Add("setenv", func(_ *vm.VM, args []vm.Value) []vm.Value {
		return result(osStd.Setenv(vm.StringArg("setenv", 1, args), vm.StringArg("setenv", 2, args)))
	})

	methods.Add("time", func(_ *vm.VM, args []vm.Value) []vm.Value {
		if len(args) == 0 || args[0] == nil {
			return []vm.Value{time.Now().Unix()}
		}
		t, ok := args[0].(*vm.Table)
		if !ok {
			panic(vm.Errorf("bad argument #1 to 'time' (table expected)"))
		}
		field := func(key string, def int64) int {
			if n, ok := vm.ToInteger(t.Get(key)); ok {
				return int(n)
			}
			return int(def)
		}
		return []vm.Value{time.Date(field("year", 1970), time.Month(field("month", 1)), field("day", 1),
			field("hour", 12), field("min", 0), field("sec", 0), 0, time.Local).Unix()}
	})
	methods.Add("date", func(_ *vm.VM, args []vm.Value) []vm.Value {
		format := "%c"
		if len(args) >= 1 {
			if s, ok := args[0].(string); ok {
				format = s
			}
		}
		t := time.Now()
		if len(args) >= 2 && args[1] != nil {
			ts, ok := vm.ToInteger(args[1])
			if !ok {
				panic(vm.Errorf("bad argument #2 to 'date' (number expected)"))
			}
			t = time.Unix(ts, 0)
		}
		format, utc := strings.CutPrefix(format, "!")
		if utc {
			t = t.UTC()
		}
		if format == "*t" || format == "*T" {
			return []vm.Value{DateTable(t)}
		}
		return []vm.Value{Strftime(format, t)}
	})
	methods.Add("difftime", func(_ *vm.VM, args []vm.Value) []vm.Value {
		return []vm.Value{vm.FloatArg("difftime", 1, args) - vm.FloatArg("difftime", 2, args)}
	})
	methods.Add("clock", func(*vm.VM, []vm.Value) []vm.Value {
		return []vm.Value{time.Since(processStart).Seconds()}
	})

	methods.Add("execute", func(_ *vm.VM, args []vm.Value) []vm.Value {
		if len(args) == 0 || args[0] == nil {
			return []vm.Value{true}
		}
		cmd := shellCommand(vm.StringArg("execute", 1, args))
		cmd.Stdin, cmd.Stdout, cmd.Stderr = osStd.Stdin, osStd.Stdout, osStd.Stderr
		err := cmd.Run()
		if err == nil {
			return []vm.Value{true, "exit", int64(0)}
		}
		code := -1
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		}
		return []vm.Value{nil, "exit", int64(code)}
	})

	methods.Add("setlocale", func(_ *vm.VM, args []vm.Value) []vm.Value {
		if len(args) == 0 || args[0] == nil {
			return []vm.Value{"C"}
		}
		if s, ok := args[0].(string); ok {
			return []vm.Value{s}
		}
		return []vm.Value{nil}
	})

	mod := methods.Module("0.1.0").Table
	for name, value := range constants {
		mod.Set(name, value)
	}
	return mod
}

// exitCode follows Lua: no argument or true is success, false is failure.
func exitCode(args []vm.Value) int {
	if len(args) == 0 || args[0] == nil || args[0] == true {
		return 0
	}
	if args[0] == false {
		return 1
	}
	return int(vm.IntArg("os:exit", 1, args))
}

func newOSFile(handle *osStd.File) *vm.Table {
	methods := native.NewMethods("file:")

	methods.Add("read", func(_ *vm.VM, a []vm.Value) []vm.Value {
		n := vm.IntArg("file:read", 2, a)
		if n < 0 {
			panic(vm.Errorf("file:read: negative length %d", n))
		}
		data, err := io.ReadAll(io.LimitReader(handle, n))
		must("file:read", err)
		if len(data) == 0 {
			return []vm.Value{nil}
		}
		return []vm.Value{string(data)}
	})
	methods.Add("write", func(_ *vm.VM, a []vm.Value) []vm.Value {
		n, err := handle.WriteString(vm.StringArg("file:write", 2, a))
		must("file:write", err)
		return []vm.Value{int64(n)}
	})
	methods.Add("seek", func(_ *vm.VM, a []vm.Value) []vm.Value {
		offset := vm.IntArg("file:seek", 2, a)
		pos, err := handle.Seek(offset, int(vm.IntArg("file:seek", 3, a)))
		must("file:seek", err)
		return []vm.Value{pos}
	})
	methods.Add("name", func(*vm.VM, []vm.Value) []vm.Value {
		return []vm.Value{handle.Name()}
	})
	methods.Add("sync", func(*vm.VM, []vm.Value) []vm.Value {
		must("file:sync", handle.Sync())
		return nil
	})
	methods.Add("stat", func(*vm.VM, []vm.Value) []vm.Value {
		info, err := handle.Stat()
		must("file:stat", err)
		t := vm.NewTable(0, 5)
		t.Set("name", info.Name())
		t.Set("size", info.Size())
		t.Set("mode", int64(info.Mode()))
		t.Set("mod_time", info.ModTime().Format(time.RFC3339Nano))
		t.Set("is_dir", info.IsDir())
		return []vm.Value{t}
	})
	methods.Add("truncate", func(_ *vm.VM, a []vm.Value) []vm.Value {
		must("file:truncate", handle.Truncate(vm.IntArg("file:truncate", 2, a)))
		return nil
	})
	methods.Add("chmod", func(_ *vm.VM, a []vm.Value) []vm.Value {
		must("file:chmod", handle.Chmod(osStd.FileMode(vm.IntArg("file:chmod", 2, a))))
		return nil
	})
	methods.Add("close", func(*vm.VM, []vm.Value) []vm.Value {
		return result(handle.Close())
	})

	file, _ := methods.Object()
	return file.Table
}
