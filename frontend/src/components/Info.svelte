<script lang="ts">
  // A small mark that explains one thing when you want it explained. The
  // workspace says what a control is for here, instead of keeping a line of
  // help on screen at all times.
  import type { Snippet } from "svelte";
  import Bubble from "./Bubble.svelte";
  import Icon from "./Icon.svelte";

  let {
    label,
    side = "left",
    found = false,
    children,
  }: {
    label: string;
    // A search in Settings found what was typed in the words behind it,
    // so the mark stands out until the search changes.
    found?: boolean;
    // Which side of the mark the bubble grows from, so it stays on screen.
    side?: "left" | "right";
    children: Snippet;
  } = $props();

  let open = $state(false);
  let nearMark = $state(false);
  let nearBubble = $state(false);
  let root = $state<HTMLSpanElement>();
  let bubble = $state<HTMLSpanElement>();
  const shown = $derived(open || nearMark || nearBubble);

  // Opened by a click, it stays until you click somewhere else or press
  // Escape. The text inside can be read and copied for as long as it does,
  // so a click in the bubble is not a click somewhere else. Escape takes the
  // bubble alone, so it is heard before the page, which would close the
  // story or clear the search with the same press. It closes with the
  // pointer still on the mark too, and opens again once the pointer has left
  // and come back. A press something else took leaves it open.
  $effect(() => {
    if (!open) return;
    const away = (event: PointerEvent) => {
      const on = event.target as Node;
      if (!root?.contains(on) && !bubble?.contains(on)) open = false;
    };
    const key = (event: KeyboardEvent) => {
      if (event.key !== "Escape" || event.defaultPrevented) return;
      open = nearMark = nearBubble = false;
      event.preventDefault();
    };
    window.addEventListener("pointerdown", away);
    window.addEventListener("keydown", key, true);
    return () => {
      window.removeEventListener("pointerdown", away);
      window.removeEventListener("keydown", key, true);
    };
  });
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<span
  class="info"
  bind:this={root}
  onpointerenter={() => (nearMark = true)}
  onpointerleave={() => (nearMark = false)}
>
  <button class={["mark", { found }]} aria-label={label} aria-expanded={shown} onclick={() => (open = !open)}>
    <Icon name="info" size={15} />
  </button>
</span>
{#if shown && root}
  <Bubble {root} {side} bind:node={bubble} onnear={(near) => (nearBubble = near)}>{@render children()}</Bubble>
{/if}

<style>
  /* Exactly as tall as the mark in it, rather than as tall as the line of
     text it stands in. A box of 23 and a third pixels centred in a row
     puts the mark between two pixels, and a mark between two pixels is
     painted in one place while it fades and another once it is there. */
  .info {
    position: relative;
    display: inline-flex;
    align-items: center;
    height: 20px;
  }

  /* The icon is 15 pixels in a box of 20, so centred it stood 2.5 pixels
     in, between two pixels. The browser paints an icon from a whole
     pixel, so it showed half a pixel lower and half a pixel further right
     than it was laid out, and Tim saw the mark in the corner of an
     area a pixel further from the top than from the side. So it stands on whole pixels, 3 in from
     the top and 3 in from the right, as far from either edge of the
     corner it explains. Up and down that is where it was painted before. */
  .mark {
    display: flex;
    align-items: flex-start;
    justify-content: flex-start;
    width: 20px;
    height: 20px;
    padding: 3px 3px 2px 2px;
    border: none;
    border-radius: 50%;
    background: transparent;
    color: var(--muted);
  }

  .mark:hover:not(:disabled),
  .info:hover .mark {
    background: transparent;
    color: var(--text);
  }

  /* The colour a search marks what it found with, see Marked.svelte. */
  .mark.found,
  .mark.found:hover:not(:disabled),
  .info:hover .mark.found {
    background: var(--found);
    color: var(--on-found);
  }
</style>
