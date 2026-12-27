import Link from "next/link";

const styles = {
  primary: "bg-accent text-canvas hover:bg-accent-hover",
  secondary: "border border-line text-ink hover:bg-surface",
};

export function ButtonLink({
  href,
  variant = "primary",
  children,
}: {
  href: string;
  variant?: keyof typeof styles;
  children: React.ReactNode;
}) {
  const className = `inline-flex items-center gap-2 rounded-md px-4 py-2.5 text-sm font-medium transition-colors ${styles[variant]}`;
  return href.startsWith("/") ? (
    <Link href={href} className={className}>
      {children}
    </Link>
  ) : (
    <a href={href} className={className}>
      {children}
    </a>
  );
}
