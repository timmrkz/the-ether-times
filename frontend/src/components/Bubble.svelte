<script lang="ts">
  // The app's one bubble of help, hung under what it explains: an info mark,
  // Info.svelte, or a tab the pointer rests on, Tabs.svelte. Who draws it says
  // when it is there. It is only in the page while it is up: hidden, it would
  // still count towards how tall the workspace is, and the workspace is meant to
  // fit the app without scrolling.
  import type { Snippet } from "svelte";
  import { placeBubble, widths, type Place } from "../lib/bubble";

  let {
    root,
    side = "left",
    node = $bindable(),
    onnear,
    children,
  }: {
    // What it hangs from, and which side of that it grows from.
    root: HTMLElement;
    side?: "left" | "right";
    node?: HTMLSpanElement;
    // Whether the pointer is on the bubble itself.
    onnear?: (near: boolean) => void;
    children: Snippet;
  } = $props();

  // The bubble hangs from the page itself rather than from the mark. An
  // info mark sits in the top right corner of the area it explains, and
  // those areas clip what is inside them, so a bubble that stayed there
  // would be cut off at the edge of a track only a few pixels tall. Out
  // here nothing can clip it and nothing can lie over it.
  function loose(node: HTMLElement) {
    document.body.appendChild(node);
    return {
      destroy() {
        node.remove();
      },
    };
  }

  // Where it goes is worked out in lib/bubble.ts: under the mark, over
  // it or beside it, the first that holds all of it, wider when a long
  // text fits nowhere at the narrow width. It stays out of sight until it
  // has been measured and put somewhere, so it never shows in the corner
  // of the app first.
  let at = $state<Place | null>(null);

  function place(node: HTMLElement): Place {
    return placeBubble(root.getBoundingClientRect(), { width: window.innerWidth, height: window.innerHeight }, side, (width) => {
      node.style.width = `${width}px`;
      node.style.maxHeight = "none";
      const height = node.getBoundingClientRect().height;
      node.style.maxHeight = "";
      return height;
    });
  }

  $effect(() => {
    if (!node) return;
    const here = node;
    at = place(here);
    // A bubble that is up when the app changes size is put somewhere again,
    // or a smaller app would cut it off.
    const again = () => (at = place(here));
    window.addEventListener("resize", again);
    return () => window.removeEventListener("resize", again);
  });
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<span
  class="bubble selectable"
  class:placed={!!at}
  class:above={at?.where === "above"}
  class:beside={at?.where === "beside"}
  class:toleft={side === "right"}
  class:scroll={at?.scroll}
  bind:this={node}
  use:loose
  style="top: {at?.top ?? 0}px; left: {at?.left ?? 0}px; width: {at?.width ?? widths[0]}px"
  onpointerenter={() => onnear?.(true)}
  onpointerleave={() => onnear?.(false)}
>{@render children()}</span>

<style>
  /* Over everything, because it is the answer to a question just asked.
     The gap between the mark and the bubble belongs to the bubble, so
     moving the pointer into it does not lose the hover. */
  .bubble {
    position: fixed;
    z-index: 200;
    padding: 8px 10px;
    background: var(--raised);
    border: 1px solid var(--btn-line);
    border-radius: var(--radius-m);
    box-shadow: var(--float);
    color: var(--text);
    font-size: var(--size-s);
    line-height: 1.5;
    text-align: left;
    white-space: normal;
    cursor: text;
    visibility: hidden;
  }

  /* Only a window too small for the whole text at any width scrolls it,
     and then the bubble is as tall as the app. Everywhere else it shows
     all of it, and nothing clips the bridge below. */
  .bubble.scroll {
    max-height: calc(100vh - 16px);
    overflow: auto;
  }

  .bubble.placed {
    visibility: visible;
  }

  .bubble::before {
    content: "";
    position: absolute;
    left: 0;
    right: 0;
    top: -8px;
    height: 8px;
  }

  .bubble.above::before {
    top: auto;
    bottom: -8px;
  }

  /* Beside the mark the bridge runs down the side that faces it. */
  .bubble.beside::before {
    top: 0;
    bottom: 0;
    height: auto;
    left: auto;
    right: -8px;
    width: 8px;
  }

  .bubble.beside:not(.toleft)::before {
    right: auto;
    left: -8px;
  }
</style>
