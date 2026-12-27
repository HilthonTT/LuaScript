import { ButtonLink } from "@/components/button";
import { SiteFooter } from "@/components/site-footer";
import { SiteHeader } from "@/components/site-header";

export default function NotFound() {
  return (
    <>
      <SiteHeader />
      <main id="content" className="mx-auto w-full max-w-7xl px-5 py-24">
        <h1 className="text-3xl font-semibold tracking-tight text-ink">
          Page not found
        </h1>
        <p className="mt-3 mb-8">
          Nothing lives at this address. The docs index lists every page.
        </p>
        <ButtonLink href="/docs/">Open the docs</ButtonLink>
      </main>
      <SiteFooter />
    </>
  );
}
