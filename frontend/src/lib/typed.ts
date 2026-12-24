// What leaving a field typed over where it stands saves, see
// components/Typed.svelte: the words on one line, or null when they are
// what stood there, so a click in and out of a name does nothing.
export function saving(typed: string, stood: string): string | null {
  const words = typed.trim().replace(/\s+/g, " ");
  return words === stood ? null : words;
}
