<p align="center">
  <img src="assets/logo.svg" alt="LuaScript logo" width="140">
</p>

<h1 align="center">LuaScript</h1>

<p align="center">
  Lua 5.4 with Luau-style gradual types, compiled to bytecode for a stack VM written in Go.
  <br>
  <a href="https://hilthontt.github.io/LuaScript/"><strong>Documentation</strong></a> ·
  <a href="https://hilthontt.github.io/LuaScript/docs/quick-start/">Quick start</a> ·
  <a href="examples/README.md">Examples</a> ·
  <a href="https://github.com/HilthonTT/LuaScript/releases">Releases</a>
</p>

<p align="center">
  <a href="https://github.com/HilthonTT/LuaScript/actions/workflows/ci.yml"><img src="https://github.com/HilthonTT/LuaScript/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://hilthontt.github.io/LuaScript/"><img src="https://github.com/HilthonTT/LuaScript/actions/workflows/website.yml/badge.svg" alt="Website"></a>
  <a href="https://github.com/HilthonTT/LuaScript/actions/workflows/codeql.yml"><img src="https://github.com/HilthonTT/LuaScript/actions/workflows/codeql.yml/badge.svg" alt="CodeQL"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="License: MIT"></a>
</p>

<p align="center">
  <img src="website/public/media/run.gif" alt="Writing a typed LuaScript program and running it" width="760">
</p>

LuaScript keeps Lua 5.4's syntax, metatables, coroutines and standard library, and
adds optional types, tagged enums, pattern matching and a large set of built-in
modules. Types are checked before the program starts and then erased, so typed
code runs exactly as fast as untyped code.

## Install

With Go 1.27 or later:

```sh
go install github.com/hilthontt/luascript/v3/cmd/luascript@latest
```

Prebuilt binaries for Linux, macOS and Windows are on the
[releases page](https://github.com/HilthonTT/LuaScript/releases), each with a
SHA-256 checksum. The Windows binary is not code-signed, so SmartScreen may warn
the first time you run it. To build from source, clone the repository and run
`go build -o luascript ./cmd/luascript`. The
[installation guide](https://hilthontt.github.io/LuaScript/docs/installation/) covers the details.

## A quick look

```lua
--!strict
enum Shape
    Circle(number),
    Rect(number, number),
end

local function area(s: Shape): number
    match s do
        Shape.Circle(r)  -> return math.pi * r * r
        Shape.Rect(w, h) -> return w * h
    end
    return 0
end

type Planet = { name: string, moons: number, rings: string? }
local mars: Planet = { name = "Mars", moons = 2 }

print(`{mars.name} has {mars.moons} moons`)   -- Mars has 2 moons
print(mars.rings ?? "no rings")               -- no rings
print(area(Shape.Rect(3, 4)))                 -- 12
```

Mistakes are reported before anything runs. Write `Shape.Rect(3, "4")`, or add a
`Unit` variant and forget to handle it, and you get:

```text
luascript: Type "string" could not be converted into "number" at line 20
luascript: `match` on enum "Shape" does not handle 1 case: Shape.Unit at line 9
```

The modules ship inside the binary, so there is nothing else to install:

```lua
local json = require("json")
local dataframe = require("dataframe")

local rows = json.decode('[{"city": "Oslo", "pop": 709000}, {"city": "Bergen", "pop": 286000}]')
print(dataframe.from_rows(rows):sort("pop"))
```

```text
city    pop   
------  ------
Bergen  286000
Oslo    709000
```

## Features

| | |
| --- | --- |
| [**Lua 5.4 core**](https://hilthontt.github.io/LuaScript/docs/basics/) | Metatables, coroutines, closures, `goto`, integers and floats, `<const>` and `<close>`, Lua patterns |
| [**Gradual types**](https://hilthontt.github.io/LuaScript/docs/types/) | Unions, optionals, literal types, [generics and interfaces](https://hilthontt.github.io/LuaScript/docs/generics/), narrowing, and a typed standard library |
| [**Structs**](https://hilthontt.github.io/LuaScript/docs/structs/), [**enums**](https://hilthontt.github.io/LuaScript/docs/enums/) and [**`match`**](https://hilthontt.github.io/LuaScript/docs/match/) | Enum variants can carry values, and `match` checks that every case is handled |
| [**Modern syntax**](https://hilthontt.github.io/LuaScript/docs/modern-syntax/) | `?.`, `??`, `\|>`, destructuring, spread, `continue`, if-expressions, default parameters, string interpolation |
| [**Error handling**](https://hilthontt.github.io/LuaScript/docs/errors/) | `try` / `catch` / `throw`, `defer`, and tracebacks across modules |
| [**Native modules**](https://hilthontt.github.io/LuaScript/docs/native-modules/) | JSON, HTTP client and server, SQL databases, crypto, regexp, compression, [job queues and channels](https://hilthontt.github.io/LuaScript/docs/concurrency/) |
| [**Data science**](https://hilthontt.github.io/LuaScript/docs/data-science/) | N-d arrays, dataframes, statistics, linear algebra, clustering, neural networks, SVG plots |

## Command line

| Command | What it does |
| --- | --- |
| `luascript` | Start the REPL |
| `luascript app.lsc` | Run a script; add `-watch` to re-run it on every save, or `-timeout 30s` to limit it |
| `luascript build -o app app.lsc` | Bundle a script and the interpreter into one executable |
| `luascript test` | Run every `*_test.lsc` file; `-timeout 10s` limits each test |
| `luascript fmt -w app.lsc` | Format a file in place |
| `luascript analyze app.lsc` | Report likely problems and overly complex functions |
| `luascript profile app.lsc` | Record a CPU or heap profile |
| `luascript doc string.format` | Read the reference offline |
| `luascript pkg add <host/path[@ref]>` | Fetch a dependency and record it in `luascript.json` |
| `luascript lsp` | Run the language server used by the [VS Code extension](editors/vscode/README.md) |

Each command is described in the [CLI guide](https://hilthontt.github.io/LuaScript/docs/cli/).

## Learn more

- [Quick start](https://hilthontt.github.io/LuaScript/docs/quick-start/): from install to a first typed program
- [Examples](examples/README.md): more than 60 runnable programs, ordered as a tutorial
- [Architecture guide](https://hilthontt.github.io/LuaScript/docs/architecture/) and [DESIGN.md](DESIGN.md): how the compiler and VM work
- [Changelog](CHANGELOG.md): what changed in each release

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). Before sending a change, run
`make check` (gofmt, vet and the full test suite). Participation is governed by
the [Code of Conduct](CODE_OF_CONDUCT.md); report security problems through
[SECURITY.md](SECURITY.md), not a public issue.

Inspired by Lua 5.4 (syntax and semantics), Luau (the type system) and Goby
(the original stack VM scaffolding).

## License

MIT. See [LICENSE](LICENSE).
