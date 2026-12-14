// Whether a move of the pointer is the hand's. WebKit on a Mac hands on
// every mouse entered and exited that macOS sends as a move, and those
// moves land where the move before them did, so they move nothing. And
// while another app is in front the Mac's own windows do not answer the
// pointer, so a move then is not taken in at all. A move is the hand's
// when the app is in front and it lands somewhere else than the last one
// taken in. The movement a move reports cannot be relied on for it: the
// moves of Playwright's WebKit report none. The very first move is taken
// as it comes, since the pointer had no place before it to have moved
// from. What answers the pointer keeps a hand of its own, since a second
// reader of the same move would find it where the first left it.
export function hand(front: () => boolean = () => document.hasFocus()) {
  let last: [number, number] | undefined;
  return (e: { clientX: number; clientY: number }): boolean => {
    if (last && e.clientX === last[0] && e.clientY === last[1]) return false;
    if (!front()) return false;
    last = [e.clientX, e.clientY];
    return true;
  };
}
