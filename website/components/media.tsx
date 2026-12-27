import { asset } from "@/lib/site";

/**
 * A recording, screenshot or chart from public/media, rendered from real
 * interpreter runs by `npm run media`.
 */
export function Media({
  src,
  alt,
  caption,
  light,
}: {
  src: string;
  alt: string;
  caption?: string;
  /** Plots have a transparent background and dark ink: put them on white. */
  light?: boolean;
}) {
  return (
    <figure className="not-prose my-8">
      <img
        src={asset(`/media/${src}`)}
        alt={alt}
        loading="lazy"
        className={`w-full rounded-lg border border-line ${light ? "bg-white p-3" : ""}`}
      />
      {caption && (
        <figcaption className="mt-3 text-sm text-muted">{caption}</figcaption>
      )}
    </figure>
  );
}
