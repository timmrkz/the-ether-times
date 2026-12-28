<script lang="ts">
  // Performance, how the app is doing, inside the app, as the user asked
  // on 25 December 2026: "just using the app tells me at a glance when I
  // want to how it's doing and which parts are problematic". Drawn from the
  // mockup whose overview the user picked the same day, over what
  // cmd/ethertimes-app/performance.go reads back from the timings.
  //
  // Overview opens on what stands out, each line a way to the run or the
  // step it was in, over a card for each part of the app against its own
  // usual. Briefs counts how good the briefs that went out are, see
  // BriefCounts.svelte. Runs is every run with what each second went into, Steps every
  // step by name in the app's one table, the sources and the asks a click
  // further, Model what the language model is busy with, Mac what the app
  // takes of the Mac, start by start, see MacTimes.svelte, and Builds which
  // build made a part faster or slower, see BuildTimes.svelte. Nothing here
  // changes anything, and nothing of it is said anywhere else in the app.
  import { onMount, untrack } from "svelte";
  import BriefCounts from "../components/BriefCounts.svelte";
  import BuildTimes from "../components/BuildTimes.svelte";
  import Empty from "../components/Empty.svelte";
  import Failed from "../components/Failed.svelte";
  import Icon from "../components/Icon.svelte";
  import MacTimes from "../components/MacTimes.svelte";
  import Measures from "../components/Measures.svelte";
  import ModelTimes from "../components/ModelTimes.svelte";
  import OutOfTheUsual from "../components/OutOfTheUsual.svelte";
  import Pick from "../components/Pick.svelte";
  import SearchField from "../components/SearchField.svelte";
  import Table from "../components/Table.svelte";
  import Tabs from "../components/Tabs.svelte";
  import TimedRuns from "../components/TimedRuns.svelte";
  import { onTimed, type StepSum } from "../lib/api";
  import { keepScroll } from "../lib/keepscroll.svelte";
  import { pageKey } from "../lib/pagekey";
  import { inSeconds, named, periods, stepColumns, stepNamed, stepRows, tabs } from "../lib/performance";
  import { performancePage } from "../lib/performance.svelte";
  import { shows } from "../lib/shows";
  import { Sorting } from "../lib/sorting.svelte";

  let here = $state<HTMLElement>();
  let search = $state<HTMLInputElement>();
  let typed = $state("");

  const tab = $derived(performancePage.tab);
  const page = $derived(performancePage.times.page);
  const counted = $derived(performancePage.briefs.page);
  keepScroll(
    () => typed,
    () => here?.querySelector<HTMLElement>(".body"),
    () => tab + performancePage.step,
  );

  // Read as the page opens, as the days change, and as any run that is
  // timed begins or ends. The briefs are read whole for theirs, so only as
  // their tab opens and as the days change.
  $effect(() => {
    void performancePage.days;
    void untrack(() => performancePage.times.load());
  });
  $effect(() => {
    void performancePage.days;
    if (tab === "briefs") void untrack(() => performancePage.briefs.load());
  });
  onMount(() => onTimed(() => void performancePage.times.load()));
  $effect(() => shows("performance tab", tab));
  $effect(() => shows("timed step", performancePage.step || "every step"));

  const sorting = new Sorting("performance", { key: "all", down: true });
  const columns = $derived(stepColumns(page?.sources ?? {}));
  const steps = $derived(page ? stepRows(page, performancePage.step, typed) : []);
  const keyOf = (s: StepSum) => `${s.name} ${s.source}`;

  // What the field finds, on the tabs with a list to look through.
  const finds: Partial<Record<typeof tab, string>> = { briefs: "Find a story", runs: "Find a run", steps: "Find a step" };

  function show(t: typeof tab) {
    performancePage.tab = t;
    performancePage.step = "";
    typed = "";
  }
  function openRun(run: string) {
    typed = "";
    performancePage.open({ tab: "runs", run });
  }
</script>

<svelte:window onkeydown={(e) => (typed = pageKey(e, { here, field: search, typed }))} />

<section class="page listing" aria-label="Performance" bind:this={here}>
  <div class="bar">
    <span class="tabs"><Tabs tabs={tabs.map(([value, label]) => ({ value, label }))} value={tab} onpick={show} /></span>
    <span class="tools">
      {#if finds[tab]}
        {@const what = finds[tab]}
        <span class="field"><SearchField framed bind:value={typed} bind:field={search} aria-label={what} placeholder={what} autocomplete="off" /></span>
      {/if}
      <span class="period"><Pick label="The days shown" fit value={performancePage.days} options={periods} onpick={(v) => (performancePage.days = v)} /></span>
    </span>
  </div>

  {#if tab === "briefs"}
    {#if !counted && performancePage.briefs.problem}
      <Failed head="Could not read the briefs" why={performancePage.briefs.problem} again={() => performancePage.briefs.load()} report="The briefs on Performance could not be read" />
    {:else if counted && counted.briefs.length === 0}
      <Empty head="No brief went out in these days" line="Every brief you publish is counted here: its areas, its mix, its sources, what you changed and what the fact check put right." />
    {:else if counted}
      <div class="body"><BriefCounts {counted} picked={performancePage.brief} bind:typed onpick={(id) => (performancePage.brief = id)} /></div>
    {/if}
  {:else if !page && performancePage.times.problem}
    <Failed head="Could not read the times" why={performancePage.times.problem} again={() => performancePage.times.load()} report="The times on Performance could not be read" />
  {:else if page && page.runs.length === 0}
    <Empty head="Nothing was timed yet" line="Collect, Research, Write and Find sources are timed as they run, and show here after the first one." />
  {:else if page}
    <div class="body" class:whole={tab === "runs"}>
      {#if tab === "overview"}
        <OutOfTheUsual {page} onopen={(to) => ((typed = ""), performancePage.open(to))} />
        <Measures label="How each part does" measures={page.measures.filter((m) => m.key !== "load")} onopen={openRun} />
      {:else if tab === "runs"}
        <TimedRuns {page} {typed} run={performancePage.run} onpick={(key) => (performancePage.run = key)} />
      {:else if tab === "model"}
        <ModelTimes {page} onopen={openRun} />
      {:else if tab === "mac"}
        <MacTimes {page} day={performancePage.day} onpick={(day) => (performancePage.day = day)} onopen={openRun} />
      {:else if tab === "builds"}
        <BuildTimes builds={page.builds} part={performancePage.part} onpick={(part) => (performancePage.part = part)} onopen={openRun} />
      {:else}
        {#if performancePage.step}
          <div class="back">
            <button onclick={() => (performancePage.step = "")}><Icon name="back-list" size={14} />Steps</button>
            <h2>{named(performancePage.step)}</h2>
          </div>
        {/if}
        <Table {columns} rows={steps} {keyOf} {sorting} left={() => undefined} says="Usually is the time in the middle, and 1 in 10 over what one in ten took longer than. Altogether counts every time, also what ran at once. An ask failed when its answer did not fit too.">
          {#snippet room()}{/snippet}
          {#snippet acts()}{/snippet}
          {#snippet cells(s)}
            <td class="name">
              {#if s.parts.length > 0}
                <button class="link parts" data-log="Parts of {s.name}" onclick={() => ((typed = ""), (performancePage.step = s.name))}>{stepNamed(s, page.sources)}<Icon name="chevron" size={14} /></button>
              {:else}<span class="line">{stepNamed(s, page.sources)}</span>{/if}
            </td>
            <td class="n num">{s.times.toLocaleString("en-US")}</td>
            {#each [s.usual, s.high, s.most] as ms, i (i)}<td class="n num">{inSeconds(ms)}</td>{/each}
            <td class="n num">{inSeconds(s.all, 0)}</td>
            <td class="n num" class:muted={!s.failed} class:failed={s.failed > 0}>{s.failed || "—"}</td>
          {/snippet}
        </Table>
      {/if}
    </div>
  {/if}
</section>

<style>
  .page {
    container: page / inline-size;
  }

  .period {
    margin-left: auto;
  }

  .body {
    gap: var(--gap);
    padding-top: var(--under-head);
  }

  /* The list of runs and the run scroll by themselves. */
  .body.whole {
    overflow: hidden;
  }

  @container page (width < 720px) {
    .body.whole {
      overflow: auto;
    }
  }

  .back {
    display: flex;
    align-items: center;
    gap: var(--gap);
  }

  .back button {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    padding-left: 6px;
  }

  h2 {
    font-size: var(--size-l);
    font-weight: 600;
  }

  .parts {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    color: var(--text);
    font-weight: 500;
  }

  .failed {
    color: var(--err);
  }
</style>
