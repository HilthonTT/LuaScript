import Link from "next/link";
import { ArrowRight } from "lucide-react";

import { ButtonLink } from "@/components/button";
import { CodeExample } from "@/components/code-example";
import { CopyCommand } from "@/components/copy-command";
import { Pipeline } from "@/components/pipeline";
import { SiteFooter } from "@/components/site-footer";
import { SiteHeader } from "@/components/site-header";
import { site } from "@/lib/site";
import { version } from "@/lib/version";

/** Outputs are copied from real runs; re-run a snippet after editing it. */
const examples = {
  hero: {
    file: "area.lsc",
    code: `enum Shape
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

for _, s in ipairs({ Shape.Circle(1), Shape.Rect(3, 4) }) do
    print(string.format("%.2f", area(s)))
end`,
    output: `3.14
12.00`,
  },
  types: {
    file: "calls.lsc",
    code: `local function area(w: number, h: number): number
    return w * h
end

print(area(3, "4"))`,
    output: `luascript: Type "string" could not be converted into "number" at line 5`,
    error: true,
  },
  match: {
    file: "shapes.lsc",
    code: `enum Shape
    Circle(number),
    Rect(number, number),
    Unit,
end

local function area(s: Shape): number
    match s do
        Shape.Circle(r)  -> return math.pi * r * r
        Shape.Rect(w, h) -> return w * h
    end
    return 0
end`,
    output: `luascript: \`match\` on enum "Shape" does not handle 1 case: Shape.Unit at line 8`,
    error: true,
  },
  nil: {
    file: "config.lsc",
    code: `local config = { server = { port = 8080 } }

local port = config?.server?.port ?? 3000
local host = config?.server?.host ?? "localhost"
print(\`{host}:{port}\`)

local [ first, ...rest ] = { 10, 20, 30 }
print(first, #rest)`,
    output: `localhost:8080
10      2`,
  },
  errors: {
    file: "payload.lsc",
    code: `local json = require("json")

local function load(src: string)
    try
        local data = json.decode(src)
        print(data.lang, data.stars)
    catch err do
        print("bad payload:", err)
    end
end

load('{"lang": "luascript", "stars": 42}')
load('{"lang": ')`,
    output: `luascript       42
bad payload:    payload.lsc:5: json.decode: unexpected EOF`,
  },
};

const features = [
  {
    title: "Annotate what matters",
    text: "Types are optional. Add one to a function and every call to it is checked before the program starts, including calls into the standard library.",
    link: { href: "/docs/types/", label: "Gradual typing" },
    example: examples.types,
  },
  {
    title: "Handle nil in the expression",
    text: "Optional chaining stops at the first nil and ?? supplies the default. Destructuring and rest bindings unpack the result.",
    link: { href: "/docs/modern-syntax/", label: "Modern syntax" },
    example: examples.nil,
  },
  {
    title: "Match every case",
    text: "Enum variants can carry values, and match takes them apart. Leave a variant out and the compiler names the one you forgot.",
    link: { href: "/docs/match/", label: "Pattern matching" },
    example: examples.match,
  },
  {
    title: "Catch errors without pcall",
    text: "A try block is a protected region, not a closure, so return, break and continue inside it do what they say.",
    link: { href: "/docs/errors/", label: "Errors, try and defer" },
    example: examples.errors,
  },
];

const included = [
  ["Lua 5.4 core", "Metatables, coroutines, goto, integers and patterns.", "/docs/basics/"],
  ["Native modules", "JSON, HTTP client and server, SQL, crypto and regexp.", "/docs/native-modules/"],
  ["Data science", "Arrays, dataframes, statistics, models and SVG plots.", "/docs/data-science/"],
  ["Jobs and channels", "Priority queues with retries, and Go-backed channels.", "/docs/concurrency/"],
  ["Test runner", "describe, it, hooks and assertions, one VM per file.", "/docs/testing/"],
  ["Command line", "Formatter, analyzer, profiler, bundler and LSP.", "/docs/cli/"],
];

const heading = "text-2xl font-semibold tracking-tight text-ink sm:text-3xl";

export default function Home() {
  return (
    <>
      <SiteHeader />
      <main id="content" className="mx-auto w-full max-w-7xl px-5">
        <section className="grid items-center gap-12 py-16 lg:grid-cols-2 lg:py-24">
          <div className="min-w-0">
            <h1 className="text-4xl leading-[1.1] font-semibold tracking-tight text-balance text-ink sm:text-5xl">
              Lua 5.4 with types you can add as you go
            </h1>
            <p className="mt-5 max-w-xl text-lg leading-relaxed">
              LuaScript adds gradual types, structs, tagged enums and pattern
              matching to Lua. The compiler checks them, then erases them, so
              typed code runs exactly like untyped code.
            </p>
            <div className="mt-8 flex flex-wrap gap-3">
              <ButtonLink href="/docs/quick-start/">
                Get started <ArrowRight className="size-4" />
              </ButtonLink>
              <ButtonLink href={site.repo} variant="secondary">
                View on GitHub
              </ButtonLink>
            </div>
            <div className="mt-8 max-w-xl">
              <CopyCommand command={site.install} />
              <p className="mt-3 text-sm text-muted">
                Version {version}. Prebuilt binaries for Linux, macOS and
                Windows are on the{" "}
                <a
                  href={`${site.repo}/releases`}
                  className="text-accent hover:underline"
                >
                  releases page
                </a>
                .
              </p>
            </div>
          </div>
          <CodeExample {...examples.hero} />
        </section>

        {/* Each feature spans six shared rows, so headings, links, code and output
            line up between the two columns. */}
        <section className="grid gap-x-12 border-t border-line py-7 lg:grid-cols-2">
          {features.map(({ title, text, link, example }) => (
            <div
              key={title}
              className="row-span-6 grid min-w-0 grid-cols-[minmax(0,1fr)] grid-rows-subgrid py-7"
            >
              <h2 className="text-xl font-semibold tracking-tight text-ink">
                {title}
              </h2>
              <p className="mt-2 leading-relaxed">{text}</p>
              <Link
                href={link.href}
                className="mt-3 mb-6 inline-flex items-center gap-1.5 justify-self-start text-sm font-medium text-accent hover:underline"
              >
                {link.label} <ArrowRight className="size-3.5" />
              </Link>
              <CodeExample
                {...example}
                className="row-span-3 grid-rows-subgrid"
              />
            </div>
          ))}
        </section>

        <section className="border-t border-line py-14">
          <h2 className={heading}>Included in the binary</h2>
          <ul className="mt-8 grid gap-px overflow-hidden rounded-lg border border-line bg-line sm:grid-cols-2 lg:grid-cols-3">
            {included.map(([title, text, href]) => (
              <li key={title} className="bg-canvas">
                <Link
                  href={href}
                  className="block h-full p-5 transition-colors hover:bg-surface"
                >
                  <span className="font-semibold text-ink">{title}</span>
                  <span className="mt-1 block text-[0.9375rem] leading-relaxed text-muted">
                    {text}
                  </span>
                </Link>
              </li>
            ))}
          </ul>
        </section>

        <section className="border-t border-line py-14">
          <h2 className={heading}>A compiler you can read end to end</h2>
          <p className="mt-4 max-w-2xl leading-relaxed">
            Six stages, written by hand in Go. The syntax tree is the only thing
            they share, so each one can be read and tested on its own.
          </p>
          <Pipeline />
          <ButtonLink href="/docs/architecture/" variant="secondary">
            Read the architecture guide
          </ButtonLink>
        </section>
      </main>
      <SiteFooter />
    </>
  );
}
