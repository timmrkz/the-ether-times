// The keys of a row of runs, one of which Tab goes to: the arrows go from one to
// the next, and Home and End to the first and the last, as in every list of the
// Mac. The page hears which it is as the focus comes to it.
export function along(e: KeyboardEvent) {
  const run = e.currentTarget as HTMLElement;
  const runs = [...run.parentElement!.querySelectorAll<HTMLElement>("button")];
  const i = runs.indexOf(run);
  const to = { ArrowLeft: i - 1, ArrowRight: i + 1, Home: 0, End: runs.length - 1 }[e.key];
  if (to === undefined || e.metaKey || e.altKey || e.ctrlKey) return;
  e.preventDefault();
  runs[Math.min(runs.length - 1, Math.max(0, to))].focus();
}
