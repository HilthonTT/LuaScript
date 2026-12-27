import { Info, Lightbulb, TriangleAlert } from "lucide-react";

import { CopyButton } from "./copy-button";

const callouts = {
  info: { icon: Info, tint: "text-accent" },
  tip: { icon: Lightbulb, tint: "text-ok" },
  warn: { icon: TriangleAlert, tint: "text-warn" },
};

export function Callout({
  type = "info",
  children,
}: {
  type?: keyof typeof callouts;
  children: React.ReactNode;
}) {
  const { icon: Icon, tint } = callouts[type];
  return (
    <div className="my-6 flex gap-3 rounded-lg border border-line bg-surface p-4 text-[0.9375rem] leading-relaxed">
      <Icon className={`mt-1 size-4 shrink-0 ${tint}`} />
      <div className="min-w-0 [&>:first-child]:mt-0 [&>:last-child]:mb-0">
        {children}
      </div>
    </div>
  );
}

export function Kbd({ children }: { children: React.ReactNode }) {
  return (
    <kbd className="rounded border border-b-2 border-line bg-surface px-1.5 py-0.5 font-mono text-[0.8em] font-normal text-ink shadow-none">
      {children}
    </kbd>
  );
}

/** A table that scrolls on its own when it is wider than the column. */
export function Table(props: React.ComponentProps<"table">) {
  return (
    <div className="table-scroll overflow-x-auto">
      <table {...props} />
    </div>
  );
}

/** A code block with a copy button. */
export function Pre({ className = "", ...props }: React.ComponentProps<"pre">) {
  return (
    <div className="group relative">
      <pre className={`code ${className}`} {...props} />
      <CopyButton className="absolute top-2 right-2 bg-surface opacity-0 group-hover:opacity-100 focus-visible:opacity-100" />
    </div>
  );
}
