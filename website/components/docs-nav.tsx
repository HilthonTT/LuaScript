"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useState } from "react";
import { ArrowLeft, ArrowRight, Pencil } from "lucide-react";

import { allDocs, docs } from "@/lib/docs";
import { site } from "@/lib/site";

function useCurrent() {
  const path = usePathname();
  return path.endsWith("/") ? path : `${path}/`;
}

export function DocsSidebar() {
  const current = useCurrent();
  return (
    <nav aria-label="Documentation" className="space-y-7 text-sm">
      {docs.map((section) => (
        <div key={section.title}>
          <p className="mb-2 font-semibold text-ink">{section.title}</p>
          <ul className="border-l border-line">
            {section.links.map((link) => {
              const active = current === link.href;
              return (
                <li key={link.href}>
                  <Link
                    href={link.href}
                    aria-current={active ? "page" : undefined}
                    className={`-ml-px block border-l py-1.5 pl-4 transition-colors ${
                      active
                        ? "border-accent font-medium text-accent"
                        : "border-transparent text-muted hover:border-muted hover:text-ink"
                    }`}
                  >
                    {link.title}
                  </Link>
                </li>
              );
            })}
          </ul>
        </div>
      ))}
    </nav>
  );
}

/** The sidebar behind a disclosure, for screens too narrow to show it. */
export function DocsMenu() {
  const current = useCurrent();
  const title = allDocs.find((d) => d.href === current)?.title;
  // The key closes the menu again after navigating.
  return (
    <details
      key={current}
      className="mb-8 rounded-lg border border-line lg:hidden"
    >
      <summary className="cursor-pointer px-4 py-3 text-sm font-medium text-ink">
        Menu{title && <span className="font-normal text-muted"> / {title}</span>}
      </summary>
      <div className="border-t border-line p-4">
        <DocsSidebar />
      </div>
    </details>
  );
}

type Heading = { id: string; text: string; depth: number };

/** "On this page": the article's h2 and h3, with the one in view marked. */
export function DocsToc() {
  const current = useCurrent();
  const [headings, setHeadings] = useState<Heading[]>([]);
  const [active, setActive] = useState("");

  useEffect(() => {
    const nodes = [
      ...document.querySelectorAll<HTMLElement>(".docs h2[id], .docs h3[id]"),
    ];
    setHeadings(
      nodes.map((n) => ({
        id: n.id,
        text: n.textContent ?? "",
        depth: n.tagName === "H3" ? 1 : 0,
      })),
    );
    const update = () => {
      const passed = nodes.filter((n) => n.getBoundingClientRect().top < 120);
      setActive(passed.at(-1)?.id ?? "");
    };
    update();
    window.addEventListener("scroll", update, { passive: true });
    return () => window.removeEventListener("scroll", update);
  }, [current]);

  if (headings.length < 2) return null;
  return (
    <nav aria-label="On this page" className="text-[0.8125rem]">
      <p className="mb-3 font-semibold text-ink">On this page</p>
      <ul className="space-y-2">
        {headings.map((h) => (
          <li key={h.id} className={h.depth ? "pl-3" : ""}>
            <a
              href={`#${h.id}`}
              className={`block leading-snug transition-colors hover:text-ink ${
                active === h.id ? "font-medium text-accent" : "text-muted"
              }`}
            >
              {h.text}
            </a>
          </li>
        ))}
      </ul>
    </nav>
  );
}

export function DocsPager() {
  const current = useCurrent();
  const index = allDocs.findIndex((d) => d.href === current);
  if (index < 0) return null;
  const prev = allDocs[index - 1];
  const next = allDocs[index + 1];
  const card =
    "rounded-lg border border-line p-4 transition-colors hover:border-accent";
  return (
    <footer className="mt-14 text-sm">
      <a
        href={`${site.repo}/edit/main/website/app${current}page.mdx`}
        className="inline-flex items-center gap-2 text-muted hover:text-ink"
      >
        <Pencil className="size-3.5" /> Edit this page on GitHub
      </a>
      <div className="mt-6 grid gap-4 sm:grid-cols-2">
        {prev ? (
          <Link href={prev.href} className={card}>
            <span className="flex items-center gap-1.5 text-muted">
              <ArrowLeft className="size-3.5" /> Previous
            </span>
            <span className="mt-1 block font-medium text-ink">
              {prev.title}
            </span>
          </Link>
        ) : (
          <span />
        )}
        {next && (
          <Link href={next.href} className={`${card} text-right`}>
            <span className="flex items-center justify-end gap-1.5 text-muted">
              Next <ArrowRight className="size-3.5" />
            </span>
            <span className="mt-1 block font-medium text-ink">
              {next.title}
            </span>
          </Link>
        )}
      </div>
    </footer>
  );
}
