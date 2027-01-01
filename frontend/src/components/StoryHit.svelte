<script lang="ts">
  // A story a search found, in three lines: its headline with its day, and the
  // first two lines it was told in, the letters that answered marked. Titles
  // alone are too alike. The search that connects a story shows its rows this
  // way, Connect.svelte, and so does the one of Light on Memory.
  import type { HTMLButtonAttributes } from "svelte/elements";
  import type { Offer } from "../lib/connect";
  import { marked } from "../lib/match";
  import { dayOfBrief } from "../lib/research";

  let { h, lit, log, ...rest }: { h: Offer; lit: boolean; log: string } & HTMLButtonAttributes = $props();
</script>

{#snippet words(text: string, at: number[])}{#each marked(text, at) as p, i (i)}{#if p.hit}<mark>{p.text}</mark>{:else}{p.text}{/if}{/each}{/snippet}

<button {...rest} data-log={log} class={["hit", { lit }]}>
  <span class="top"><span class="headline">{@render words(h.of.headline, h.headline)}</span><span class="day num">{dayOfBrief(h.of.brief)}</span></span>
  <span class="blurb">{@render words(h.of.blurb, h.blurb)}</span>
</button>

<style>
  .hit {
    display: block;
    width: 100%;
    height: auto;
    padding: 10px 14px;
    border: 0;
    border-radius: 0;
    background: none;
    text-align: left;
    white-space: normal;
  }

  .hit.lit {
    background: var(--ink-3);
  }

  .top {
    display: flex;
    align-items: baseline;
    gap: 12px;
  }

  .headline {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-family: var(--serif);
    font-size: var(--size-m);
    font-weight: 700;
    line-height: 20px;
    color: var(--text);
  }

  .day {
    flex: none;
    font-size: var(--size-s);
    color: var(--muted);
  }

  .blurb {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
    margin-top: 2px;
    font-size: var(--size-s);
    font-weight: 400;
    line-height: 17px;
    color: var(--muted);
  }
</style>
