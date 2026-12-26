<script lang="ts">
  // The runs on Performance, the newest first, and the one chosen beside
  // them: what its time was spent on, what stands out in it, and every step
  // of it, see Timeline.svelte. The run is read when it is chosen, and
  // again with the page while it runs. See lib/performance.ts.
  import { untrack } from "svelte";
  import Info from "./Info.svelte";
  import Timeline from "./Timeline.svelte";
  import { api, errorText, type PerformancePage, type TimedRun } from "../lib/api";
  import { at, endings, named, outLine, runOf, seconds, shownRuns, spent } from "../lib/performance";
  import { shows } from "../lib/shows";
  import { sinceItsTurn } from "../lib/timeline";

  let { page, typed, run, onpick }: { page: PerformancePage; typed: string; run: string; onpick: (key: string) => void } = $props();

  const listed = $derived(shownRuns(page, typed));
  // A run opened from a card stays open while the search leaves it out.
  const open = $derived(page.runs.find((r) => r.key === run) ?? listed[0]);
  const marked = $derived(new Set(page.out.map((o) => o.run)));
  const found = $derived(open ? page.out.filter((o) => o.run === open.key) : []);

  // The steps of the run open, with whose they are, so those of the run
  // before never stand under the name of this one. A ticket on every read,
  // so an answer older than the newest is dropped.
  let steps = $state.raw<{ of: string; run: TimedRun } | null>(null);
  let problem = $state("");
  let reads = 0;
  // What of it changes while it runs, so a page read again leaves a run
  // that is over alone.
  const stands = $derived(open ? `${open.key} ${open.end} ${open.ms}` : "");
  $effect(() => {
    void stands;
    const run = untrack(() => open);
    if (!run) return;
    const { key, began } = run;
    const ticket = ++reads;
    problem = "";
    api
      .timedRun(key, began)
      .then((r) => ticket === reads && (steps = { of: key, run: r }))
      .catch((e) => ticket === reads && (problem = errorText(e)));
  });
  $effect(() => {
    if (open) shows("timed run", `${open.name} ${open.key}`);
  });
</script>

<div class="two">
  <div class="card runs" role="group" aria-label="Runs">
    {#each listed as r (r.key)}
      {@const of = runOf(r, page.stories)}
      <button class="item run" class:on={r.key === open?.key} aria-pressed={r.key === open?.key} data-log="Run of {r.name}" onclick={() => onpick(r.key)}>
        <span class="first">
          {#if r.end === "failed" || r.end === "cut"}<span class="dot err"></span>{:else if marked.has(r.key)}<span class="dot warn"></span>{/if}
          <span class="what">{named(r.name)}</span><span class="num">{r.end === "running" ? endings.running : seconds(r.ms)}</span>
        </span>
        <span class="second muted num">{at(r.began)}{#if of}, <span data-private={r.story ? true : undefined}>{of}</span>{/if}</span>
      </button>
    {:else}
      <p class="none muted">No run says that.</p>
    {/each}
  </div>
  {#if open}
    {@const of = runOf(open, page.stories)}
    {@const whole = Math.max(1, open.ms)}
    <div class="card one">
      <div class="title">
        <h2 class:story={!!open.story && !!of} data-private={open.story ? true : undefined}>{open.story && of ? of : `${named(open.name)}, ${at(open.began)}`}</h2>
        <Info label="What a run shows">
          Each row is a step, in the order they began, and each bar one time it ran. Steps beside each other ran at once, so together they may take longer than the run. Language model is the time it read or wrote for this run, and Waiting the time something waited while it did neither. Its time counts from when its turn came, since a story behind others in line is not worked on yet. Steps too short to be seen are left out.
        </Info>
      </div>
      <p class="muted num">
        {open.story && of ? `${named(open.name)}, ${at(open.began)}, ` : ""}{seconds(open.ms)}{#if open.behind >= 50}, after {seconds(open.behind)} in line{/if}{#if !open.story && of}, {of}{/if}{#if endings[open.end]}, {endings[open.end].toLowerCase()}{/if}
      </p>
      <div class="spent" role="group" aria-label="What its time was spent on">
        {#each spent(open) as s (s.key)}
          <div class="part {s.key}" style:--part={s.ms / whole}><span class="block"></span><span class="words"><b>{s.label}</b> <span class="num muted">{seconds(s.ms)}</span></span></div>
        {/each}
      </div>
      {#each found as o (`${o.kind} ${o.name} ${o.source}`)}
        {@const l = outLine(o, page)}
        <p class="found"><span class="dot {o.kind === 'failed' || o.kind === 'cut' ? 'err' : 'warn'}"></span><span>{l.what}{#if l.amount}, <span class="num">{l.amount}</span>{/if}</span></p>
      {/each}
      {#if problem}
        <p class="bad" role="alert">{problem}</p>
      {:else if steps?.of === open.key}
        <Timeline {...sinceItsTurn(steps.run.steps, whole + open.behind)} sources={steps.run.sources} />
      {/if}
    </div>
  {/if}
</div>

<style>
  .two {
    flex: 1;
    min-height: 0;
    display: grid;
    grid-template-columns: minmax(230px, 300px) minmax(0, 1fr);
    gap: var(--gap);
  }

  .card {
    min-height: 0;
    background: var(--ink-2);
    border-radius: 10px;
    overflow: auto;
  }

  .card .run {
    flex: none;
    display: flex;
    flex-direction: column;
    justify-content: center;
    align-items: stretch;
    gap: 2px;
    height: 54px;
    min-height: 54px;
    padding: 0 14px;
    border: none;
    border-top: var(--line-w) solid var(--line);
    border-radius: 0;
    background: transparent;
    text-align: left;
    font-weight: 400;
    line-height: 18px;
  }

  .card .run:first-child {
    border-top: none;
  }

  .card .run.on,
  .card .run:hover {
    border-color: var(--line);
    background: var(--ink-3);
  }

  .first {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  .what {
    flex: 1;
    font-weight: 600;
  }

  .second {
    font-size: var(--size-s);
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .none {
    padding: 14px;
  }

  .one {
    display: block;
    padding: 16px 18px;
  }

  .title {
    display: flex;
    align-items: flex-start;
    gap: var(--gap);
  }

  h2 {
    flex: 1;
    min-width: 0;
    font-size: var(--size-l);
    line-height: 22px;
    font-weight: 600;
  }

  h2.story {
    font-family: var(--serif);
    font-weight: 700;
  }

  /* What the time was spent on, one stretch cut in up to three, each as
     wide as its share and its words under it. A part too short for its
     words lets them take the room they need. */
  .spent {
    display: flex;
    gap: 2px;
    margin: 14px 0 12px;
  }

  .part {
    flex: var(--part) 1 0;
    min-width: max-content;
  }

  .block {
    display: block;
    height: 14px;
    border-radius: 3px;
    background: var(--text);
  }

  .waited .block {
    background: transparent;
    box-shadow: inset 0 0 0 1px var(--faint);
  }

  .rest .block {
    background: color-mix(in srgb, var(--text) 24%, transparent);
  }

  .part .words {
    display: block;
    margin-top: 4px;
    padding-right: 12px;
    font-size: var(--size-s);
    line-height: 16px;
  }

  .part b {
    font-weight: 600;
  }

  .found {
    display: flex;
    align-items: baseline;
    gap: 8px;
    margin-bottom: 10px;
  }

  .bad {
    color: var(--err);
  }

  /* Too narrow for both beside each other, the run stands under the list. */
  @container page (width < 720px) {
    .two {
      flex: none;
      grid-template-columns: minmax(0, 1fr);
    }

    .runs {
      max-height: 40dvh;
    }
  }
</style>
