<script lang="ts">
  // A value of a column that holds one of a few, a source's Forum or its
  // Paused, how an account was met, Posted, or what became of a question,
  // Answered: a click shows the rows that say it alone, kind:forum or
  // health:paused in the page's search, the way Finder searches by kind,
  // and a second click shows every row again, as Tim asked for the kinds
  // of Sources on 14 December 2026, for the kinds of every table on 22
  // December 2026 and for every such column on 28 December 2026.
  import { asked, withOnly, type Narrows } from "../lib/narrow";

  let {
    of,
    value,
    typed = $bindable(),
    shows = value,
    dot,
  }: {
    // The column, by its name in the search.
    of: Narrows;
    value: string;
    typed: string;
    // The words of the pill where they say more than the value, 2 failed.
    shows?: string;
    // The colour of the dot before them, that of a health.
    dot?: string;
  } = $props();
  const on = $derived(asked(typed).values[of] === value.toLowerCase());
</script>

<button class="quiet value" class:on class:dotted={!!dot} data-column={of} aria-pressed={on} onclick={() => (typed = withOnly(typed, of, value))}>{#if dot}<span class="dot {dot}"></span>{/if}{shows}</button>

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

  button.quiet.value.dotted {
    display: inline-flex;
    align-items: center;
    gap: 8px;
  }

  .dot {
    width: 7px;
    height: 7px;
  }

  button.quiet.value.on {
    background: var(--ink-3);
    color: var(--text);
  }
</style>
