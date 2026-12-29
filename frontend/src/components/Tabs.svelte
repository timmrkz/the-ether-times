<script lang="ts" generics="T extends string">
  import Bubble from "./Bubble.svelte";
  import Mark from "./Mark.svelte";
  import { onDestroy } from "svelte";

  // A choice of the list a page shows, each tab with how many it holds,
  // a button each, the chosen one on, as Tim picked on 19 December 2026,
  // issue 95. Sources and Today both have one, so it is one component,
  // see Consistency over novelty in CLAUDE.md.
  //
  // over names a tab something dragged is over, so it shows it would take
  // it, see Today. Every tab says its value as data-tab, so a drag finds
  // the tab under the pointer.
  //
  // A tab whose stories the language model works on, busy, shows the
  // ring of a story's mark beside its name while that lasts, the strokes
  // running round it, see Mark.svelte and tabWork in lib/today.ts. Tim
  // asked for it on 15 December 2026, over the rule along the tab's foot.
  // It stands outside the words, so they never move as it comes and goes.
  // running is how many of its stories are researched or wait for it, a
  // numeral in that ring, and left the time until the last is ready, after
  // the count, as Tim asked on 28 December 2026, see lib/researchline.ts.
  // Neither moves a name nor widens a tab: the time takes the room right of
  // the count, and is left out where it does not fit there.
  //
  // A tab with no count says none, on a page not read yet, where 0 would
  // say its list is empty, issue 572.
  //
  // of names whose lists the tabs count, the brief on Today. When it
  // changes, the tabs count other lists, and a ring stops at once rather
  // than running off and filling, since the work did not end, it is only
  // not on what is shown. Tim saw it play out on another day, 16
  // December 2026.
  let {
    tabs,
    value,
    onpick,
    label = "Show",
    over = null,
    of = "",
    share = false,
  }: {
    tabs: { value: T; label: string; count?: number; busy?: boolean; running?: number; left?: string; about?: string }[];
    value: T;
    onpick: (value: T) => void;
    label?: string;
    over?: T | null;
    of?: string;
    // share says the tabs share the width of the row, equally.
    share?: boolean;
  } = $props();

  // What a tab is for, its about, opens in a bubble while the pointer rests on
  // it, as the user asked on 29 December 2026, and not while it only crosses the
  // tabs. A press on the tab closes it, since the page says it then. The page has
  // the same words behind a mark, so nothing is said here alone.
  const REST = 350;
  let rested = $state<{ about: string; root: HTMLElement } | null>(null);
  let waits: ReturnType<typeof setTimeout> | undefined;
  function leave() {
    clearTimeout(waits);
    rested = null;
  }
  function rest(about: string | undefined, root: HTMLElement) {
    leave();
    if (about) waits = setTimeout(() => (rested = { about, root }), REST);
  }
  onDestroy(leave);
</script>

<div class="switch" class:share role="group" aria-label={label}>
  {#each tabs as t (t.value)}
    <button
      class:on={value === t.value}
      class:over={over === t.value}
      aria-pressed={value === t.value}
      data-tab={t.value}
      data-log={t.label}
      onpointerenter={(e) => rest(t.about, e.currentTarget)}
      onpointerleave={leave}
      onpointerdown={leave}
      onclick={() => onpick(t.value)}
      ><span class="face"
        ><span class="words"
          >{#if t.busy !== undefined}{#key of}<span class="ring"><Mark done={false} busy={t.busy} label={t.running ? `${t.running} in research` : ""} count={t.running} bare /></span>{/key}{/if}{t.label}{#if t.count !== undefined}{" "}<span class="count num">{t.count}</span>{/if}</span
        >{#if t.left}<span class="left num"><span class="time">{t.left}</span></span>{/if}</span
      ></button
    >
  {/each}
</div>
{#if rested}<Bubble root={rested.root}>{rested.about}</Bubble>{/if}

<style>
  /* Each tab is a button like Collect, the same height, face and words,
     a gap apart, sharing the row. The chosen one is marked as a button
     that is on, as Queue is on a queued story. In a padded well the tabs
     were 22 px high with smaller words, and Tim found them small beside
     the buttons. He picked three buttons from a mockup on 19 December
     2026, issue 95. */
  .switch {
    flex: none;
    display: flex;
    gap: var(--gap);
    width: 100%;
  }

  /* On Today the tabs share the width of the list, equally, as Tim
     picked them, and never narrower than their words. Where the tabs
     stand beside a field, on Sources, each is as wide as its words, as
     every button is. */
  .switch.share button {
    flex: 1 0 0;
    min-width: max-content;
  }

  /* A tab something dragged is over, ready to take it: edged in ink with
     the wash of a field with the keyboard in it, on the face a button
     has under the pointer, so it is not read as the chosen one. The gap
     between the tabs holds the wash. */
  .switch button.over {
    background: var(--ink-3);
    border-color: var(--muted);
    box-shadow: 0 0 0 3px var(--accent-wash);
  }

  /* The words stand in the middle of the tab, with as much room on either
     side of them. */
  .face {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr);
  }

  .words {
    grid-column: 2;
  }

  /* The time left has the room right of the words and counts for nothing in
     the width of the tab. It is one line high and wraps, so a time wider
     than that room falls out of it whole, under the line of nothing before
     it, and is never cut in two. */
  .left {
    contain: inline-size;
    display: flex;
    flex-wrap: wrap;
    height: 1lh;
    overflow: hidden;
    color: var(--muted);
    font-weight: 500;
  }

  .left::before {
    content: "";
    height: 1lh;
  }

  .time {
    padding-left: 8px;
  }

  /* The ring stands left of the words, one small space from them, and
     takes no room of its own. */
  .words {
    position: relative;
  }

  .ring {
    position: absolute;
    right: calc(100% + 6px);
    top: 50%;
    translate: 0 -50%;
    line-height: 0;
  }

  .count {
    color: var(--faint);
    font-weight: 500;
  }
</style>
