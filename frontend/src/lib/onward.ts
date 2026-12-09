// How a mark of work in hand follows its share, see Ring and Rule. How far
// work has come only ever goes forward, so what is done only ever grows.

// laps gives a counter of marks for one place that shows work: the number
// stays while the share holds or grows, and goes up when the share falls,
// which is work starting over, a step after the one before. A new number
// is a new fill standing where the share is, never the old one sliding
// back. No share, -1, is no fill, and what follows it starts afresh.
export function laps(): (fraction: number) => number {
  let last = -1;
  let lap = 0;
  return (fraction) => {
    if (fraction >= 0 && fraction < last) lap++;
    last = fraction;
    return lap;
  };
}
