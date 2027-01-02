# LuaScript website

The documentation site at <https://hilthontt.github.io/LuaScript/>: a
Next.js 16 app exported as static HTML and deployed to GitHub Pages by
[`.github/workflows/website.yml`](../.github/workflows/website.yml) on every
push to `main` that touches `website/`.

```sh
npm install
npm run dev      # http://localhost:3000
npm run build    # static export to out/
npm run lint     # tsc --noEmit
```

To preview the Pages build locally, set the base path the workflow uses:
`NEXT_PUBLIC_BASE_PATH=/LuaScript npm run build && npx serve out`.

## Layout

| Path | What it holds |
| --- | --- |
| `app/page.tsx` | The landing page |
| `app/docs/**/page.mdx` | One MDX page per docs topic |
| `app/globals.css` | Color tokens for both themes, and the docs typography |
| `lib/docs.ts` | Sidebar order and previous/next links: add new pages here |
| `lib/code-themes.json` | The light and dark syntax themes |
| `lib/grammar.mjs` | Loads the VS Code extension's grammar for ` ```luascript ` fences |
| `lib/rehype-code.mjs` | rehype-pretty-code wired to that grammar |
| `lib/version.ts` | Reads the release number from `internal/version` |
| `components/` | Header, footer, docs navigation and the MDX components |
| `public/logo.svg` | The logo; `favicon.svg` and `assets/logo.svg` are copies |
| `public/media/` | Recordings, the traceback screenshot and plots |
| `scripts/media/` | The Go program that renders the media |

## Writing docs

Every page starts with a title and a one-sentence description, which becomes
its search-engine summary:

```js
export const metadata = {
  title: "Functions",
  description: "Declaring and calling functions, varargs and closures.",
};
```

These components are available without imports:

- `<Callout type="info|tip|warn">…</Callout>`
- `<Media src="run.gif" alt="…" caption="…" />`
- `<Kbd>…</Kbd>` and `<Pipeline />`

Code fences take a title: ` ```luascript title="hello.lsc" `.

## Colors

Components use the tokens in `app/globals.css` (`bg-canvas`, `bg-surface`,
`border-line`, `text-ink`, `text-body`, `text-muted`, `text-accent`) and never
raw color values, so both themes stay consistent.

## Media

The recordings, the traceback screenshot, the plot SVGs and the logo PNGs
(`logo.png`, `apple-touch-icon.png`, `og.png`) are generated, not drawn:

```sh
npm run media                       # or `make media` from the repo root
go run ./scripts/media -only repl   # one scene: logo, run, types, match, repl, test, traceback, plots
```

The recordings are drawn as a VS Code window (`scripts/media/window.go`) in its
Dark Modern colors (`scripts/media/render.go`). The fonts in
`scripts/media/fonts/` are IBM Plex (SIL Open Font License) and Microsoft's
Codicons (CC BY 4.0).

The generator builds the interpreter from the repo, runs every scene's program
through it, and records the real output, so a recording cannot drift from the
language. Re-render after changing anything a scene shows (error messages, the
REPL banner, the test runner's output). It is a separate Go module
(`website/go.mod`) so its rendering dependencies stay out of the interpreter's
`go.mod`.

The REPL scene is the one approximation: readline cannot read piped input, so
each value is computed by running the same code and is printed the way the
REPL's `printResults` does.
