// rehype-pretty-code preconfigured with the LuaScript grammar. Turbopack only
// accepts serializable MDX options, so next.config.mjs names this module by
// path instead of passing the highlighter function inline.
import rehypePrettyCode from "rehype-pretty-code";
import { bundledLanguages, createHighlighter } from "shiki";

import codeThemes from "./code-themes.json" with { type: "json" };
import { luascriptGrammar } from "./grammar.mjs";

export default function rehypeCode() {
  return rehypePrettyCode({
    theme: codeThemes,
    defaultColor: false,
    keepBackground: false,
    getHighlighter: (options) =>
      createHighlighter({
        ...options,
        langs: [
          luascriptGrammar,
          bundledLanguages.lua,
          bundledLanguages.sh,
          bundledLanguages.bash,
          bundledLanguages.powershell,
          bundledLanguages.json,
          bundledLanguages.go,
          bundledLanguages.yaml,
          bundledLanguages.text,
        ],
      }),
  });
}
