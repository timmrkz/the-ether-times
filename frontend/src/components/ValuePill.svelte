<script lang="ts">
  // A value of a column that holds one of a few, a source's Forum or its
  // Paused, how an account was met, Posted, or what became of a question,
  // Answered: a click shows the rows that say it alone, kind:forum or
  // health:paused in the page's search, the way Finder searches by kind,
  // and a second click shows every row again, as Tim asked for the kinds
  // of Sources on 14 December 2026, for the kinds of every table on 22
  // December 2026 and for every such column on 28 December 2026.
  import type { Snippet } from "svelte";
  import { asked, withOnly, type Narrows } from "../lib/narrow";

  let {
    of,
    value,
    typed = $bindable(),
    children,
  }: {
    // The column, by its name in the search.
    of: Narrows;
    value: string;
    typed: string;
    // What the pill shows where that is more than the value, like the dot
    // of a health.
    children?: Snippet;
  } = $props();
  const on = $derived(asked(typed).values[of] === value.toLowerCase());
</script>

<button class="quiet value" class:on data-column={of} aria-pressed={on} onclick={() => (typed = withOnly(typed, of, value))}>{#if children}{@render children()}{:else}{value}{/if}</button>

<style>
  /* A pill round its words, faint under the hand and filled with the
     selected row's --ink-3 while it is the value shown, as Tim asked on 14
     December 2026. The pill stands in the cell's padding, no wider than
     it, so its words stay where the column's words start, and it is as
     tall as the line and a pixel over and under it, so the row keeps its
     height. Its words weigh what the cell's do. */
  button.quiet.value {
    display: inline-block;
    vertical-align: top;
    max-width: calc(100% + 2 * min(8px, var(--pad)));
    height: auto;
    padding: 1px min(8px, var(--pad));
    margin: -1px calc(-1 * min(8px, var(--pad)));
    border: 0;
    border-radius: 11px;
    line-height: 20px;
    font-weight: inherit;
    color: inherit;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  button.quiet.value.on {
    background: var(--ink-3);
    color: var(--text);
  }
</style>
