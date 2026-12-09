// One frame loop for everything on screen that moves by itself, the
// strokes of every rule. Each frame calls every watcher with the time in
// seconds, and the loop stops when the last watcher leaves, so nothing
// runs while no rule is on screen. Started from onMount, see CLAUDE.md.
const watchers = new Set<(now: number) => void>();
let frame = 0;

function tick(ms: number) {
  frame = watchers.size > 0 ? requestAnimationFrame(tick) : 0;
  for (const w of watchers) w(ms / 1000);
}

export function onFrame(watch: (now: number) => void): () => void {
  watchers.add(watch);
  if (frame === 0) frame = requestAnimationFrame(tick);
  return () => {
    watchers.delete(watch);
    if (watchers.size === 0 && frame !== 0) {
      cancelAnimationFrame(frame);
      frame = 0;
    }
  };
}
