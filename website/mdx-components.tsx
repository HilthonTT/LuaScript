import type { MDXComponents } from "mdx/types";
import Link from "next/link";

import { Media } from "@/components/media";
import { Callout, Kbd, Pre, Table } from "@/components/mdx-parts";
import { Pipeline } from "@/components/pipeline";

/**
 * Markdown links render as plain <a>, which skips the GitHub Pages base path.
 * Site-internal links go through next/link so they pick it up.
 */
function A({ href = "", ...props }: React.ComponentProps<"a">) {
  if (href.startsWith("/")) return <Link href={href} {...props} />;
  return <a href={href} {...props} />;
}

export function useMDXComponents(components: MDXComponents): MDXComponents {
  return { ...components, a: A, pre: Pre, table: Table, Callout, Kbd, Media, Pipeline };
}
