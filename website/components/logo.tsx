/** Keep in sync with public/logo.svg. */
export function LogoMark({ className = "size-7" }: { className?: string }) {
  return (
    <svg viewBox="0 0 64 64" className={className} aria-hidden>
      <rect width="64" height="64" rx="14" ry="14" fill="#2f55d4" />
      <path fill="#fff" d="M17 14h9v27h22v9H17z" />
      <circle cx="41" cy="23" r="7" fill="#b9c8ff" />
    </svg>
  );
}

export function Logo() {
  return (
    <span className="flex items-center gap-2.5 text-ink">
      <LogoMark />
      <span className="text-[1.05rem] font-semibold tracking-tight">
        LuaScript
      </span>
    </span>
  );
}
