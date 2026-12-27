"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";

import { site } from "@/lib/site";
import { GithubIcon } from "./github-icon";
import { Logo } from "./logo";
import { ThemeToggle } from "./theme-toggle";

const links = [
  { href: "/docs/", label: "Docs" },
  { href: "/docs/types/", label: "Types" },
  { href: "/docs/native-modules/", label: "Library" },
];

export function SiteHeader() {
  const path = usePathname();
  // The most specific link wins: /docs/types/ is not also "Docs".
  const active = links.findLast((l) => path.startsWith(l.href))?.href;
  return (
    <header className="sticky top-0 z-40 border-b border-line bg-canvas">
      <div className="mx-auto flex h-14 max-w-7xl items-center justify-between px-5">
        <div className="flex items-center gap-8">
          <Link href="/" aria-label="LuaScript home">
            <Logo />
          </Link>
          <nav className="flex gap-6 text-sm">
            {links.map((l) => (
              <Link
                key={l.href}
                href={l.href}
                aria-current={active === l.href ? "page" : undefined}
                className={`transition-colors hover:text-ink ${
                  active === l.href ? "font-medium text-ink" : "text-muted"
                } ${l.href === "/docs/" ? "" : "hidden sm:block"}`}
              >
                {l.label}
              </Link>
            ))}
          </nav>
        </div>
        <div className="flex items-center gap-1">
          <ThemeToggle />
          <a
            href={site.repo}
            aria-label="LuaScript on GitHub"
            className="rounded-md p-2 text-muted transition-colors hover:bg-raised hover:text-ink"
          >
            <GithubIcon />
          </a>
        </div>
      </div>
    </header>
  );
}
