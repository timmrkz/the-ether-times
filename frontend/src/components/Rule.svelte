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
  let {
    fraction = -1,
    ondrained,
  }: {
    fraction?: number;
    ondrained?: () => void;
  } = $props();

  const still = typeof matchMedia !== "undefined" && matchMedia("(prefers-reduced-motion: reduce)").matches;
  const see = follow();
  const shown = $derived(see(fraction));

  // How a lap comes in, found by Tim: the strokes that waited run off to
  // the right, then what is done slides in from nothing to where the work
  // stands with a short bounce, and only then follows the work. Changing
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
  const width = $derived(armedLap === shown.lap ? reach(fraction) : "0%");
  const entering = $derived(settledLap !== shown.lap);
  // A lap that comes up full slides in first and then drains.
  const draining = $derived(shown.phase === "full" && (still || settledLap === shown.lap));
  const runs = $derived(moving(shown, drainedLap, still) || going);

  // The done part is drawn once at nothing before it is told where the
  // work stands, by reading its style, so it slides in from the left. A
  // part drawn at its place in the frame it came would start no
  // transition.
  function arm(node: HTMLElement) {
    void getComputedStyle(node).width;
    untrack(() => (armedLap = shown.lap));
  }

  // Each of these reads the rule's state, so it checks first that the
  // rule is still on the page: taking it off mid-move cancels the move
  // after the rule's state is gone, see INTERFACE.md.
  function left(e: TransitionEvent & { currentTarget: HTMLElement }) {
    if (e.target === e.currentTarget && e.currentTarget.isConnected && going) leftLap = shown.lap;
  }

  function moved(e: TransitionEvent & { currentTarget: HTMLElement }) {
    if (e.target !== e.currentTarget || !e.currentTarget.isConnected) return;
    if (e.propertyName === "width" && entering) settledLap = shown.lap;
    if (e.propertyName === "transform" && draining) drained();
  }

  function drained() {
    drainedLap = shown.lap;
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
  $effect(() => {
    if (!runs) return;
    last = -1;
    return onFrame((now) => {
      if (start < 0) start = now;
      if (last < 0) last = now;
      const waiting = untrack(() => shown.phase === "waiting" || going);
      const [set, els] = waiting ? [ahead, aheadEls] : [inside, insideEls];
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

{#if !away}
  <span class="rule-frame" aria-hidden="true"><span class="rule-line">
    {#if shown.phase === "waiting" || going}
      {#if !still}
        <span class="ahead" class:going ontransitionend={left} ontransitioncancel={left}>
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

  /* The strokes that waited, run off to the right as work comes out of
     waiting, quicker as they go. */
  .ahead {
    position: absolute;
    inset: 0;
  }

  .ahead.going {
    transform: translateX(100%);
    transition: transform 320ms cubic-bezier(0.5, 0, 0.9, 0.5);
  }

  /* What is done slides in from nothing with a short bounce past where
     the work stands, and then follows the work as above. */
  .done.entering {
    transition:
      width 480ms cubic-bezier(0.34, 1.56, 0.64, 1),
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
