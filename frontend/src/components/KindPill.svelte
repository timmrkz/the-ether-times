<script lang="ts">
  import { asked, withKind } from "../lib/kindsearch";

  // The kind of a row in a table, a source's Forum or how an account was
  // met, Posted: a click shows the rows of that kind alone, kind:forum in
  // the page's search, the way Finder searches by kind, and a second click
  // shows every kind again, as Tim asked for Sources on 14 December 2026
  // and for every table on 22 December 2026.
  let { kind, typed = $bindable() }: { kind: string; typed: string } = $props();
  const on = $derived(asked(typed).kind === kind.toLowerCase());
</script>

<button class="quiet kind" class:on aria-pressed={on} onclick={() => (typed = withKind(typed, kind))}>{kind}</button>

<style>
  /* A pill round its words, faint under the hand and filled with the
     selected row's --ink-3 while it is the kind shown, as Tim asked on 14
     December 2026. The pill stands in the cell's padding, no wider than
     it, so its words stay where the column's words start, and it is as
     tall as the line and a pixel over and under it, so the row keeps its
     height. */
  button.quiet.kind {
    display: inline-block;
    height: auto;
    padding: 1px min(8px, var(--pad));
    margin: -1px calc(-1 * min(8px, var(--pad)));
    border: 0;
    border-radius: 11px;
    line-height: 20px;
    color: inherit;
  }

  button.quiet.kind.on {
    background: var(--ink-3);
    color: var(--text);
  }
</style>
