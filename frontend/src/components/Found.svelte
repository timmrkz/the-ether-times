<!--
  The yellow behind the words of a draft that say what is selected in
  another, rounded as the marks of a search in Settings are. It lies
  behind the words, a box for each of their lines, since a highlight of
  the page has no corners and the field of the card picked holds its
  words whole, with no element round any of them. The words themselves
  turn to ink by ::highlight(found) in app.css.

  It reads where the words lie and lays nothing out from it. It reads
  again as the card changes its size, in the frame it does, and only
  while something is marked.
-->
<script lang="ts">
  import type { Field, Span } from "../lib/facts";
  import { rangeOf } from "../lib/tagmark";

  let { at }: { at: Record<Field, Span[]> } = $props();

  type Box = { x: number; y: number; w: number; h: number };
  let root = $state<HTMLElement>();
  let boxes = $state<Box[]>([]);

  $effect(() => {
    const card = root?.closest<HTMLElement>(".card");
    if (!card) return;
    const spots = (["headline", "blurb"] as const).map((field) => [`.${field}`, at[field]] as const);
    const read = () => {
      const from = card.getBoundingClientRect();
      boxes = spots.flatMap(([field, spans]) => {
        const el = spans.length > 0 ? card.querySelector(field) : null;
        return spans.flatMap(([start, end]) => (el ? linesOf(el, start, end) : [])).map((b) => ({
          x: Math.round(b.left - from.left - card.clientLeft) - 2,
          y: Math.round(b.top - from.top - card.clientTop),
          w: Math.round(b.right - b.left) + 4,
          h: Math.round(b.bottom - b.top),
        }));
      });
    };
    // It says the card's size at once too, before the frame is painted.
    const watch = new ResizeObserver(read);
    watch.observe(card);
    read();
    return () => watch.disconnect();
  });

  // The lines words lie on, a box for each, over the text nodes they are
  // made of.
  type Line = { left: number; right: number; top: number; bottom: number };
  function linesOf(el: Element, start: number, end: number): Line[] {
    const out: Line[] = [];
    for (const { left, right, top, bottom, width } of rangeOf(el, start, end)?.getClientRects() ?? []) {
      if (width < 1) continue;
      const line = out.at(-1);
      if (line && Math.abs(line.top - top) < 4) line.right = Math.max(line.right, right);
      else out.push({ left, right, top, bottom });
    }
    return out;
  }
</script>

<span class="found" aria-hidden="true" bind:this={root}>
  {#each boxes as b, i (i)}
    <span class="box" style:translate="{b.x}px {b.y}px" style:width="{b.w}px" style:height="{b.h}px"></span>
  {/each}
</span>

<style>
  .found {
    display: contents;
  }

  /* Behind the words and over the card, which is a layer of its own while
     it is marked, see .card.marked in Drafts. */
  .box {
    position: absolute;
    z-index: -1;
    left: 0;
    top: 0;
    border-radius: 3px;
    background: var(--found);
    pointer-events: none;
  }
</style>
