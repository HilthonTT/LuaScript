"use client";

import { useState } from "react";
import { Check, Copy } from "lucide-react";

/** Copies `text`, or the text of the closest <pre> when it is omitted. */
export function CopyButton({
  text,
  className = "",
}: {
  text?: string;
  className?: string;
}) {
  const [copied, setCopied] = useState(false);
  return (
    <button
      type="button"
      aria-label={copied ? "Copied" : "Copy"}
      onClick={async (e) => {
        const pre = e.currentTarget.parentElement?.querySelector("pre");
        try {
          await navigator.clipboard.writeText(text ?? pre?.innerText ?? "");
        } catch {
          return; // no clipboard permission: do not claim it was copied
        }
        setCopied(true);
        setTimeout(() => setCopied(false), 1500);
      }}
      className={`rounded-md p-1.5 text-muted transition-colors hover:bg-raised hover:text-ink ${className}`}
    >
      {copied ? (
        <Check className="size-4 text-ok" />
      ) : (
        <Copy className="size-4" />
      )}
    </button>
  );
}
