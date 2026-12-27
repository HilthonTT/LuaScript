import { highlightLuaScript } from "@/lib/highlight";

/** A source file and what the interpreter prints for it. */
export async function CodeExample({
  file,
  code,
  output,
  error,
}: {
  file: string;
  code: string;
  output: string;
  /** The output is a compile error. */
  error?: boolean;
}) {
  const html = await highlightLuaScript(code);
  return (
    <figure className="min-w-0 overflow-hidden rounded-lg border border-line bg-surface font-mono text-[0.8125rem] leading-[1.65]">
      <figcaption className="border-b border-line px-4 py-2 text-xs text-muted">
        {file}
      </figcaption>
      <div
        className="code overflow-x-auto p-4"
        dangerouslySetInnerHTML={{ __html: html }}
      />
      <div className="border-t border-line bg-canvas p-4">
        <p className="text-muted">$ luascript {file}</p>
        <pre className={`whitespace-pre-wrap ${error ? "text-bad" : "text-ink"}`}>
          {output}
        </pre>
      </div>
    </figure>
  );
}
