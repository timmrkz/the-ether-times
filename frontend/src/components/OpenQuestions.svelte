<script lang="ts">
  // What searching the web for the questions research left open brings and
  // costs, four cards at the top of Searches, as Tim picked on 24 December
  // 2026: how many were answered, how many of the answers a draft told,
  // what the searches cost and what an answer did, for the last seven
  // days, with a bar for each week and its number on top. All four show
  // the week the pointer is on, and a click on a bar keeps it. Under them,
  // behind one click, the questions searched that week, each with its
  // story and whether it was answered, as Tim asked on 24 December 2026.
  // See lib/openquestions.ts for the words.
  import Disclosure from "./Disclosure.svelte";
  import Info from "./Info.svelte";
  import KindPill from "./KindPill.svelte";
  import Table from "./Table.svelte";
  import type { OpenQuestions, SearchRow } from "../lib/api";
  import { answerOf, answersSaid, cards, columns, daysOf, questionsOf } from "../lib/openquestions";
  import { kindOf } from "../lib/searches";
  import { shows } from "../lib/shows";
  import { Sorting } from "../lib/sorting.svelte";
  import { lastCollected } from "../lib/sources";

  let { open, searches, now, typed = $bindable() }: { open: OpenQuestions; searches: SearchRow[]; now: Date; typed: string } = $props();

  // The week picked, by its first day, since the weeks move on at midnight,
  // the last seven days while none is.
  let picked = $state("");
  const weeks = $derived(open.weeks);
  const at = $derived.by(() => {
    const i = weeks.findIndex((w) => w.from === picked);
    return i < 0 ? weeks.length - 1 : i;
  });
  // The week the pointer is on, by its place, -1 while it is on none.
  let over = $state(-1);
  const shown = $derived(over < 0 || over >= weeks.length ? at : over);

  let listed = $state(false);
  const questions = $derived(weeks[at] ? questionsOf(searches, weeks[at], typed) : []);
  const sorting = new Sorting("questions", { key: "asked", down: true });
  $effect(() => shows("questions searched", listed ? `${questions.length}` : "closed"));
  $effect(() => {
    const w = weeks[at];
    if (w) shows("open questions", `${w.from} to ${w.to}, ${w.answered} of ${w.searched} answered, ${w.drafted} in drafts, ${w.micros} micros`);
  });
</script>

{#if weeks.length > 0}
  <section class="group" aria-label="Open questions">
    <h2>
      Open questions<Info label="What open questions are">
        Before research on a story ends, the app searches the web once for the question left open that its drafts need most, and reads what it finds. A news site may answer it, though Find sources leaves those out. Reached a draft counts the answers a draft tells. They have a share of Exa's monthly budget, so your own searches always keep the rest.
      </Info>
    </h2>
    <div class="stats">
      {#each cards(open, shown) as c (c.label)}
        <div class="stat">
          <div class="label muted">{c.label}</div>
          <div class="value">{c.value}</div>
          <div class="sub" class:muted={!c.warn} class:warn={c.warn}>{c.sub}</div>
          <div class="bars" role="presentation" onpointerleave={() => (over = -1)}>
            {#each weeks as w, i (w.from)}
              <button class="week" class:on={i === at} class:over={i === over} data-log="Week of open questions" aria-label="{c.label}, {daysOf(w)}: {c.bars[i].says || "none"}" aria-pressed={i === at} onpointerenter={() => (over = i)} onclick={() => (picked = w.from)}>
                <span class="says">{c.bars[i].says}</span>
                <span class="fill" style:--share={c.bars[i].share}></span>
              </button>
            {/each}
          </div>
        </div>
      {/each}
    </div>
    {#if questions.length > 0}
      <Disclosure head="Questions searched" count={questions.length} bind:open={listed}>
        <Table {columns} rows={questions} keyOf={(r) => r.key} {sorting} left={() => undefined} says={answersSaid} tall>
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
      </Disclosure>
    {/if}
  </section>
{/if}

<style>
  .group {
    flex: none;
    display: flex;
    flex-direction: column;
    gap: var(--gap);
    margin-bottom: calc(var(--edge) - var(--gap));
    container: open / inline-size;
  }

  /* The head of an area, as over each list of Searches. */
  h2 {
    margin: 0;
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: var(--size-l);
    line-height: 23px;
    font-weight: 600;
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

  .bad {
    font-size: var(--size-s);
    color: var(--err);
  }
</style>
