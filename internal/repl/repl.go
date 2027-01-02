package repl

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"

	"github.com/chzyer/readline"
	"github.com/hilthontt/luascript/v3/internal/compiler"
	"github.com/hilthontt/luascript/v3/internal/compiler/bytecode"
	"github.com/hilthontt/luascript/v3/internal/compiler/diag"
	parserrors "github.com/hilthontt/luascript/v3/internal/compiler/parser/errors"
	"github.com/hilthontt/luascript/v3/internal/compiler/typecheck"
	"github.com/hilthontt/luascript/v3/internal/docs"
	"github.com/hilthontt/luascript/v3/internal/version"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

type lineReader interface {
	Readline() (string, error)
	SetPrompt(prompt string)
	Close() error
}

type plainLineReader struct {
	sc     *bufio.Scanner
	out    io.Writer
	prompt string
}

func (p *plainLineReader) Readline() (string, error) {
	fmt.Fprint(p.out, p.prompt)
	if !p.sc.Scan() {
		if err := p.sc.Err(); err != nil {
			return "", err
		}
		return "", io.EOF
	}
	return p.sc.Text(), nil
}

func (p *plainLineReader) SetPrompt(prompt string) { p.prompt = prompt }

func (p *plainLineReader) Close() error { return nil }

type REPL struct {
	engine *engine
	rl     lineReader
	vm     *vm.VM

	postInits []func(*vm.VM)

	out io.Writer
}

func (r *REPL) AddPostInit(fn func(*vm.VM)) {
	if fn == nil {
		return
	}
	r.postInits = append(r.postInits, fn)
	if r.vm != nil {
		fn(r.vm)
	}
}

func (r *REPL) runPostInits(v *vm.VM) {
	for _, fn := range r.postInits {
		fn(v)
	}
}

func (r *REPL) Start() {
	fmt.Fprint(r.out, Logo)
	fmt.Fprintf(r.out, "  %sluascript REPL %s%s — a Lua-flavored language on a stack VM\n",
		colorBold, version.Version, colorReset)
	fmt.Fprintf(r.out, "  %sType 'help' for commands · Ctrl+C cancels input or stops a script · Ctrl+D exits%s\n\n",
		colorDim, colorReset)

	r.runREPL()
}

// ExecFile reads, compiles and runs a script in a fresh VM (with the
// registered post-init hooks applied) and returns the first error instead
// of exiting, so long-lived callers such as -watch can keep going.
func (r *REPL) ExecFile(path string) error {
	return r.ExecFileContext(context.Background(), path)
}

func (r *REPL) ExecFileContext(ctx context.Context, path string) error {
	_, err := r.execFile(ctx, path)
	return err
}

// ExecFileVM is ExecFile but also returns the VM the script ran in (nil if
// the script never started), so callers can inspect its state afterwards.
func (r *REPL) ExecFileVM(path string) (*vm.VM, error) {
	return r.execFile(context.Background(), path)
}

func (r *REPL) execFile(ctx context.Context, path string) (*vm.VM, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	v := vm.New()
	if abs, aerr := filepath.Abs(path); aerr == nil {
		v.AddScriptDir(filepath.Dir(abs))
	}
	r.runPostInits(v)
	main, err := v.CompileFile(path, string(src))
	if err != nil {
		return nil, err
	}
	return v, v.RunContext(ctx, main)
}

func (r *REPL) interruptible(run func() error) error {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt)
	restore := func() { signal.Stop(signals) }
	defer restore()
	return interruptOn(r.vm, signals, restore, run)
}

func interruptOn(v *vm.VM, signals <-chan os.Signal, restore func(), run func() error) error {
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	go func() {
		select {
		case <-signals:
			restore()
			cancel(errors.New("interrupted"))
		case <-ctx.Done():
		}
	}()
	defer v.InterruptOn(ctx)()
	return run()
}

func NewREPL(v *vm.VM, in io.Reader, out io.Writer) *REPL {
	historyFile := ""
	if home, err := os.UserHomeDir(); err == nil {
		historyFile = filepath.Join(home, ".lsc_repl_history")
	}

	var rl lineReader
	inst, err := readline.NewEx(&readline.Config{
		Prompt:                 promptReady,
		HistoryFile:            historyFile,
		AutoComplete:           newCompleter(),
		InterruptPrompt:        "\nInterrupted (Ctrl+D to exit)",
		EOFPrompt:              "exit",
		HistorySearchFold:      true,
		DisableAutoSaveHistory: false,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: failed to initialize readline: %v\n", err)
		if in == nil {
			in = os.Stdin
		}
		rl = &plainLineReader{sc: bufio.NewScanner(in), out: out, prompt: promptReady}
	} else {
		rl = inst
	}

	return &REPL{
		engine: newEngine(v),
		rl:     rl,
		vm:     v,
		out:    out,
	}
}

func (r *REPL) runREPL() {
	defer r.rl.Close()

	for {
		line, err := r.rl.Readline()
		if err != nil {
			r.bye()
			return
		}

		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		if query, ok := docCommand(line); ok {
			r.printDoc(query)
			continue
		}

		switch line {
		case cmdExit, cmdQuit:
			r.bye()
			return
		case cmdHelp:
			r.printHelp()
			continue
		case cmdClear:
			fmt.Fprint(r.out, "\033[H\033[2J")
			continue
		case cmdReset:
			r.vm = vm.New()
			r.runPostInits(r.vm)
			r.engine = newEngine(r.vm)
			fmt.Fprintf(r.out, "%s(REPL state reset — globals cleared)%s\n",
				colorDim, colorReset)
			continue
		}

		r.processInput(line)
	}
}

func (r *REPL) bye() {
	fmt.Fprintf(r.out, "\n%sGoodbye!%s\n", colorDim, colorReset)
}

func (r *REPL) printError(err error) {
	if te, ok := err.(*typecheck.TypeErrors); ok {
		for _, e := range te.Errors {
			fmt.Fprintf(os.Stderr, "%stype-error:%s %s\n",
				colorErr, colorReset, e.Format())
		}
		return
	}
	fmt.Fprintf(os.Stderr, "%sluascript:%s %v\n", colorErr, colorReset, err)
}

func (r *REPL) processInput(input string) {
	var src strings.Builder
	src.WriteString(input)

	if !looksLikeStatement(input) {
		if chunks, err := r.engine.compile("return " + input); err == nil {
			var results []vm.Value
			runErr := r.interruptible(func() (err error) {
				results, err = r.engine.runMainWithResults(chunks[0])
				return err
			})
			if runErr != nil {
				r.printError(runErr)
				return
			}
			r.printResults(results)
			return
		}
	}

	chunks, cerr := r.engine.compile(input)
	if cerr != nil {
		if r.handleIncompleteInput(cerr, &src) {
			return
		}
		r.printError(cerr)
		return
	}

	if err := r.interruptible(func() error { return r.engine.runMain(chunks[0]) }); err != nil {
		r.printError(err)
	}
}

func (r *REPL) handleIncompleteInput(err error, src *strings.Builder) bool {
	var perr *parserrors.Error
	if !errors.As(err, &perr) || !perr.IsEOF() {
		return false
	}

	r.rl.SetPrompt(contPrompt)
	defer r.rl.SetPrompt(promptReady)

	for {
		line, err := r.rl.Readline()
		if err != nil {
			return false
		}

		src.WriteByte('\n')
		src.WriteString(line)

		chunks, cerr := r.engine.compile(src.String())
		if cerr == nil {
			if runErr := r.interruptible(func() error { return r.engine.runMain(chunks[0]) }); runErr != nil {
				r.printError(runErr)
			}
			return true
		}

		if !isIncompleteError(cerr) {
			r.printError(cerr)
			return true
		}
	}
}

func isIncompleteError(err error) bool {
	var perr *parserrors.Error
	return errors.As(err, &perr) && perr.IsEOF()
}

func looksLikeStatement(line string) bool {
	t := strings.TrimLeft(line, " \t")
	for _, kw := range []string{"if", "for", "while", "function", "local", "do", "repeat"} {
		if strings.HasPrefix(t, kw) {
			return true
		}
	}
	return false
}

func (r *REPL) printResults(results []vm.Value) {
	if len(results) == 0 {
		return
	}
	parts := make([]string, len(results))
	for i, val := range results {
		parts[i] = vm.ToStringMM(r.vm, val)
	}
	fmt.Fprintf(r.out, "%s=>%s %s\n", colorOK, colorReset, strings.Join(parts, "\t"))
}

func docCommand(line string) (query string, ok bool) {
	if line == cmdDoc {
		return "", true
	}
	rest, found := strings.CutPrefix(line, cmdDoc+" ")
	if !found {
		return "", false
	}
	rest = strings.TrimSpace(rest)
	if rest == "" || strings.ContainsAny(rest, "=(){}\"'") {
		return "", false
	}
	return rest, true
}

func (r *REPL) printDoc(query string) {
	opts := docs.Options{Width: 80, Color: true}
	if query == "" {
		fmt.Fprint(r.out, docs.RenderIndex(opts))
		return
	}
	topic, entry, ok := docs.Lookup(query)
	if !ok {
		fmt.Fprintf(r.out, "%sno documentation for %q%s\n", colorErr, query, colorReset)
		if sugg := docs.Suggest(query); len(sugg) > 0 {
			fmt.Fprintf(r.out, "%sdid you mean: %s%s\n",
				colorDim, strings.Join(sugg, ", "), colorReset)
		}
		return
	}
	if entry != nil {
		fmt.Fprint(r.out, docs.RenderEntry(topic, entry, opts))
		return
	}
	fmt.Fprint(r.out, docs.RenderTopic(topic, opts))
}

func (r *REPL) printHelp() {
	fmt.Fprint(r.out, Logo)
	fmt.Fprintf(r.out, "  %sluascript REPL %s%s\n\n", colorBold, version.Version, colorReset)

	fmt.Fprintf(r.out, "%sCommands%s\n", colorBold, colorReset)
	rows := []struct{ name, desc string }{
		{cmdHelp, "show this help"},
		{cmdDoc + " <topic>", "stdlib reference; bare " + cmdDoc + " lists every topic"},
		{cmdExit + ", " + cmdQuit, "exit the REPL"},
		{cmdReset, "rebuild the VM (clears all globals and user state)"},
		{cmdClear, "clear the screen"},
	}
	for _, row := range rows {
		fmt.Fprintf(r.out, "  %s%-14s%s %s\n", colorBold, row.name, colorReset, row.desc)
	}

	fmt.Fprintf(r.out, "\n%sKey bindings%s\n", colorBold, colorReset)
	fmt.Fprintf(r.out, "  %s%-14s%s cancel current input, or stop a running script\n", colorBold, "Ctrl+C", colorReset)
	fmt.Fprintf(r.out, "  %s%-14s%s exit the REPL\n", colorBold, "Ctrl+D", colorReset)
	fmt.Fprintf(r.out, "  %s%-14s%s search history (readline)\n", colorBold, "Ctrl+R", colorReset)

	fmt.Fprintf(r.out, "\n%sTips%s\n", colorBold, colorReset)
	fmt.Fprintf(r.out, "  %s•%s bare expressions print their result:  %s1+2%s  → %s3%s\n",
		colorDim, colorReset, colorBold, colorReset, colorOK, colorReset)
	fmt.Fprintf(r.out, "  %s•%s incomplete input opens a continuation prompt (%s   …%s)\n",
		colorDim, colorReset, colorErr, colorReset)
	fmt.Fprintf(r.out, "  %s•%s top-level %slocal x = v%s persists across REPL inputs\n",
		colorDim, colorReset, colorBold, colorReset)
	fmt.Fprintf(r.out, "  %s•%s Luau-style types are checked: %slocal x: number = 1%s, %stype P = {x: number}%s\n",
		colorDim, colorReset, colorBold, colorReset, colorBold, colorReset)
	fmt.Fprintf(r.out, "  %s•%s start a chunk with %s--!nocheck%s to skip type checking\n",
		colorDim, colorReset, colorBold, colorReset)
	fmt.Fprintf(r.out, "  %s•%s %smatch%s evaluates by pattern:  %smatch n do 1 -> \"one\" _ -> \"many\" end%s\n",
		colorDim, colorReset, colorBold, colorReset, colorBold, colorReset)
	fmt.Fprintf(r.out, "  %s•%s compound assignment is supported:  %s+= -= *= /= &= |= <<= >>=%s\n",
		colorDim, colorReset, colorBold, colorReset)

	fmt.Fprintf(r.out, "\n%sFor CLI options:%s luascript --help\n\n", colorDim, colorReset)
}

func (r *REPL) DisassembleFile(path string) {
	src, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "luascript:", err)
		os.Exit(1)
	}
	main, _, err := compiler.CompileFile(string(src), compiler.FileModules(filepath.Dir(path)))
	if err != nil {
		fmt.Fprintln(os.Stderr, "luascript:", diag.InFile(err, path))
		os.Exit(1)
	}

	fmt.Print(bytecode.Disassemble([]*bytecode.InstructionSet{main}))
}

func newCompleter() *readline.PrefixCompleter {
	items := make([]readline.PrefixCompleterInterface, 0, len(luaKeywords))
	for _, k := range luaKeywords {
		items = append(items, readline.PcItem(k))
	}
	return readline.NewPrefixCompleter(items...)
}
