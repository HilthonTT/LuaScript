import { readFileSync } from "node:fs";
import { join } from "node:path";

/** The interpreter's release, read from its source so the site cannot go stale. */
export const version = (() => {
  const file = join(process.cwd(), "..", "internal", "version", "version.go");
  const match = /const Version = "([^"]+)"/.exec(readFileSync(file, "utf8"));
  if (!match) throw new Error(`no Version constant in ${file}`);
  return match[1];
})();
