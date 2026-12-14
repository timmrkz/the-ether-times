// Whether an element is on screen, told to it as that changes, through
// one IntersectionObserver for every element watched, so a list of a
// hundred story marks keeps one, see Mark.svelte. Where there is no
// IntersectionObserver, a test's page, nothing is told and the element
// counts as seen.

const told = new WeakMap<Element, (seen: boolean) => void>();
let io: IntersectionObserver | null = null;

// Tells tell whether node is on screen until the returned call stops it.
export function inView(node: Element, tell: (seen: boolean) => void): () => void {
  if (typeof IntersectionObserver === "undefined") return () => {};
  io ??= new IntersectionObserver((entries) => {
    for (const e of entries) told.get(e.target)?.(e.isIntersecting);
  });
  told.set(node, tell);
  io.observe(node);
  return () => {
    told.delete(node);
    io?.unobserve(node);
  };
}
