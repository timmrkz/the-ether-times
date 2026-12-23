<script lang="ts" module>
  // Every mark starts its strokes from a seed of its own, so the rows
  // drafted at once never move alike.
  let seeds = 0;
  // Read once for every mark, as Rule reads it.
  const still = typeof matchMedia !== "undefined" && matchMedia("(prefers-reduced-motion: reduce)").matches;
</script>

<script lang="ts">
  import { untrack } from "svelte";
  import Icon from "./Icon.svelte";
  import { onFrame } from "../lib/frames";
  import { inView } from "../lib/inview";
  import type { MarkAct } from "../lib/today";
  import { dashes, leave, left, next, reachOf, ring, turn, within, type Phase, type Ring } from "../lib/ring";

  // How a story stands, first on its row on Today, as Reminders puts its
  // check, picked by Tim on the canvas of the story rows, 12 December
  // 2026.
  //
  //   not done   a disc tinted in the mark's colour, with no edge, Tim's
  //              pick, 13 December 2026, brighter since 22 December
  //   done       the disc in the full colour grows in, and its tick draws
  //   working    the strokes of the rule run round the ring while the
  //              language model judges or drafts the story,
  //              see lib/ring.ts, and when its turn is over they run off
  //              at the top, the ring fills once and gives a little
  //              bounce as it fades, and the mark is back at rest
  //
  // The strokes move on the one frame loop, see lib/frames.ts, and only
  // while there are strokes to move, so a list at rest runs nothing. Under
  // Reduce Motion no stroke runs and nothing grows or bounces: a working
  // mark has its edge in the full colour, and Done stands at once.
  //
  // The mark wears the colour of where its story came from, --kind, which
  // app.css sets on the row: green for news, blue for a dashboard's
  // numbers, magenta for a post Tim bookmarked on X. It is the one colour
  // set on --mark, so every state of the mark changes with it.
  // What the mark says to a screen reader comes from where it stands,
  // Today's to word. It shows no hover text, see No hover text in
  // CLAUDE.md.
  //
  // Bare is the ring alone, with no disc and no tick, so it shows only
  // while work runs, on a tab of Today whose stories are worked on, as
  // Tim asked on 15 December 2026.
  //
  // As Tim chose on the canvas of the work queue, 17 December 2026:
  //
  //   in line    place, from 1 for the next, as a numeral inside a ring
  //              of eight still dashes, for a story waiting its turn of
  //              research behind another. Nothing moves.
  //   how far    fraction, from 0 to 1 once the turn knows it, fills the
  //              ring from the top in the lighter colour, and the strokes
  //              run only inside what is filled, as they run inside the
  //              rule's done part, -1 while not known
  //   before     a small dot in the middle of a mark at rest: research
  //              ran on the story, and what it found is in use
  //
  // Pressed, the mark of a row starts the story's research or stops the
  // work on it, does, as Tim asked on 23 December 2026, see markAct in
  // lib/today.ts. An empty round is what a list of things to do marks
  // done with, so under the hand it shows what it does: the flask of the
  // pane's Research, or in its ring the square an app coming from the App
  // Store is stopped with. A press on it is the row's, see Today: it is
  // no button of its own, as the icon at the row's end is none.
  //
  // The tick and the dot wear the ground of the card's rows, --ink-1, as
  // if cut out of the disc, light in light and dark in dark, as Tim asked
  // on 22 December 2026.
  let {
    done,
    busy,
    label,
    bare = false,
    place = 0,
    fraction = -1,
    before = false,
    does,
  }: { done: boolean; busy: boolean; label: string; bare?: boolean; place?: number; fraction?: number; before?: boolean; does?: () => MarkAct } = $props();

  // Whether the hand has been on the mark. What a press does is asked and
  // drawn only once it has, so a list of hundreds opens at once, and it
  // shows while the hand is on it, which the stylesheet says.
  let met = $state(false);
  const act = $derived(met && does ? does() : "");

  // Where the mark stands, see next in lib/ring.ts, and what the frame
  // loop and the end of the bounce know, kept apart from the props, since
  // both run outside an effect.
  let phase = $state<Phase>("rest");
  let r: Ring | null = null;
  let busyNow = false;
  let placeNow = 0;
  // How far round the fill of this turn reaches, -1 while not known. It
  // keeps the last share it was given until the mark is back at rest,
  // so the fill stays while the strokes leave and never runs back.
  let fill = $state(-1);
  let fillNow = -1;

  // Moves to the phase that follows, and does what entering it takes: a
  // new set of strokes for waiting, the strokes sent off for leaving.
  // A story found to wait in line goes straight back to rest, with no
  // fill and no bounce, since no work on it ended: its research was
  // pressed and heard to wait a moment later.
  function go(left: boolean, ended: boolean) {
    const to = placeNow > 0 ? "rest" : next(phase, { busy: busyNow, still, seen: seenNow, left, ended });
    if (to === phase) return;
    if (to === "waiting") r = ring(seeds++ % 23);
    else if (to === "leaving") leave(r!, performance.now() / 1000);
    else r = null;
    if (to === "rest" || (to === "waiting" && phase !== "leaving")) fill = fillNow = -1;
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
    placeNow = place;
    const f = fraction;
    untrack(() => {
      go(false, false);
      if (busy && f >= 0 && phase !== "rest") fill = fillNow = Math.max(fillNow, reachOf(f));
    });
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
      for (const [i, whole] of dashes(at).entries()) {
        const d = fillNow >= 0 ? within(whole, fillNow) : whole;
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
  // In line shows while the story waits and nothing else runs on it.
  const waits = $derived(place > 0 && phase === "rest");
  const dot = $derived(before && !waits && !shows && phase === "rest");
  // Under the strokes and the place in line the disc is faint, so they
  // read on it.
  const faint = $derived(waits || phase === "waiting" || phase === "leaving");
</script>

<!-- The bounce is on the mark itself, an element of the page, whose
     animation events every webview sends. -->
<span
  class="mark"
  class:done={shows}
  class:working={phase !== "rest"}
  class:bounce={phase === "finishing"}
  class:bare
  class:waits
  class:filled={fill >= 0}
  class:takes={!!does}
  class:starts={act === "start"}
  class:stops={act === "stop"}
  data-log={act === "start" ? "Research" : act === "stop" ? "Stop" : undefined}
  onpointerover={() => (met = true)}
  role={label ? "img" : undefined}
  aria-label={label || undefined}
  {@attach ends}
  {@attach watch}
>
  <svg width="18" height="18" viewBox="0 0 18 18" aria-hidden="true">
    <circle cx="9" cy="9" r="8" class="wash" class:faint class:off={shows} />
    <!-- What only a mark at work or in line has is not there at rest, so
         a list of hundreds of rows opens at once. -->
    {#if waits || phase !== "rest"}
      <g transform="rotate(-90 9 9)">
        <circle cx="9" cy="9" r="7.35" pathLength="100" class="ring" />
        {#if waits}
          <circle cx="9" cy="9" r="7.35" pathLength="100" class="line" />
        {/if}
        {#if fill >= 0 && phase !== "rest"}
          <circle cx="9" cy="9" r="7.35" pathLength="100" class="track" />
          <circle cx="9" cy="9" r="7.35" pathLength="100" class="reach" style:stroke-dasharray="{fill.toFixed(2)} 100" />
        {/if}
        {#if phase === "waiting" || phase === "leaving"}
          {#each { length: 3 }, i (i)}<circle cx="9" cy="9" r="7.35" pathLength="100" class="stroke" bind:this={els[i]} />{/each}
        {:else if phase === "finishing"}
          <circle cx="9" cy="9" r="7.35" pathLength="100" class="fill" />
        {/if}
      </g>
    {/if}
    <!-- One look at all three, so a mark at rest that no hand was on
         costs a long list no more than it did. -->
    {#if waits || dot || act}
      {#if waits}
        <text x="9" y="12.6" class="place" class:two={place > 9}>{place}</text>
      {:else if dot}
        <circle cx="9" cy="9" r="1.9" class="dot" />
      {/if}
      {#if act === "start"}
        <g class="does" transform="translate(3 3)"><Icon name="research" size={12} /></g>
      {:else if act === "stop"}
        <rect x="6" y="6" width="6" height="6" rx="1" class="does" />
      {/if}
    {/if}
    <circle cx="9" cy="9" r="8" class="disc" class:off={!shows} />
    <path d="M5.2 9.3l2.4 2.4 5-5.2" class="tick" class:off={!shows} />
  </svg>
</span>

<style>
  .mark {
    --mark: var(--kind, var(--news));
  }

  svg {
    display: block;
    overflow: visible;
  }

  .wash {
    fill: color-mix(in srgb, var(--mark) var(--disc), transparent);
    transition:
      opacity 200ms ease,
      fill 200ms ease;
  }

  .wash.faint {
    fill: color-mix(in srgb, var(--mark) var(--disc-faint), transparent);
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

  /* In line: eight still dashes, 1 px, round the place, each centred on
     its eighth of the ring, AR2 on the canvas. */
  .line {
    fill: none;
    stroke: var(--mark);
    stroke-width: 1;
    stroke-dasharray: 5.25 7.25;
    stroke-dashoffset: 2.625;
  }

  /* The place, halfway between the muted ink and the text, AQ4, two
     digits a size smaller so they fit the ring. */
  .place {
    font-family: Inter, sans-serif;
    font-size: 10px;
    font-weight: 500;
    font-variant-numeric: tabular-nums;
    fill: color-mix(in srgb, var(--muted) 50%, var(--text));
    text-anchor: middle;
  }

  .place.two {
    font-size: 8px;
    letter-spacing: -0.02em;
    transform: translateY(-0.6px);
  }

  .dot {
    fill: var(--ink-1);
  }

  /* How far the turn came: what is not done yet faint, what is done the
     lighter colour, and the strokes in ink inside it, as the rule's run
     in its done part, so they read against it, found by Tim. The
     fill eases forward as the turn tells it. */
  .track {
    fill: none;
    stroke: color-mix(in srgb, var(--mark) 22%, transparent);
    stroke-width: 1.3;
  }

  .filled .stroke {
    stroke: var(--text);
  }

  .reach {
    fill: none;
    stroke: color-mix(in srgb, var(--mark) 55%, transparent);
    stroke-width: 1.3;
    transition: stroke-dasharray 400ms cubic-bezier(0.2, 0.8, 0.2, 1);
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
    stroke: var(--ink-1);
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

  /* A mark that takes a press is a round of 30 px, which takes no more of
     the row than its 24 px, and has the faint round under the hand that
     the icon at the row's end has, see Kind.svelte. */
  .mark.takes {
    box-sizing: border-box;
    width: 30px;
    height: 30px;
    margin: -6px -3px;
    border-radius: 50%;
  }

  .mark.starts:hover,
  .mark.stops:hover {
    background: var(--lift);
  }

  .does {
    display: none;
    color: var(--ink-1);
    fill: var(--mark);
  }

  .mark:hover .does {
    display: inline;
  }

  /* The flask is cut out of the disc in its full colour, as the tick is. */
  .starts:hover .wash {
    fill: var(--mark);
  }

  .starts:hover .dot,
  .stops:hover .place {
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

  /* The fill of the turn fades with the full ring over it. */
  .mark.bounce .track,
  .mark.bounce .reach {
    animation: fade 420ms ease-out 400ms both;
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
     works shows an edge in the full colour, and its name says what the
     model does, Judging or Drafting. */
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

    .mark.filled .ring {
      opacity: 0;
    }

    .reach {
      transition: none;
    }
  }
</style>
