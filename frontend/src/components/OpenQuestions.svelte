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
  import Stat from "./Stat.svelte";
  import Stats from "./Stats.svelte";
  import Table from "./Table.svelte";
  import ValuePill from "./ValuePill.svelte";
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
  <Stats label="Open questions">
    {#each cards(open, shown) as c, n (c.label)}
      <Stat
        label={c.label}
        value={c.value}
        sub={c.sub}
        warn={c.warn}
        bars={weeks.map((w, i) => ({ ...c.bars[i], label: `${c.label}, ${daysOf(w)}: ${c.bars[i].says || "none"}` }))}
        on={at}
        {over}
        onover={(i) => (over = i)}
        onpick={(i) => onpick(weeks[i].from)}
        says="Week of open questions"
        pressed
        info={n === 0 ? what : undefined}
      />
    {/each}
  </Stats>
{/if}
{#snippet what()}
  <Info label="What open questions are">
    Before research on a story ends, the app searches the web once for a question left open, and reads what it finds: first what your note asks, then why the story happened, and otherwise what its drafts need most. A news site may answer it, though Find leaves those out. Reached a draft counts the answers a draft tells. The searches have a share of Exa's monthly budget, so your own always keep the rest.
  </Info>
{/snippet}
{#if questions.length > 0 || before || typed.trim()}
  <Table {columns} rows={questions} keyOf={(r) => r.key} {sorting} {typed} left={() => undefined} says={answersSaid} {before} bare={!!before && questions.length === 0} tall>
    {#snippet room()}{/snippet}
    {#snippet acts()}{/snippet}
    {#snippet cells(r)}
      <td class="name"><span class="lines words" data-private>{r.words}</span></td>
      <td class="muted"><span class="lines" data-private>{r.from}</span></td>
      <td class="muted"><ValuePill of="kind" value={kindOf(r)} bind:typed /></td>
      <td class="muted num">{lastCollected(r.asked, now)}</td>
      <td class:good={r.answered} class:muted={!r.answered && !r.elsewhere}><ValuePill of="answer" value={answerOf(r)} bind:typed /></td>
    {/snippet}
    {#snippet under(r)}
      {#if r.failed}
        <tr class="under"><td colspan={columns.length + 1} class="bad">{r.failed}</td></tr>
      {/if}
    {/snippet}
  </Table>
{/if}

<style>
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
