<script lang="ts">
  // The Laboratory: the tests a build brings, run on this Mac with its own
  // model and what it read, "a bunch of automated tests in the app as a
  // separate page and step", as the user asked on 27 December 2026. Before a
  // run the line beside the button says how long it takes and what it costs,
  // and a press while it runs stops it and keeps what was tried. A tab for each test, what came of its
  // cases as each ends, and nothing here changes a story. A build without
  // tests has no such tab, see cmd/ethertimes-app/laboratory.go. The tabs after
  // them are the memory's, which lasts and is no test, see Memory.svelte.
  import Memory from "../components/Memory.svelte";
  import Run from "../components/Run.svelte";
  import Table from "../components/Table.svelte";
  import Tabs from "../components/Tabs.svelte";
  import { cameSaid, columns, summary } from "../lib/laboratory";
  import { laboratory } from "../lib/laboratory.svelte";
  import type { MemoryTab } from "../lib/memory";
  import { memory } from "../lib/memory.svelte";
  import { shows } from "../lib/shows";
  import { Sorting } from "../lib/sorting.svelte";

  const now = $derived(laboratory.now);
  const remembers = $derived<{ value: MemoryTab; label: string; count: number }[]>(
    memory.now
      ? [
          { value: "answer", label: "To answer", count: memory.ask.length },
          { value: "links", label: "Links", count: memory.now.links.length },
          { value: "open", label: "Open questions", count: memory.now.open.length },
        ]
      : [],
  );
  const tabs = $derived<{ value: string; label: string; count: number }[]>([...(now?.tests ?? []).map((t) => ({ value: t.key, label: t.tab, count: t.came.length })), ...remembers]);
  const tab = $derived(tabs.find((t) => t.value === laboratory.tab)?.value ?? tabs[0]?.value);
  const test = $derived(now?.tests.find((t) => t.key === tab));
  const remembered = $derived(remembers.find((t) => t.value === tab)?.value);
  const of = $derived(remembered ? memory : laboratory);
  const sorting = new Sorting("laboratory", { key: "came", down: true });
  $effect(() => shows("laboratory tab", tab ?? "none"));
</script>

<section class="page listing" aria-label="Laboratory">
  {#if of.view}
    {@const view = of.view}
    <div class="bar">
      <span class="tabs"><Tabs {tabs} value={tab} onpick={(key) => (laboratory.tab = key)} /></span>
      <Run {view} onpress={() => of.press()} line>{view.status}</Run>
      <Run {view} onpress={() => of.press()}>{view.button}</Run>
    </div>
    <div class="body">
      {#if remembered}
        <Memory tab={remembered} />
      {:else if now && test}
        <div class="about">
          <h2>{test.name}</h2>
          <p class="muted">{test.does}</p>
          <p class="num">{summary(test)}</p>
          {#if now.error}<p class="bad" role="alert">{now.error}</p>{/if}
        </div>
        {#if test.came.length}
          <Table columns={columns(test)} rows={test.came} keyOf={(o) => o.no} of={(o) => `case ${o.no}`} {sorting} left={() => undefined} says={`${test.means} Failed is work that went wrong.`} tall>
            {#snippet room()}{/snippet}
            {#snippet acts()}{/snippet}
            {#snippet cells(o)}
              <td class="name"><span class="lines words" data-private>{o.headline}</span></td>
              <td class:good={o.came === "told"} class:bad={o.came === "failed"} class:muted={o.came === "whole" || o.came === "gone"}>{cameSaid(test, o.came)}</td>
              <td class="muted"><span class="lines" data-private>{o.why || o.said || "—"}</span></td>
              <td class="n num">{Math.round(o.ms / 1000)}</td>
            {/snippet}
          </Table>
        {/if}
      {/if}
    </div>
  {/if}
</section>

<style>
  .body {
    gap: var(--gap);
    padding-top: var(--under-head);
  }

  .about {
    flex: none;
    display: grid;
    gap: 4px;
    padding: 14px 18px;
    border-radius: 10px;
    background: var(--ink-2);
  }

  h2 {
    font-size: var(--size-l);
    font-weight: 600;
  }

  /* A question, its story and the answer over two lines, as a question is
     on Searches. */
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

  .bad {
    color: var(--err);
  }

  .good {
    color: var(--ok);
    font-weight: 600;
  }
</style>
