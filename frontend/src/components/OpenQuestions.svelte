<script lang="ts">
  // The tab Questions of Searches: what searching the web for the
  // questions research left open brings and costs, four cards, as Tim
  // picked on 24 December 2026: how many were answered, how many of the
  // answers a draft told, what the searches cost and what an answer did,
  // for the last seven days, with a bar for each week and its number on
  // top. All four show the week the pointer is on, and a click on a bar
  // keeps it. Under them, the questions searched that week, each with its
  // story and whether it was answered, as he asked the same day. The
  // cards are counted from these rows, see store.Data.OpenAsked. See
  // lib/openquestions.ts for the words.
  import Info from "./Info.svelte";
  import KindPill from "./KindPill.svelte";
  import Table from "./Table.svelte";
  import type { Snippet } from "svelte";
  import type { OpenQuestions, SearchRow } from "../lib/api";
  import { answerOf, answersSaid, cards, columns, daysOf } from "../lib/openquestions";
  import { kindOf } from "../lib/searches";
  import { shows } from "../lib/shows";
  import { Sorting } from "../lib/sorting.svelte";
  import { lastCollected } from "../lib/sources";

  let {
    open,
    questions,
    at,
    now,
    typed = $bindable(),
    onpick,
    before,
  }: {
    open: OpenQuestions;
    // The questions listed, and the week shown, by its place in open.weeks.
    questions: SearchRow[];
    at: number;
    now: Date;
    typed: string;
    onpick: (from: string) => void;
    // What the field offers for what is typed, rows over the questions.
    before?: Snippet;
  } = $props();

  const weeks = $derived(open.weeks);
  // The week the pointer is on, by its place, -1 while it is on none.
  let over = $state(-1);
  const shown = $derived(over < 0 || over >= weeks.length ? at : over);

  const sorting = new Sorting("questions", { key: "asked", down: true });
  $effect(() => shows("questions searched", `${questions.length}`));
  $effect(() => {
    const w = weeks[at];
    if (w) shows("open questions", `${w.from} to ${w.to}, ${w.answered} of ${w.searched} answered, ${w.drafted} in drafts, ${w.micros} micros`);
  });
</script>

{#if weeks.length > 0}
  <div class="open">
    <div class="stats" role="group" aria-label="Open questions">
      {#each cards(open, shown) as c, n (c.label)}
        <div class="stat">
          <div class="label muted">
            {c.label}{#if n === 0}<Info label="What open questions are">
                Before research on a story ends, the app searches the web once for a question left open, and reads what it finds: first what your note asks, then why the story happened, and otherwise what its drafts need most. A news site may answer it, though Find leaves those out. Reached a draft counts the answers a draft tells. The searches have a share of Exa's monthly budget, so your own always keep the rest.
              </Info>{/if}
          </div>
          <div class="value">{c.value}</div>
          <div class="sub" class:muted={!c.warn} class:warn={c.warn}>{c.sub}</div>
          <div class="bars" role="presentation" onpointerleave={() => (over = -1)}>
            {#each weeks as w, i (w.from)}
              <button class="week" class:on={i === at} class:over={i === over} data-log="Week of open questions" aria-label="{c.label}, {daysOf(w)}: {c.bars[i].says || "none"}" aria-pressed={i === at} onpointerenter={() => (over = i)} onclick={() => onpick(w.from)}>
                <span class="says">{c.bars[i].says}</span>
                <span class="fill" style:--share={c.bars[i].share}></span>
              </button>
            {/each}
          </div>
        </div>
      {/each}
    </div>
  </div>
{/if}
{#if questions.length > 0 || before || typed.trim()}
  <Table {columns} rows={questions} keyOf={(r) => r.key} {sorting} left={() => undefined} says={answersSaid} {before} bare={!!before && questions.length === 0} tall>
    {#snippet room()}{/snippet}
    {#snippet acts()}{/snippet}
    {#snippet cells(r)}
      <td class="name"><span class="lines words" data-private>{r.words}</span></td>
      <td class="muted"><span class="lines" data-private>{r.from}</span></td>
      <td class="muted"><KindPill kind={kindOf(r)} bind:typed /></td>
      <td class="muted num">{lastCollected(r.asked, now)}</td>
      <td class:good={r.answered} class:muted={!r.answered}>{answerOf(r)}</td>
    {/snippet}
    {#snippet under(r)}
      {#if r.failed}
        <tr class="under"><td colspan={columns.length + 1} class="bad">{r.failed}</td></tr>
      {/if}
    {/snippet}
  </Table>
{/if}

<style>
  .open {
    flex: none;
    container: open / inline-size;
  }

  /* Four cards to a row, or two, or one, all of one width, so no row
     ends in a strip of nothing. */
  .stats {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: var(--gap);
  }

  @container open (width < 1080px) {
    .stats {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }

  @container open (width < 432px) {
    .stats {
      grid-template-columns: minmax(0, 1fr);
    }
  }

  .stat {
    padding: 14px 18px 12px;
    border-radius: 10px;
    background: var(--ink-2);
    border: var(--line-w) solid var(--line);
  }

  .label,
  .sub {
    font-size: var(--size-s);
    line-height: 16px;
  }

  /* The first label's info mark is taller than its line, and moves
     nothing under it. */
  .label {
    display: flex;
    align-items: center;
    gap: 4px;
    height: 16px;
  }

  .value {
    font-size: var(--size-xl);
    font-weight: 600;
    line-height: 29px;
    font-variant-numeric: tabular-nums;
  }

  .warn {
    color: var(--warn);
  }

  /* A bar has an eighth of the card, one for each week kept, so the first
     week's is as wide as it stays. Its button is as tall as the highest
     bar and its number, so a low one is as easy to press. */
  .bars {
    display: flex;
    margin: 6px -3px 0;
  }

  .week {
    flex: 0 0 12.5%;
    height: 60px;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: flex-end;
    padding: 0 3px;
    border: none;
    border-radius: 0;
    background: transparent;
  }

  .fill {
    width: 100%;
    height: max(2px, round(var(--share) * 40px, 1px));
    border-radius: 3px 3px 0 0;
    background: color-mix(in srgb, var(--text) 24%, transparent);
  }

  .says {
    height: 16px;
    font-size: var(--size-s);
    line-height: 16px;
    font-weight: 400;
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
    color: var(--muted);
  }

  /* The week the pointer is on is told by its bar and by the numbers over
     it, not by a box behind it. */
  .week:hover {
    background: transparent;
  }

  .week.over .fill {
    background: color-mix(in srgb, var(--text) 45%, transparent);
  }

  .week.on .fill {
    background: var(--text);
  }

  .week.on .says,
  .week.over .says {
    color: var(--text);
  }

  /* A question and its story over two lines, as why a source is suggested
     is on Sources: which one it was is what the list is for. */
  .lines {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
    white-space: normal;
  }

  .words {
    font-weight: 600;
  }

  .good {
    color: var(--ok);
    font-weight: 600;
  }
</style>
