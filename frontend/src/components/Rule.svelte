<script lang="ts">
  import { untrack } from "svelte";
  import { onFrame } from "../lib/frames";
  import { follow, gone, leaving, moving, reach } from "../lib/rule";
  import { advance, place, strokes } from "../lib/strokes";

  // Work in hand along the foot of the button it was started from: the
  // spec's 2 px rule, as the Controls and motion artboard draws it,
  // docs/mockups/motion.py. Its line is .rule-line in app.css, in the
  // .rule-frame that clips it to the corners of what holds it, the one
  // RunDown draws time on too.
  //
  //   waiting  fraction -1: five strokes of ink travel round a loop the
  //            rule is a window onto, see lib/strokes.ts
  //   in line  held, while the work waits its turn behind other work:
  //            still dashes in place of the strokes, nothing moving, the
  //            ring of a story's mark in line laid along the foot, as
  //            Tim chose on 17 December 2026. They come and go as the
  //            strokes do.
  //   working  fraction from 0 to 1: what is done starts at the rule's
  //            head, so begun work shows at once, see reach in
  //            lib/rule.ts, and grows only when work
  //            lands, so in uneven steps, with a hard edge, and a second
  //            set of strokes swings inside what is done, never ahead of
  //            it
  //   full     fraction 1: what is done turns solid ink and drains off to
  //            the right, and then the rule is gone, says so with
  //            ondrained, and is back for the next work, see lib/rule.ts
  //
  // The strokes move on one frame loop for every rule on screen, and only
  // while they have something to do, see lib/frames.ts. Under Reduce
  // Motion there are no strokes and nothing glides or drains: what is done
  // stands where it is, and the words beside the rule carry the numbers.
  //
  // The rule comes and goes eased, found by Tim: its line fades in as its
  // strokes come in from the left, and when on turns false its strokes run
  // out to the right and the line fades late, and only then is the rule
  // off the page. A button that keeps its place after the work, like
  // Dictate, holds its rule with on, so the rule can run out in it. A
  // button that gives way to another, Download to Cancel, takes its rule
  // with it at once. So the rule never holds what holds it: a Svelte
  // transition that went out with the button kept the button on screen
  // beside the one that replaced it, found by Tim.
  let {
    fraction = -1,
    on = true,
    held = false,
    ondrained,
  }: {
    fraction?: number;
    on?: boolean;
    held?: boolean;
    ondrained?: () => void;
  } = $props();

  const still = typeof matchMedia !== "undefined" && matchMedia("(prefers-reduced-motion: reduce)").matches;
  const see = follow();
  const shown = $derived(see(fraction, on));

  // How a lap comes in, found by Tim: the strokes that waited run off to
  // the right, then what is done slides in from nothing to where the work
  // stands, never past it, and only then follows the work. Changing
  // straight from one to the other looked like a stutter.
  //
  // The lap whose waiting strokes have left, the lap whose done part has
  // been drawn once at nothing, so it has a start to slide in from, the
  // lap whose slide in has ended, and the lap that drained.
  let leftLap = $state(-1);
  let armedLap = $state(-1);
  let settledLap = $state(-1);
  let drainedLap = $state(-1);
  const away = $derived(gone(shown, drainedLap));
  const going = $derived(leaving(shown, leftLap, still));
  const width = $derived(armedLap === shown.lap ? reach(shown.share) : "0%");
  const entering = $derived(settledLap !== shown.lap);
  // A lap that comes up full slides in first and then drains.
  const draining = $derived(shown.phase === "full" && (still || settledLap === shown.lap));
  // Whether the rule has run out since on turned false. A rule that
  // starts off has nothing to run out.
  let shut = $state(untrack(() => !on));
  $effect.pre(() => {
    if (on) shut = false;
    else if (still) shut = true;
  });
  const ending = $derived(!on && !shut);
  // Whether the waiting shows as still dashes: set while the work waits,
  // and kept as it comes out of waiting, so the dashes are what runs
  // out. Still dashes move nothing, so the frame loop rests while they
  // show.
  let dashes = $state(untrack(() => held));
  $effect.pre(() => {
    if (shown.phase === "waiting") dashes = held;
  });
  const runs = $derived((on || ending) && !(dashes && shown.phase === "waiting") && (moving(shown, drainedLap, still) || going || ending));

  // The done part is drawn once at nothing before it is told where the
  // work stands, by reading its style, so it slides in from the left. A
  // part drawn at its place in the frame it came would start no
  // transition.
  function arm(node: HTMLElement) {
    void getComputedStyle(node).width;
    untrack(() => (armedLap = shown.lap));
  }

  // What the handlers below need to know, kept apart from the rule's
  // state. A move can end while the rule runs out with what held it, and
  // after it is gone, when its state is no longer to be read, see
  // INTERFACE.md.
  const seen = { lap: 0, going: false, entering: true, draining: false, on: true };
  $effect.pre(() => {
    Object.assign(seen, { lap: shown.lap, going, entering, draining, on });
  });

  function faded(e: TransitionEvent & { currentTarget: HTMLElement }) {
    if (e.target === e.currentTarget && e.propertyName === "opacity" && !seen.on) shut = true;
  }

  function left(e: TransitionEvent & { currentTarget: HTMLElement }) {
    if (e.target === e.currentTarget && seen.going) leftLap = seen.lap;
  }

  function moved(e: TransitionEvent & { currentTarget: HTMLElement }) {
    if (e.target !== e.currentTarget) return;
    if (e.propertyName === "width" && seen.entering) settledLap = seen.lap;
    if (e.propertyName === "transform" && seen.draining) drained();
  }

  function drained() {
    drainedLap = seen.lap;
    ondrained?.();
  }

  // Full under Reduce Motion: nothing drains, so it is gone at once.
  $effect(() => {
    if (still && shown.phase === "full" && drainedLap !== shown.lap) untrack(drained);
  });

  // The strokes on show, moved on the one frame loop for as long as they
  // have something to do. This runs again only when that changes, never
  // with every report of the work, see CLAUDE.md.
  const ahead = strokes(0);
  const inside = strokes(17);
  const aheadEls: HTMLElement[] = [];
  const insideEls: HTMLElement[] = [];
  let start = -1;
  let last = -1;
  // Which strokes move, kept apart from the rule's state, because the
  // frame loop goes on while the rule runs out with what held it, and its
  // state is then no longer to be read.
  let waitingNow = true;
  $effect.pre(() => {
    waitingNow = shown.phase === "waiting" || going || ending;
  });
  $effect(() => {
    if (!runs) return;
    last = -1;
    return onFrame((now) => {
      if (start < 0) start = now;
      if (last < 0) last = now;
      const [set, els] = waitingNow ? [ahead, aheadEls] : [inside, insideEls];
      advance(set, now - last, now - start, Math.random);
      last = now;
      for (const [i, k] of set.strokes.entries()) {
        const el = els[i];
        if (!el) continue;
        const { left, width } = place(k);
        el.style.left = `${left.toFixed(2)}%`;
        el.style.width = `${width.toFixed(2)}%`;
      }
    });
  });
</script>

{#if !away && (on || !shut)}
  <span
    class="rule-frame"
    class:ending
    aria-hidden="true"
    ontransitionend={faded}
    ontransitioncancel={faded}
    ><span class="rule-line">
    {#if shown.phase === "waiting" || going}
      {#if dashes}
        <span class="ahead dashes" class:going={going || ending} ontransitionend={left} ontransitioncancel={left}></span>
      {:else if !still}
        <span class="ahead" class:going={going || ending} ontransitionend={left} ontransitioncancel={left}>
          {#each { length: 5 }, i (i)}<span class="stroke" bind:this={aheadEls[i]}></span>{/each}
        </span>
      {/if}
    {:else}
      {#key shown.lap}
        <span
          class="done"
          class:entering
          class:full={draining}
          style="width: {width}"
          {@attach arm}
          ontransitionend={moved}
          ontransitioncancel={moved}
        >
          {#if !still}
            {#each { length: 5 }, i (i)}<span class="stroke" bind:this={insideEls[i]}></span>{/each}
          {/if}
        </span>
      {/key}
    {/if}
  </span></span>
{/if}

<style>
  .stroke {
    position: absolute;
    top: 0;
    height: 2px;
    border-radius: 1px;
    background: var(--text);
    transition: opacity 700ms ease;
  }

  .done {
    position: absolute;
    left: 0;
    top: 0;
    height: 2px;
    overflow: hidden;
    background: var(--done);
    transition:
      width 560ms cubic-bezier(0.2, 0, 0, 1),
      transform 700ms cubic-bezier(0.6, 0, 0.4, 1),
      background-color 300ms ease;
  }

  /* The line fades in as the rule comes, and when the work is over it
     stays nearly whole while the strokes run out, and fades late. */
  .rule-frame {
    transition: opacity 240ms cubic-bezier(0.2, 0, 0, 1);
  }

  @starting-style {
    .rule-frame {
      opacity: 0;
    }
  }

  .rule-frame.ending {
    opacity: 0;
    transition: opacity 320ms cubic-bezier(0.7, 0, 0.85, 0);
  }

  /* The strokes that wait come in from the left, quick and then slowing,
     and run out to the right, slow and then quicker, as work comes out of
     waiting or as it ends. */
  .ahead {
    position: absolute;
    inset: 0;
    transition: transform 360ms cubic-bezier(0.2, 0, 0, 1);
  }

  @starting-style {
    .ahead {
      transform: translateX(-100%);
    }
  }

  .ahead.going {
    transform: translateX(100%);
    transition: transform 320ms cubic-bezier(0.5, 0, 0.9, 0.5);
  }

  /* In line: dashes of ink, 4 px on and 4 px off, standing still. */
  .dashes {
    background: repeating-linear-gradient(to right, var(--text) 0 4px, transparent 4px 8px);
  }

  @media (prefers-reduced-motion: reduce) {
    .ahead {
      transition: none;
    }
  }

  /* What is done slides in from nothing, quick and then slowing, and
     stops where the work stands. It never goes past it and comes back:
     a bounce past it read as work going backwards, found by Tim. Then it
     follows the work as above. */
  .done.entering {
    transition:
      width 480ms cubic-bezier(0.2, 0, 0, 1),
      transform 700ms cubic-bezier(0.6, 0, 0.4, 1),
      background-color 300ms ease;
  }

  .done.full {
    background: var(--text);
    transform: translateX(100%);
  }

  .done.full .stroke {
    opacity: 0;
  }
</style>
