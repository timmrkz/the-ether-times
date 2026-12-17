<!--
  The field a person types a search into: a magnifier, what is typed, and
  whatever the place adds after it. The font list has it over its rows,
  the transcript has it in the head of the clip column, so a change to how
  a search field looks is made here once and is true in both.

  `framed` gives it an edge of its own all round, which shows the
  keyboard is in it as every text field does, for a field that stands in
  a head among buttons. Without it the field is the top of a list and
  only a line parts it from the rows. What comes after the text, like a
  count or why something was not added, are the children. Escape in a
  framed field clears it first, and the next Escape lets go of it, as a
  search field on the Mac does.

  While it holds words, a cross at its end clears it, as the cross in a
  search field on the Mac does, so a search is cleared with one click
  when the keyboard is elsewhere and Escape would not reach it, which
  Tim asked for on 16 December 2026. The cross takes no focus: the keys
  never reach it, Escape does its work from the field, and a click on
  it leaves the keyboard where it was, in the field or out of it. The
  app lets a press in a field's label keep the keyboard in the field,
  see handOverFocus in App.svelte.
-->
<script lang="ts">
  import type { Snippet } from "svelte";
  import type { HTMLInputAttributes } from "svelte/elements";
  import Icon from "./Icon.svelte";
  import { clearSearch, escapeEmpties } from "../lib/keys";

  let {
    value = $bindable(""),
    field = $bindable<HTMLInputElement>(),
    framed = false,
    children,
    ...rest
  }: Omit<HTMLInputAttributes, "value"> & {
    value?: string;
    field?: HTMLInputElement;
    framed?: boolean;
    children?: Snippet;
  } = $props();
</script>

<label class="search" class:framed>
  <Icon name="search" size={12} />
  <input
    {...rest}
    bind:this={field}
    bind:value
    onkeydown={(e) => {
      rest.onkeydown?.(e as Parameters<NonNullable<typeof rest.onkeydown>>[0]);
      if (framed) escapeEmpties(e);
    }}
  />
  {@render children?.()}
  {#if value && !rest.disabled && !rest.readonly}
    <button
      type="button"
      class="clear quiet"
      aria-label="Clear"
      tabindex="-1"
      onmousedown={(e) => e.preventDefault()}
      onclick={() => field && clearSearch(field)}><Icon name="clear" size={14} /></button
    >
  {/if}
</label>

<style>
  .search {
    flex: none;
    display: flex;
    align-items: center;
    gap: 8px;
    height: calc(var(--control-h) + 1px);
    padding: 0 8px;
    border-bottom: 1px solid var(--line);
    color: var(--muted);
    cursor: text;
  }

  /* In a head it is one control of the row, as tall as the others, and
     takes what the row leaves. */
  .framed {
    flex: 1;
    height: var(--control-h);
    padding: 0 0 0 var(--control-pad);
    border: 1px solid var(--line);
    border-radius: var(--radius-s);
    background: var(--ink-1);
  }

  /* With the keyboard in it, the frame looks as every text field does,
     its edge darker and the soft wash round it, see app.css. The input
     inside shows nothing of its own: its wash stood inside the frame as
     a second, rounded ring, found by Tim on 11 December 2026. */
  .framed:focus-within {
    border-color: var(--muted);
    box-shadow: 0 0 0 3px var(--accent-wash);
  }

  .search input:focus-visible {
    box-shadow: none;
  }

  /* The cross is drawn as the Mac draws it in a search field: a filled
     circle in the colour of the magnifier, the cross cut out of it in
     the field's own face, and no square behind it under the pointer,
     only the circle a step darker. Its room is a square as tall as the
     field inside its edge, so it sits within the edge, not over it. */
  .clear {
    flex: none;
    display: inline-grid;
    place-items: center;
    width: calc(var(--control-h) - 2px);
    height: calc(var(--control-h) - 2px);
    padding: 0;
    color: var(--muted);
  }

  .search .clear:hover {
    color: var(--text);
    background: transparent;
  }

  .clear :global(svg circle) {
    fill: currentColor;
    stroke: none;
  }

  .clear :global(svg path) {
    stroke: var(--ink-1);
  }

  /* It asks nothing of the width around it, which is the rows' or the
     head's to set. */
  input {
    flex: 1;
    width: 0;
    min-width: 0;
    height: 100%;
    padding: 0;
    color: var(--text);
    font: inherit;
    background: transparent;
    border: none;
    outline: none;
  }
</style>
