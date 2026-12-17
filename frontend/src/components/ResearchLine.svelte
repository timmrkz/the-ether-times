<script lang="ts">
  // What research did on a story, at the very foot of its pane, under
  // the note, as Tim chose on the canvas of the work queue, 17 December
  // 2026: one line, closed at first, Research · 2 runs · last 13:34, with
  // no mark before it, since the story's row has the mark. Open, it lists
  // what each run did, the newest first, in the words of lib/research.ts:
  // a run's start with the bigger dot, each page read with a small one,
  // filled for a page that found something, hollow for one with nothing
  // new, and red for one that could not be read, the one colour, and the
  // drafts landing in words. A thin line joins the dots of one run. It is
  // a disclosure as Finder's list view has it, its chevron pointing right
  // while closed and down while open. A story never researched shows
  // none of it.
  import type { ResearchLine } from "../lib/api";
  import { history, line, type Now } from "../lib/research";
  import Icon from "./Icon.svelte";

  let { research, now }: { research: ResearchLine | undefined; now: Now } = $props();

  let open = $state(false);
  const words = $derived(line(research, now));
  const rows = $derived(open ? history(research) : []);
  const opens = $derived((research?.runs.length ?? 0) > 0);
</script>

{#if words.length > 0}
  <section class="research" aria-label="Research" data-private>
    {#if opens}
      <button class="quiet head" aria-expanded={open} onclick={() => (open = !open)}
        ><span class="turn" class:open><Icon name="chevron" size={12} /></span>{@render said()}</button
      >
    {:else}
      <div class="head">{@render said()}</div>
    {/if}
    {#if open && opens}
      <ol class="history">
        {#each rows as r, i (i)}
          <li class="row {r.kind}">
            <span class="gutter">
              {#if r.up}<span class="up"></span>{/if}
              {#if r.down}<span class="down"></span>{/if}
              {#if r.kind !== "drafted"}<span class="dot"></span>{/if}
            </span>
            <span class="time num">{r.time}</span>
            <span class="words">{r.words}{#if r.more}<span class="more">{` · ${r.more}`}</span>{/if}</span>
          </li>
        {/each}
      </ol>
    {/if}
  </section>
{/if}

{#snippet said()}
  <span class="said num"
    >{#each words as w, i (i)}{#if i > 0}<span class="sep">{" · "}</span>{/if}<span class:first={i === 0}>{w}</span>{/each}</span
  >
{/snippet}

<style>
  .research {
    flex: none;
    font-size: var(--size-s);
    color: var(--muted);
  }

  .head {
    display: flex;
    align-items: center;
    gap: 6px;
    height: var(--control-h);
    padding: 0;
    min-width: 0;
    text-align: left;
  }

  .said {
    white-space: pre;
    overflow: hidden;
    text-overflow: ellipsis;
    min-width: 0;
  }

  .first {
    color: var(--text);
    font-weight: 500;
  }

  .sep {
    color: var(--faint);
  }

  .turn {
    display: inline-grid;
    color: var(--muted);
  }

  .turn.open {
    transform: rotate(90deg);
  }

  .history {
    list-style: none;
    margin: 0;
    padding: 0 0 0 0;
    font-variant-numeric: tabular-nums;
  }

  /* Each row 24 px high, the dots in a column 22 px wide, the line on
     its 11th pixel, so a dot of an odd size sits whole on it. */
  .row {
    position: relative;
    display: flex;
    align-items: center;
    height: 24px;
    min-width: 0;
  }

  .gutter {
    position: relative;
    flex: none;
    width: 22px;
    align-self: stretch;
  }

  .up,
  .down {
    position: absolute;
    left: 10px;
    width: 0;
    border-left: 1px solid var(--btn-line);
  }

  /* The line stops at the edge of each dot, so a hollow dot stays
     hollow. */
  .up {
    top: 0;
    height: 10px;
  }

  .down {
    top: 15px;
    bottom: 0;
  }

  .start .up {
    height: 7px;
  }

  .start .down {
    top: 18px;
  }

  .dot {
    position: absolute;
    left: 8px;
    top: 10px;
    width: 5px;
    height: 5px;
    box-sizing: border-box;
    border-radius: 50%;
    background: var(--muted);
  }

  /* A page with nothing new: the dot hollow, its edge the found dot's
     grey. */
  .nothing .dot {
    background: none;
    border: 1px solid var(--muted);
  }

  .failed .dot {
    background: var(--err);
  }

  /* A run's start: the bigger dot, in ink. */
  .start .dot {
    left: 5px;
    top: 7px;
    width: 11px;
    height: 11px;
    background: var(--text);
  }

  .time {
    flex: none;
    width: 44px;
    color: var(--faint);
  }

  .words {
    flex: 1;
    min-width: 0;
    white-space: pre;
    overflow: hidden;
    text-overflow: ellipsis;
    color: var(--muted);
  }

  .more {
    color: var(--faint);
  }

  .start .words {
    color: var(--text);
    font-weight: 500;
  }
</style>
