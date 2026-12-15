<script lang="ts" module>
  // Every mark starts its strokes from a seed of its own, so the rows
  // drafted at once never move alike.
  let seeds = 0;
  // Read once for every mark, as Rule reads it.
  const still = typeof matchMedia !== "undefined" && matchMedia("(prefers-reduced-motion: reduce)").matches;
</script>

<script lang="ts">
  import { untrack } from "svelte";
  import { onFrame } from "../lib/frames";
  import { inView } from "../lib/inview";
  import { dashes, leave, left, next, ring, turn, type Phase, type Ring } from "../lib/ring";

  // How a story stands, first on its row on Today, as Reminders puts its
  // check, picked by Tim on the canvas of the story rows, 12 December
  // 2026.
  //
  //   not done   a disc tinted the green of what is settled, with no
  //              edge, Tim's pick, 13 December 2026
  //   done       the disc in the full green grows in, and its tick draws
  //   working    the strokes of the rule run round the ring while the
  //              language model judges, simulates or drafts the story,
  //              see lib/ring.ts, and when its turn is over they run off
  //              at the top, the ring fills once and gives a little
  //              bounce as it fades, and the mark is back at rest
  //
  // The strokes move on the one frame loop, see lib/frames.ts, and only
  // while there are strokes to move, so a list at rest runs nothing. Under
  // Reduce Motion no stroke runs and nothing grows or bounces: a working
  // mark has its edge in the full green, and Done stands at once.
  //
  // The disc is green, and blue for a story told from a dashboard's
  // numbers, data, Tim's pick of 12 December 2026: the one colour set on
  // --mark, so every state of the mark changes with it.
  // What the mark says to a screen reader comes from where it stands,
  // Today's to word. It shows no hover text, see No hover text in
  // CLAUDE.md.
  //
  // Bare is the ring alone, with no disc and no tick, so it shows only
  // while work runs, on a tab of Today whose stories are worked on, as
  // Tim asked on 15 December 2026.
  let { done, busy, data = false, label, bare = false }: { done: boolean; busy: boolean; data?: boolean; label: string; bare?: boolean } = $props();

  // Where the mark stands, see next in lib/ring.ts, and what the frame
  // loop and the end of the bounce know, kept apart from the props, since
  // both run outside an effect.
  let phase = $state<Phase>("rest");
  let r: Ring | null = null;
  let busyNow = false;

  // Moves to the phase that follows, and does what entering it takes: a
  // new set of strokes for waiting, the strokes sent off for leaving.
  function go(left: boolean, ended: boolean) {
    const to = next(phase, { busy: busyNow, still, seen: seenNow, left, ended });
    if (to === phase) return;
    if (to === "waiting") r = ring(seeds++ % 23);
    else if (to === "leaving") leave(r!, performance.now() / 1000);
    else r = null;
    phase = to;
  }

  // Whether the mark is on screen, see lib/inview.ts. A mark out of
  // sight moves no stroke, see next in lib/ring.ts, so only the marks in
  // view cost a frame.
  let seen = $state(true);
  let seenNow = true;
  const watch = (node: HTMLElement) => inView(node, (v) => (seen = v));

  $effect.pre(() => {
    busyNow = busy;
    seenNow = seen;
    untrack(() => go(false, false));
  });

  const runs = $derived(!still && seen && (phase === "waiting" || phase === "leaving"));
  const els: SVGCircleElement[] = [];
  $effect(() => {
    if (!runs) return;
    // Strokes that stood while the mark was out of sight go on from
    // where they stood, with no leap for the time away.
    if (r) r.last = -1;
    return onFrame((now) => {
      const at = r;
      if (!at) return;
      turn(at, now, Math.random);
      for (const [i, d] of dashes(at).entries()) {
        const el = els[i];
        if (!el) continue;
        if (!d) {
          el.style.opacity = "0";
          continue;
        }
        el.style.opacity = "1";
        el.style.strokeDasharray = `${d.length.toFixed(2)} ${(100 - d.length).toFixed(2)}`;
        el.style.strokeDashoffset = (-d.from).toFixed(2);
      }
      if (left(at)) go(true, false);
    });
  });

  // The bounce has ended, or was cut short: the mark goes on. The events
  // of the fill inside bubble up here too, and are not the bounce.
  function settled(e: AnimationEvent) {
    if (e.target === e.currentTarget && phase === "finishing") go(false, true);
  }

  // The end of the bounce, and its cancel, which Svelte's events lack.
  function ends(node: HTMLElement) {
    node.addEventListener("animationend", settled);
    node.addEventListener("animationcancel", settled);
    return () => {
      node.removeEventListener("animationend", settled);
      node.removeEventListener("animationcancel", settled);
    };
  }

  // Done shows at rest, and while the ring fills, so a story marked done
  // then shows it at once.
  const shows = $derived(done && (phase === "rest" || phase === "finishing"));
</script>

<!-- The bounce is on the mark itself, an element of the page, whose
     animation events every webview sends. -->
<span
  class="mark"
  class:done={shows}
  class:data
  class:working={phase !== "rest"}
  class:bounce={phase === "finishing"}
  class:bare
  role={label ? "img" : undefined}
  aria-label={label || undefined}
  {@attach ends}
  {@attach watch}
>
  <svg width="18" height="18" viewBox="0 0 18 18" aria-hidden="true">
    <g>
      <circle cx="9" cy="9" r="8" class="wash" class:off={shows} />
      <g transform="rotate(-90 9 9)">
        <circle cx="9" cy="9" r="7.35" pathLength="100" class="ring" />
        {#if phase === "waiting" || phase === "leaving"}
          {#each { length: 3 }, i (i)}<circle cx="9" cy="9" r="7.35" pathLength="100" class="stroke" bind:this={els[i]} />{/each}
        {:else if phase === "finishing"}
          <circle cx="9" cy="9" r="7.35" pathLength="100" class="fill" />
        {/if}
      </g>
      <circle cx="9" cy="9" r="8" class="disc" class:off={!shows} />
      <path d="M5.2 9.3l2.4 2.4 5-5.2" class="tick" class:off={!shows} />
    </g>
  </svg>
</span>

<style>
  .mark {
    --mark: var(--ok);
  }

  .mark.data {
    --mark: var(--data);
  }

  svg {
    display: block;
    overflow: visible;
  }

  .wash {
    fill: color-mix(in srgb, var(--mark) var(--disc), transparent);
    transition: opacity 200ms ease;
  }

  /* The ring alone: no disc, no tick, and the ink of the words beside
     it. */
  .mark.bare {
    --mark: var(--text);
  }

  .bare .wash,
  .bare .disc,
  .bare .tick {
    display: none;
  }

  /* An edge only shows under Reduce Motion, on a mark that works. The
     strokes, the fill and that edge are one width, and end where the
     disc ends. */
  .ring {
    fill: none;
    stroke: var(--mark);
    stroke-width: 1.3;
    opacity: 0;
  }

  .stroke {
    fill: none;
    stroke: var(--mark);
    stroke-width: 1.3;
    opacity: 0;
  }

  /* Done grows in and its tick draws after it, quick and then slowing.
     Taken back, both go quicker than they came. */
  .disc {
    fill: var(--mark);
    transform-origin: 9px 9px;
    transition:
      transform 220ms cubic-bezier(0.2, 0.8, 0.2, 1),
      opacity 120ms ease;
  }

  .disc.off {
    opacity: 0;
    transform: scale(0.4);
    transition:
      transform 120ms ease-in,
      opacity 120ms ease-in;
  }

  .tick {
    fill: none;
    stroke: var(--on-ink);
    stroke-width: 1.7;
    stroke-linecap: round;
    stroke-linejoin: round;
    stroke-dasharray: 14;
    stroke-dashoffset: 0;
    transition: stroke-dashoffset 220ms cubic-bezier(0.2, 0.8, 0.2, 1) 140ms;
  }

  .tick.off {
    stroke-dashoffset: 14;
    transition: stroke-dashoffset 120ms ease-in;
  }

  .wash.off {
    opacity: 0;
  }

  /* The drafts are in: the ring fills once from the top, then the whole
     mark grows a little, shrinks back past its size and settles, while
     the filled ring fades into the disc at rest. */
  .fill {
    fill: none;
    stroke: var(--mark);
    stroke-width: 1.3;
    stroke-dasharray: 100 100;
    animation: fill 360ms cubic-bezier(0.3, 0, 0.2, 1) both, fade 420ms ease-out 400ms both;
  }

  @keyframes fill {
    from {
      stroke-dashoffset: 100;
    }
    to {
      stroke-dashoffset: 0;
    }
  }

  @keyframes fade {
    to {
      opacity: 0;
    }
  }

  .mark.bounce {
    animation: bounce 520ms cubic-bezier(0.3, 0, 0.3, 1) 340ms both;
  }

  @keyframes bounce {
    0% {
      transform: scale(1);
    }
    40% {
      transform: scale(1.22);
    }
    70% {
      transform: scale(0.94);
    }
    100% {
      transform: scale(1);
    }
  }

  /* Under Reduce Motion nothing grows, draws or bounces. A mark that
     works shows an edge in the full green, and its name says what the
     model does, Judging, Simulating or Drafting. */
  @media (prefers-reduced-motion: reduce) {
    .disc,
    .disc.off,
    .tick,
    .tick.off,
    .wash,
    .ring {
      transition: none;
    }

    .mark.working .ring {
      opacity: 1;
    }
  }
</style>
