<script lang="ts">
  // The first tab of Performance, eight tiles that say how the app is doing, as the user
  // asked on 29 December 2026: how much of what Memory links by itself is right and how
  // far its lessons are, and what they wait for, with why where it was slow. A source no
  // Collect could read for days stands before them, with what can be done about it, and
  // takes the place of the batch of Find sources. It is there only while that is so.
  import LostSource from "./LostSource.svelte";
  import Measures from "./Measures.svelte";
  import Info from "./Info.svelte";
  import Stat from "./Stat.svelte";
  import type { LostSource as Lost, MeasurePoint, MemoryLearnt, PerformancePage } from "../lib/api";
  import { lessonsTile, rightTile } from "../lib/learnt";
  import { onOverview } from "../lib/performance";
  import { whySaid } from "../lib/timedruns";

  // unread is why what came of the presses could not be read.
  let { page, learnt, unread, onopen, onmemory, onchanged }: { page: PerformancePage; learnt: MemoryLearnt[] | null; unread: string; onopen: (run: string) => void; onmemory: () => void; onchanged: () => void } = $props();

  // One the user paused stays until the page is left, so the hand that paused it can
  // take that back.
  let paused = $state<Lost>();
  const lost = $derived(paused ?? page.lost[0]);
  const measures = $derived(onOverview.filter((key) => !lost || key !== "batch").flatMap((key) => page.measures.filter((m) => m.key === key)));

  const runs = $derived(new Map(page.runs.map((r) => [r.key, r])));
  // A day has many runs, and its bar is of the one in the middle.
  const why = (p: MeasurePoint): string => {
    const run = p.build === undefined ? undefined : runs.get(p.run);
    return run ? whySaid(run.why, run.behind) : "";
  };

  const right = $derived(learnt ? rightTile(learnt) : undefined);
  const lessons = $derived(learnt ? lessonsTile(learnt) : undefined);
  let over = $state(-1);
</script>

<Measures label="How the app is doing" {measures} {onopen} {why}>
  {#snippet first()}
    {#if lost}
      <LostSource {lost} {page} more={paused ? 0 : page.lost.length - 1} paused={!!paused} onpaused={(is) => ((paused = is ? lost : undefined), onchanged())} />
    {/if}
    <Stat label="Memory, right by itself" value={right?.value ?? ""} sub={unread && !right ? unread : (right?.sub ?? "")} warn={!!unread && !right} bars={right?.bars} on={(right?.bars.length ?? 0) - 1} {over} onover={(i) => (over = i)} onpick={onmemory} says="Open Memory" tall>
      {#snippet info()}<Info label="Memory, right by itself">Of the answers, storylines, posts and sentences you judged on the page Memory, how many the app had right before you said so, over every brief, and a bar for each of the last eight in percent. It asks you what it doubts most, so of everything it links more are right.</Info>{/snippet}
    </Stat>
    <Stat label="Memory, lessons in use" value={lessons?.value ?? ""} sub="">
      {#snippet info()}<Info label="Memory, lessons in use">What the app learns from you and from its own work, by tab of the page Memory. It takes so many lessons until the app tries them, and uses them once they did better on briefs they never saw.</Info>{/snippet}
      {#snippet foot()}
        <button class="item lessons" aria-label="Open Memory" onclick={onmemory}>
          {#each lessons?.rows ?? [] as r (r.label)}
            <span>{r.label}</span><i style:--share={r.share}></i><span class="num muted">{r.says}</span>
          {/each}
        </button>
      {/snippet}
    </Stat>
  {/snippet}
</Measures>

<style>
  .lessons {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    align-content: space-between;
    align-items: center;
    column-gap: 10px;
    width: 100%;
    height: 98px;
    padding: 4px 0 0;
    border: none;
    border-radius: 0;
    background: transparent;
    text-align: left;
    font-size: var(--size-s);
    font-weight: 400;
    line-height: 16px;
  }

  .lessons:hover {
    background: transparent;
  }

  .lessons i {
    height: 4px;
    border-radius: 2px;
    background: linear-gradient(var(--text) 0 0) 0 0 / calc(var(--share) * 100%) 100% no-repeat color-mix(in srgb, var(--text) 24%, transparent);
  }

  .lessons .num {
    text-align: right;
  }
</style>
