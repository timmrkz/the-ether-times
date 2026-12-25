<script lang="ts">
  // One run drawn step by step: a row for each kind of step, its name and
  // how long it took, and its bars where the run was as they ran. Work is
  // filled and waiting is an outline, so what a run waited for is seen
  // before a word is read. The bar the pointer is on says what it was over
  // the drawing, and a press on one keeps it there. Steps that ran beside
  // each other stand in lanes, hairs where there are many, as the sources
  // of a Collect. See lib/timeline.ts.
  //
  // Every place is a share of the width, so the drawing is laid out by the
  // stylesheet alone and grows with the window.
  import type { TimedStep } from "../lib/api";
  import { seconds } from "../lib/performance";
  import { ticks, tickSaid, timeline } from "../lib/timeline";

  let { steps, ms, sources }: { steps: TimedStep[]; ms: number; sources: Record<string, string> } = $props();

  const rows = $derived(timeline(steps, ms, sources));
  const marks = $derived(ticks(ms));

  let over = $state("");
  let kept = $state("");
  const says = $derived.by(() => {
    const id = over || kept;
    for (const r of rows) for (const b of r.bars) if (b.id === id) return b.says;
    return "";
  });
  // The bars are many, so the drawing hears the pointer, not each of them.
  const barAt = (e: Event) => (e.target as HTMLElement).closest<HTMLElement>("[data-bar]")?.dataset.bar ?? "";
</script>

<div class="key muted">
  <span><i class="work"></i>Working</span><span><i class="wait"></i>Waiting</span>
  <span class="says num" aria-live="polite">{says}</span>
</div>
<!-- svelte-ignore a11y_no_noninteractive_element_interactions, a11y_click_events_have_key_events -->
<div class="drawing" role="img" aria-label="The run, step by step" onpointermove={(e) => (over = barAt(e))} onpointerleave={() => (over = "")} onclick={(e) => (kept = barAt(e))}>
  <div class="marks">
    {#each marks as m (m)}<span class="tick num muted" style:--at={m / ms}>{tickSaid(m)}</span>{/each}
  </div>
  {#each rows as r (r.key)}
    <div class="row-of" class:head={rows.some((x) => x.depth > r.depth && x.key.startsWith(`${r.bars[0]?.id} `))}>
      <span class="name" style:--depth={r.depth}>{r.label}</span>
      <span class="took num muted">{seconds(r.ms)}</span>
      <div class="lanes" class:few={r.lanes > 1 && r.lanes <= 6} class:hairs={r.lanes > 6} style:--lanes={r.lanes}>
        {#each r.bars as b (b.id)}
          <div class="bar-of" class:failed={b.failed} class:kept={kept === b.id} data-bar={b.id}>
            {#each b.parts as p, i (i)}<i class={p.wait ? "wait" : "work"} style:--from={p.from} style:--to={p.to} style:--lane={b.lane}></i>{/each}
          </div>
        {/each}
      </div>
    </div>
  {/each}
</div>

<style>
  .key {
    display: flex;
    align-items: center;
    gap: 16px;
    height: 20px;
    font-size: var(--size-s);
  }

  .key > span:not(.says) {
    display: flex;
    align-items: center;
    gap: 6px;
  }

  .key i {
    width: 12px;
    height: 10px;
  }

  .says {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    text-align: right;
    color: var(--text);
  }

  .drawing {
    --names: minmax(8em, 15em);
    --tooks: 5.5em;
    margin-top: 10px;
  }

  .marks,
  .row-of {
    display: grid;
    grid-template-columns: var(--names) var(--tooks) minmax(0, 1fr);
    column-gap: var(--gap);
  }

  /* The moments of the run, along the head, where they are still seen when
     a long run is scrolled. */
  .marks {
    position: sticky;
    top: 0;
    z-index: 1;
    height: 20px;
    background: var(--ink-2);
    line-height: 16px;
  }

  .tick {
    grid-column: 3;
    grid-row: 1;
    margin-left: round(calc(var(--at) * 100%), 1px);
    width: 0;
    font-size: var(--size-s);
    white-space: nowrap;
  }

  .row-of {
    align-items: center;
    padding: 4px 0;
    border-top: var(--line-w) solid var(--line);
    line-height: 16px;
  }

  .name {
    padding-left: calc(var(--depth) * 14px);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .head .name {
    font-weight: 600;
  }

  .took {
    text-align: right;
    font-size: var(--size-s);
  }

  /* A lane is as high as its row can spare: one alone is a bar, a few are
     thinner, and many are hairs with nothing to spare between them. */
  .lanes {
    --lane-h: 14px;
    --lane-gap: 2px;
    position: relative;
    height: calc(var(--lanes) * (var(--lane-h) + var(--lane-gap)));
  }

  .lanes.few {
    --lane-h: 8px;
  }

  .lanes.hairs {
    --lane-h: 2px;
    --lane-gap: 1px;
  }

  .bar-of > i {
    position: absolute;
    top: calc(var(--lane) * (var(--lane-h) + var(--lane-gap)) + 1px);
    height: var(--lane-h);
    left: round(calc(var(--from) * 100%), 1px);
    width: max(1px, round(calc((var(--to) - var(--from)) * 100%), 1px));
  }

  i.work {
    background: var(--text);
    border-radius: 2px;
  }

  i.wait {
    box-shadow: inset 0 0 0 1px var(--faint);
    background: transparent;
    border-radius: 2px;
  }

  /* An outline of two pixels is no outline, so a hair that waits is faint. */
  .hairs i.wait {
    box-shadow: none;
    background: color-mix(in srgb, var(--text) 24%, transparent);
  }

  .hairs i {
    border-radius: 0;
  }

  .head .work {
    background: color-mix(in srgb, var(--text) 45%, transparent);
  }

  .failed > i.work {
    background: var(--err);
  }

  .bar-of:hover > i.work,
  .bar-of.kept > i.work {
    background: var(--warn);
  }

  .bar-of:hover > i.wait,
  .bar-of.kept > i.wait {
    box-shadow: inset 0 0 0 1px var(--warn);
  }
</style>
