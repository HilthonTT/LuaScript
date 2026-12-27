import { createHighlighter, type Highlighter } from "shiki";

import codeThemes from "./code-themes.json";
import { luascriptGrammar } from "./grammar.mjs";

let highlighter: Promise<Highlighter> | undefined;

/**
 * Highlights LuaScript at build time with the same grammar and themes the
 * docs use, so landing-page snippets and docs code blocks match.
 */
export async function highlightLuaScript(code: string): Promise<string> {
  highlighter ??= createHighlighter({
    themes: Object.values(codeThemes),
    langs: [luascriptGrammar],
  });
  return (await highlighter).codeToHtml(code.trim(), {
    lang: "luascript",
    themes: codeThemes,
    defaultColor: false,
  });
}
