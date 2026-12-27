import { CopyButton } from "./copy-button";

export function CopyCommand({ command }: { command: string }) {
  return (
    <div className="flex max-w-full items-center gap-3 rounded-lg border border-line bg-surface py-1.5 pr-1.5 pl-4 font-mono text-xs">
      <span aria-hidden className="text-muted select-none">
        $
      </span>
      <code className="flex-1 overflow-x-auto py-1 whitespace-nowrap text-ink [scrollbar-width:none]">
        {command}
      </code>
      <CopyButton text={command} />
    </div>
  );
}
