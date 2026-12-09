<script lang="ts">
  import { onMount } from "svelte";
  import { onFrame } from "../lib/frames";
  import { laps } from "../lib/onward";
  import { advance, place, strokes } from "../lib/strokes";

  // Work in hand along the foot of the row or card it belongs to: the
  // spec's 2 px rule, as the Controls and motion artboard draws it,
  // docs/mockups/motion.py.
  //
  //   waiting  fraction -1: five strokes of ink travel round a loop the
  //            rule is a window onto, see lib/strokes.ts
  //   working  fraction from 0 to 1: what is done grows only when work
  //            lands, so in uneven steps, with a hard edge, and a second
  //            set of strokes swings inside what is done, never ahead of
  //            it
  //   done     fraction 1: what is done turns solid ink and drains off to
  //            the right, and then the rule is gone, and says so with
  //            ondrained
  //
  // The strokes move on one frame loop for every rule on screen, started
  // here in onMount, see lib/frames.ts. Under Reduce Motion there are no
  // strokes and nothing glides or drains: what is done stands where it
  // is, and the words beside the rule carry the numbers.
  let {
    fraction = -1,
    ondrained,
  }: {
    fraction?: number;
    ondrained?: () => void;
  } = $props();

  const next = laps();
  const lap = $derived(next(fraction));
  const full = $derived(fraction >= 1);
  const share = $derived(Math.min(Math.max(fraction, 0), 1));

  let still = $state(false);
  let gone = $state(false);
  // A rule that comes up full still drains, from the frame after the
  // first.
  let drawn = $state(false);
  const draining = $derived(full && drawn);
  const waiting: HTMLElement[] = [];
  const inside: HTMLElement[] = [];

  onMount(() => {
    still = matchMedia("(prefers-reduced-motion: reduce)").matches;
    const first = requestAnimationFrame(() => (drawn = true));
    if (still) return () => cancelAnimationFrame(first);
    const ahead = strokes(0);
    const done = strokes(17);
    let start = -1;
    let last = 0;
    const stop = onFrame((now) => {
      if (start < 0) start = last = now;
      const t = now - start;
      // Only the strokes on show move: the ones ahead while waiting, the
      // ones inside what is done while working.
      const [set, els] = fraction < 0 ? [ahead, waiting] : [done, inside];
      advance(set, now - last, t, Math.random);
      last = now;
      for (const [i, k] of set.strokes.entries()) {
        const el = els[i];
        if (!el) continue;
        const { left, width } = place(k);
        el.style.left = `${left.toFixed(2)}%`;
        el.style.width = `${width.toFixed(2)}%`;
      }
    });
    return () => {
      cancelAnimationFrame(first);
      stop();
    };
  });

  // Full under Reduce Motion: nothing drains, so it is gone at once.
  $effect(() => {
    if (full && still && !gone) drained();
  });

  function drained() {
    gone = true;
    ondrained?.();
  }
</script>

{#if !gone}
  <span class="rule" aria-hidden="true">
    {#if fraction < 0}
      {#if !still}
        {#each { length: 5 }, i (i)}<span class="stroke" bind:this={waiting[i]}></span>{/each}
      {/if}
    {:else}
      {#key lap}
        <span
          class="done"
          class:full={draining}
          style="width: {share * 100}%"
          ontransitionend={(e) => {
            if (draining && e.propertyName === "transform") drained();
          }}
        >
          {#if !still}
            {#each { length: 5 }, i (i)}<span class="stroke" bind:this={inside[i]}></span>{/each}
          {/if}
        </span>
      {/key}
    {/if}
  </span>
{/if}

<style>
  /* Along the foot of what holds it, which is position: relative. */
  .rule {
    position: absolute;
    left: 0;
    right: 0;
    bottom: 0;
    height: 2px;
    background: var(--line);
    overflow: hidden;
    pointer-events: none;
  }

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

  .done.full {
    background: var(--text);
    transform: translateX(100%);
  }

  .done.full .stroke {
    opacity: 0;
  }
</style>
