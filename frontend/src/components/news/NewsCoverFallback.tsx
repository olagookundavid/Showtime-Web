interface NewsCoverFallbackProps {
  className?: string;
}

/**
 * What a news cover shows for an older article saved before covers were required:
 * the Showtime logo on a plain tile. Every place that shows a cover uses this
 * one tile, so a missing image looks the same on every news card and page.
 */
export const NewsCoverFallback = ({ className = '' }: NewsCoverFallbackProps) => (
  <div
    className={`relative bg-sffl-navy flex items-center justify-center ${className}`}
    role="img"
    aria-label="Showtime"
  >
    <img
      src="/images/branding/showtime-logo.webp"
      alt=""
      className="max-h-1/2 max-w-1/2 object-contain opacity-70"
    />
  </div>
);
