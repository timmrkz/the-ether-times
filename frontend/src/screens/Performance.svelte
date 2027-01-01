<script lang="ts">
  // Performance, how the app is doing, inside the app, as the user asked
  // on 25 December 2026: "just using the app tells me at a glance when I
  // want to how it's doing and which parts are problematic". Drawn from the
  // mockup whose overview the user picked the same day, over what
  // cmd/ethertimes-app/performance.go reads back from the timings.
  //
  // Overview is a tile for what the user waits for and two for Memory, each saying
  // why it was slow, and a source that needs the user first, only while one does,
  // see Overview.svelte: the list of what stands out it began with was sorted by
  // nothing they could see and named what the app had got over long ago, as they
  // said on 29 December 2026. Memory is what came of their presses on the page Memory, moved here from
  // there the same day. Briefs counts how good the briefs that went out are,
  // see BriefCounts.svelte. Runs is a bar for each run of one kind of work, in words
  // and against what is usual, see TimedRuns.svelte, Language model what it is
  // busy with, Memory model what the memory of words takes beside it, as the user
  // asked on 1 January 2027, see MemoryModelTimes.svelte, Mac what the app takes of the Mac, start by start, see
  // MacTimes.svelte, and Builds which build made a part faster or slower, see
  // BuildTimes.svelte. What the app does is changed from here in one way alone, a
  // source that is lost can be paused.
  import { onMount, untrack } from "svelte";
  import BriefCounts from "../components/BriefCounts.svelte";
  import BuildTimes from "../components/BuildTimes.svelte";
  import Empty from "../components/Empty.svelte";
  import Failed from "../components/Failed.svelte";
  import Learnt from "../components/Learnt.svelte";
  import MacTimes from "../components/MacTimes.svelte";
  import MemoryModelTimes from "../components/MemoryModelTimes.svelte";
  import ModelTimes from "../components/ModelTimes.svelte";
  import Overview from "../components/Overview.svelte";
  import Pick from "../components/Pick.svelte";
  import SearchField from "../components/SearchField.svelte";
  import Tabs from "../components/Tabs.svelte";
  import TimedRuns from "../components/TimedRuns.svelte";
  import { onTimed } from "../lib/api";
  import { keepScroll } from "../lib/keepscroll.svelte";
  import { pageKey } from "../lib/pagekey";
  import { periods, tabs } from "../lib/performance";
  import { performancePage } from "../lib/performance.svelte";
  import { shows } from "../lib/shows";

  let here = $state<HTMLElement>();
  let search = $state<HTMLInputElement>();
  let typed = $state("");

  const tab = $derived(performancePage.tab);
  const page = $derived(performancePage.times.page);
  const counted = $derived(performancePage.briefs.page);
  const learnt = $derived(performancePage.learnt);
  keepScroll(
    () => typed,
    () => here?.querySelector<HTMLElement>(".body"),
    () => tab,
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
  // What came of the presses is of every brief there is, and changes on the page
  // Memory alone, or as the app learns, so it is read as a tab with it opens.
  $effect(() => {
    if (tab === "overview" || tab === "memory") void untrack(() => learnt.load());
  });
  onMount(() => onTimed(() => void performancePage.times.load()));
  $effect(() => shows("performance tab", tab));

  // What the field finds, on the tab with a list to look through.
  const finds: Partial<Record<typeof tab, string>> = { briefs: "Find a story" };

  function show(t: typeof tab) {
    performancePage.tab = t;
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
        {const what = $derived(finds[tab])}
        <span class="field"><SearchField framed bind:value={typed} bind:field={search} aria-label={what} placeholder={what} autocomplete="off" /></span>
      {/if}
      {#if tab !== "memory"}<span class="period"><Pick label="The days shown" fit value={performancePage.days} options={periods} onpick={(v) => (performancePage.days = v)} /></span>{/if}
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
  {:else if tab === "memory"}
    {#if learnt.page}
      <div class="body"><Learnt learnt={learnt.page} /></div>
    {:else if learnt.problem}
      <Failed head="Could not read what came of your presses" why={learnt.problem} again={() => learnt.load()} report="Memory on Performance could not be read" />
    {/if}
  {:else if !page && performancePage.times.problem}
    <Failed head="Could not read the times" why={performancePage.times.problem} again={() => performancePage.times.load()} report="The times on Performance could not be read" />
  {:else if page && page.runs.length === 0}
    <Empty head="Nothing was timed yet" line="Collect, Research, Write and Find are timed as they run, and show here after the first one." />
  {:else if page}
    <div class={["body", { whole: tab === "runs" }]}>
      {#if tab === "overview"}
        <Overview {page} learnt={learnt.page} unread={learnt.problem} onopen={openRun} onmemory={() => show("memory")} onchanged={() => performancePage.times.load()} />
      {:else if tab === "runs"}
        <TimedRuns {page} days={performancePage.days} run={performancePage.run} kind={performancePage.kind} onpick={(kind, run) => ((performancePage.kind = kind), (performancePage.run = run))} />
      {:else if tab === "model"}
        <ModelTimes {page} onopen={openRun} />
      {:else if tab === "memorymodel"}
        <MemoryModelTimes {page} onopen={openRun} />
      {:else if tab === "mac"}
        <MacTimes {page} day={performancePage.day} onpick={(day) => (performancePage.day = day)} onopen={openRun} />
      {:else if tab === "builds"}
        <BuildTimes builds={page.builds} part={performancePage.part} onpick={(part) => (performancePage.part = part)} onopen={openRun} />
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

  /* The list of kinds and the run scroll by themselves. */
  .body.whole {
    overflow: hidden;
  }

  @container page (width < 720px) {
    .body.whole {
      overflow: auto;
    }
  }
</style>
