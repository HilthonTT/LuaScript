"use client";

import { Moon, Sun } from "lucide-react";

/** Both icons are rendered and CSS shows one, so there is nothing to hydrate. */
export function ThemeToggle() {
  return (
    <button
      type="button"
      aria-label="Toggle dark mode"
      onClick={() => {
        const root = document.documentElement;
        const next = root.dataset.theme === "dark" ? "light" : "dark";
        root.dataset.theme = next;
        try {
          localStorage.setItem("theme", next);
        } catch {
          // Storage can be blocked; the choice then lasts for this page.
        }
      }}
      className="rounded-md p-2 text-muted transition-colors hover:bg-raised hover:text-ink"
    >
      <Sun className="hidden size-4.5 dark:block" />
      <Moon className="size-4.5 dark:hidden" />
    </button>
  );
}
