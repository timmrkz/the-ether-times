<script lang="ts">
  // The Laboratory: the tests a build brings, run on this Mac with its own
  // model and what it read, "a bunch of automated tests in the app as a
  // separate page and step", as the user asked on 27 December 2026. Before a
  // run the line beside the button says how long it takes and what it costs,
  // and a press while it runs stops it and keeps what was tried. A tab for each test, what came of its
  // cases as each ends, and no test changes a story. A build without
  // tests has no such tab. The tabs after them are what the app
  // learns of its storylines, which lasts and is no test, see Memory.svelte. The field finds a case, and a click on what
  // came of one shows all it came of, as in every table. For the rest, see cmd/ethertimes-app/laboratory.go.
  import Memory from "../components/Memory.svelte";
  import Run from "../components/Run.svelte";
  import SearchField from "../components/SearchField.svelte";
  import Table from "../components/Table.svelte";
  import Tabs from "../components/Tabs.svelte";
  import ValuePill from "../components/ValuePill.svelte";
  import { cameSaid, columns, shownCases, summary } from "../lib/laboratory";
  import { laboratory } from "../lib/laboratory.svelte";
  import { memoryTabs } from "../lib/memory";
  import { memory } from "../lib/memory.svelte";
  import { widened } from "../lib/narrow";
  import { pageKey } from "../lib/pagekey";
  import { shows } from "../lib/shows";
  import { Sorting } from "../lib/sorting.svelte";

  let here = $state<HTMLElement>();
  let search = $state<HTMLInputElement>();
  let typed = $state("");
  // Another test has words of its own for what came of a case.
  function show(key: string) {
    laboratory.tab = key;
    typed = widened(typed);
  }

  const now = $derived(laboratory.now);
  const tabs = $derived<{ value: string; label: string; count?: number }[]>([...(now?.tests ?? []).map((t) => ({ value: t.key, label: t.tab, count: t.came.length })), ...(memory.now ? memoryTabs : [])]);
  const tab = $derived(tabs.find((t) => t.value === laboratory.tab)?.value ?? tabs[0]?.value);
  const test = $derived(now?.tests.find((t) => t.key === tab));
  const learns = $derived(memory.now && memoryTabs.find((t) => t.value === tab)?.value);
  const sorting = new Sorting("laboratory", { key: "came", down: true });
  $effect(() => shows("laboratory tab", tab ?? "none"));
</script>

<svelte:window onkeydown={(e) => (typed = pageKey(e, { here, field: search, typed }))} />

<section class="page listing" aria-label="Laboratory" bind:this={here}>
  {#if laboratory.view || memory.now}
    {@const view = laboratory.view}
    <div class="bar">
      <span class="tabs"><Tabs {tabs} value={tab} onpick={show} /></span>
      <!-- On a narrow window the field and the run go on a row of their own,
           so the line that says how long a run takes is never cut. -->
      {#if view && !learns}
        <span class="tools">
          <span class="field"><SearchField framed bind:value={typed} bind:field={search} aria-label="Find a story" placeholder="Find a story" autocomplete="off" /></span>
          <Run {view} onpress={() => laboratory.press()} line>{view.status}</Run>
          <Run {view} onpress={() => laboratory.press()}>{view.button}</Run>
        </span>
      {:else if learns && memory.view}
        {@const view = memory.view}
        <span class="tools">
          <Run {view} onpress={() => memory.press()} line>{view.status}</Run>
          <Run {view} onpress={() => memory.press()}>{view.button}</Run>
        </span>
      {/if}
    </div>
    <div class="body">
      {#if learns}
        <Memory tab={learns} />
      {:else if now && test}
        <div class="about">
          <h2>{test.name}</h2>
          <p class="muted">{test.does}</p>
          <p class="num">{summary(test)}</p>
          {#if now.error}<p class="bad" role="alert">{now.error}</p>{/if}
        </div>
        {#if test.came.length}
          <Table columns={columns(test)} rows={shownCases(test, typed)} keyOf={(o) => o.no} of={(o) => `case ${o.no}`} {sorting} {typed} left={() => undefined} says={`${test.means} Failed is work that went wrong.`} tall>
            {#snippet room()}{/snippet}
            {#snippet acts()}{/snippet}
            {#snippet cells(o)}
              <td class="name"><span class="lines words" data-private>{o.headline}</span></td>
              <td class:good={o.came === "told"} class:bad={o.came === "failed"} class:muted={o.came === "whole" || o.came === "gone"}><ValuePill of="came" value={cameSaid(test, o.came)} bind:typed /></td>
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
