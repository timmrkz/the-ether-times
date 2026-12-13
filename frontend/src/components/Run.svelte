<script lang="ts">
  // A run the user starts with a button and stops with the same one,
  // Collect and Find sources alike: the button with its rule, or, with
  // line, the words that say where the run stands, which each gives as
  // its children. The button stands in the bar, and the line under it, at
  // the right of the row under the bar, as Tim picked on 13 December
  // 2026, so the bar keeps its room for the field. One component, so the
  // two never come to look different, see CLAUDE.md's Work in hand looks
  // the same wherever it is.
  import type { Snippet } from "svelte";
  import Rule from "./Rule.svelte";

  type View = { button: string; press: string; busy: boolean; fraction: number; title: string };
  let { view, onpress, line = false, children }: { view: View; onpress: () => void; line?: boolean; children: Snippet } = $props();
</script>

{#if line}
  <span class="status muted num">{@render children()}</span>
{:else}
  <button title={view.title} disabled={!view.press} onclick={onpress}>{view.button}<Rule on={view.busy} fraction={view.fraction} /></button>
{/if}

<style>
  /* The line takes the room the row leaves and stands at its right end,
     so its box is never a hair narrower than its words, which clipped
     the last letter on Tim's Mac on 13 December 2026. */
  .status {
    flex: 1;
    text-align: right;
    font-size: var(--size-s);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    min-width: 0;
  }
</style>
