import { readFileSync } from "node:fs";
import { join } from "node:path";

/** The VS Code extension's grammar, so the site and the editor always agree. */
export const luascriptGrammar = {
  ...JSON.parse(
    readFileSync(
      join(
        process.cwd(),
        "../editors/vscode/syntaxes/luascript.tmLanguage.json",
      ),
      "utf8",
    ),
  ),
  name: "luascript",
  aliases: ["lsc"],
};
