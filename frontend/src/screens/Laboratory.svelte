<script lang="ts">
  // The Laboratory: the tests a build brings, run on this Mac with its own
  // model, keys and connection, "a bunch of automated tests in the app as a
  // separate page and step", as the user asked on 27 December 2026. Before a
  // run the line beside the button says how long it takes and what it costs,
  // and a press while it runs stops it and keeps what was tried. A tab for each test, what came of its
  // cases as each ends, and nothing here changes a story. A build without
  // tests has no such page, see cmd/ethertimes-app/laboratory.go.
  import Run from "../components/Run.svelte";
  import Table from "../components/Table.svelte";
  import Tabs from "../components/Tabs.svelte";
  import { answerOf, cameSaid, columns, summary } from "../lib/laboratory";
  import { laboratory } from "../lib/laboratory.svelte";
  import { shows } from "../lib/shows";
  import { Sorting } from "../lib/sorting.svelte";

  const now = $derived(laboratory.now);
  const test = $derived(now?.tests.find((t) => t.key === laboratory.tab) ?? now?.tests[0]);
  const sorting = new Sorting("laboratory", { key: "came", down: true });
  $effect(() => shows("laboratory tab", test?.key ?? "none"));
</script>

<section class="page listing" aria-label="Laboratory">
  {#if now && test && laboratory.view}
    {@const view = laboratory.view}
    <div class="bar">
      <span class="tabs"><Tabs tabs={now.tests.map((t) => ({ value: t.key, label: t.tab, count: t.came.length }))} value={test.key} onpick={(key) => (laboratory.tab = key)} /></span>
      <Run {view} onpress={() => laboratory.press()} line>{view.status}</Run>
      <Run {view} onpress={() => laboratory.press()}>{view.button}</Run>
    </div>
    <div class="body">
      <div class="about">
        <h2>{test.name}</h2>
        <p class="muted">{test.does}</p>
        <p class="num">{summary(test)}</p>
        {#if now.error}<p class="bad" role="alert">{now.error}</p>{/if}
      </div>
      {#if test.came.length}
        <Table {columns} rows={test.came} keyOf={(o) => o.no} of={(o) => `case ${o.no}`} {sorting} left={() => undefined} says="Found is an answer that says what a page is known to say, and Another answer one that does not. Found here only is from a page research itself leaves unread as other news. Had it already is an answer from what research had kept, not from GitHub. Not checked answers a question no page is known for, so it may be right or wrong. Drafted twice is a story drafted with what the app read before and without. The report has both. Failed is work that went wrong, and says nothing of the answer." tall>
          {#snippet room()}{/snippet}
          {#snippet acts()}{/snippet}
          {#snippet cells(o)}
            <td class="name"><span class="lines words" data-private>{o.question}</span></td>
            <td class="muted"><span class="lines" data-private>{o.headline}</span></td>
            <td class:good={o.came === "right"} class:bad={o.came === "failed"} class:muted={o.came === "open" || o.came === "gone"}>{cameSaid[o.came]}</td>
            <td class="muted"><span class="lines" data-private>{answerOf(o) || "—"}</span></td>
            <td class="n num">{Math.round(o.ms / 1000)}</td>
          {/snippet}
        </Table>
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
