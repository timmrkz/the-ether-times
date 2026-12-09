// How a count is drawn so its digits roll, see Count.svelte. The text is
// cut into its characters, and each digit is told which column of the
// digits it shows and how long it waits, counted from the right: the last
// digit moves first, 40 ms before the one to its left, as the artboard
// draws it, docs/mockups/motion.py. Each number keeps its own wait, so
// in "1.2 GB of 16.8 GB" both last digits move first: the wait starts
// again at any character that is not a digit, a point or a comma. Each
// piece is named by its place from
// the right, so a digit keeps its column, and rolls, as the number grows
// a digit on the left.
export interface Piece {
  key: number;
  char: string;
  digit: number;
  wait: number;
}

export function pieces(text: string): Piece[] {
  const chars = [...text];
  let fromRight = 0;
  const out: Piece[] = [];
  for (let i = chars.length - 1; i >= 0; i--) {
    const c = chars[i];
    const digit = c >= "0" && c <= "9" ? c.charCodeAt(0) - 48 : -1;
    if (digit < 0 && c !== "." && c !== ",") fromRight = 0;
    out.push({ key: chars.length - 1 - i, char: c, digit, wait: digit >= 0 ? fromRight++ * 40 : 0 });
  }
  return out.reverse();
}
