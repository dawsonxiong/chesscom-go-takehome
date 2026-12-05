/**
 * The app's mark: a black stone with a white one laid over it. One component
 * so the overlap is the same at every size; public/favicon.svg draws the same
 * shape. Set the size with --mark on the className.
 */
export function StoneMark({ className = "", large = false }: { className?: string; large?: boolean }) {
  const lg = large ? " stone-chip--lg" : "";
  return (
    <span className={`stone-mark ${className}`.trim()} aria-hidden="true">
      <span className={`stone-chip${lg} stone-chip--black`} />
      <span className={`stone-chip${lg} stone-chip--white`} />
    </span>
  );
}
