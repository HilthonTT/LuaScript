import {
  DocsMenu,
  DocsPager,
  DocsSidebar,
  DocsToc,
} from "@/components/docs-nav";
import { SiteFooter } from "@/components/site-footer";
import { SiteHeader } from "@/components/site-header";

const rail =
  "sticky top-14 max-h-[calc(100vh-3.5rem)] overflow-y-auto overscroll-contain py-10";

export default function DocsLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <>
      <SiteHeader />
      <div className="mx-auto grid w-full max-w-7xl gap-12 px-5 lg:grid-cols-[13.5rem_minmax(0,1fr)] xl:grid-cols-[13.5rem_minmax(0,1fr)_13rem]">
        <aside className="hidden lg:block">
          <div className={rail}>
            <DocsSidebar />
          </div>
        </aside>
        <main id="content" className="mx-auto w-full max-w-3xl min-w-0 py-10">
          <DocsMenu />
          <article className="docs prose max-w-none">{children}</article>
          <DocsPager />
        </main>
        <aside className="hidden xl:block">
          <div className={rail}>
            <DocsToc />
          </div>
        </aside>
      </div>
      <SiteFooter />
    </>
  );
}
