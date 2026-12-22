// The lines words lie on, for a wash laid over them or behind them, see
// Drafts.svelte and Found.svelte, and for a place beside them: the tag
// box, placeUnder in bubble.ts, and where a dragged sentence goes, nearest
// in Drafts.svelte. The webview gives a rect for each piece of a line, a
// run of words, a tag, the space at its end, and pieces that touch or
// overlap would show their seams in a wash.

export type Line = { left: number; right: number; top: number; bottom: number };

// linesOf is one box for each line, over all of its pieces, in the order
// they come. A piece with no width, a line's break, is no line. Where
// words start a line that broke before them, WebKit's first rect of them
// is such a piece, at the end of the line before, and what was placed by
// it lay over the words, as Tim found on 22 December 2026. So nothing goes
// by the first rect itself, only where the words have no other.
export function linesOf(rects: Iterable<Line>): Line[] {
  const out: Line[] = [];
  for (const { left, right, top, bottom } of rects) {
    if (right - left < 1) continue;
    const line = out.at(-1);
    if (line && Math.abs(line.top - top) < 4) {
      line.left = Math.min(line.left, left);
      line.right = Math.max(line.right, right);
    } else out.push({ left, right, top, bottom });
  }
  return out;
}

// apart is lines each reaching over px above and under itself, but never
// into the next, so a see-through wash is as strong between two lines as
// on them.
export function apart(lines: Line[], over: number): Line[] {
  return lines.map((l, i) => {
    const next = lines[i + 1];
    const bottom = l.bottom + over;
    return { ...l, top: l.top - over, bottom: next ? Math.min(bottom, next.top - over) : bottom };
  });
}
