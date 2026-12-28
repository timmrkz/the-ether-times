<script lang="ts">
  // The Laboratory: the tests a build brings, run on this Mac with its own
  // model and what it read, "a bunch of automated tests in the app as a
  // separate page and step", as the user asked on 27 December 2026. Before a
  // run the line beside the button says how long it takes and what it costs,
  // and a press while it runs stops it and keeps what was tried. A tab for each test, what came of its
  // cases as each ends, and nothing here changes a story. A build without
  // tests has no such page, see cmd/ethertimes-app/laboratory.go.
  import Run from "../components/Run.svelte";
  import Table from "../components/Table.svelte";
  import Tabs from "../components/Tabs.svelte";
  import { cameSaid, columns, summary } from "../lib/laboratory";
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
      {#each test.came.filter((o) => o.ways) as o (o.no)}
        <div class="about ways">
          <h2 data-private>{o.headline}</h2>
          {#if o.said}<p class="muted" data-private>{o.said}</p>{/if}
          <div class="pair">
            {#each o.ways as way (way.name)}
              <div class="way">
                <h3>{way.name} <span class="muted num">{Math.round(way.ms / 1000)} s</span></h3>
                {#if way.why}<p class="bad">{way.why}</p>{/if}
                {#each way.drafts ?? [] as d, i (i)}
                  <p data-private><strong>{d.headline}</strong><br />{d.blurb}</p>
                {/each}
              </div>
            {/each}
          </div>
        </div>
      {/each}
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

  /* What each way wrote of one story, side by side. */
  .ways {
    gap: var(--gap);
  }

  .pair {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(230px, 1fr));
    gap: var(--gap);
  }

  .way {
    display: grid;
    align-content: start;
    gap: 12px;
  }

  h3 {
    font-size: var(--size-m);
    font-weight: 600;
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
