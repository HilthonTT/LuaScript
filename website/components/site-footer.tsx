import Link from "next/link";

import { site } from "@/lib/site";
import { Logo } from "./logo";

const links = [
  { href: "/docs/", label: "Docs" },
  { href: "/docs/quick-start/", label: "Quick start" },
  { href: site.repo, label: "GitHub" },
  { href: `${site.repo}/releases`, label: "Releases" },
];

export function SiteFooter() {
  return (
    <footer className="mt-auto border-t border-line">
      <div className="mx-auto flex max-w-7xl flex-col gap-6 px-5 py-8 text-sm text-muted sm:flex-row sm:items-center sm:justify-between">
        <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
          <Logo />
          <span>MIT licensed</span>
        </div>
        <nav aria-label="Footer" className="flex flex-wrap gap-6">
          {links.map((l) => (
            <Link key={l.href} href={l.href} className="hover:text-ink">
              {l.label}
            </Link>
          ))}
        </nav>
      </div>
    </footer>
  );
}
