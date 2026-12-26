<script lang="ts">
  // What the app takes of the Mac on Performance: its memory over a day,
  // every start of the app beside the one before, with the runs under it, so what a run adds and what never
  // comes back is seen, and how much of the processor it used while nothing
  // ran, beside the cards of both by the day. The stretch, the run or the
  // rest the pointer is on says what it was in the line over the drawing,
  // and a press on a run opens it. The memory a run left behind is in the
  // colour of a warning, on the run and from there on. See
  // lib/mactimes.ts.
  //
  // Every place is a share of the width, so the drawing is laid out by the
  // stylesheet alone and grows with the window.
  import Empty from "./Empty.svelte";
  import Info from "./Info.svelte";
  import Measures from "./Measures.svelte";
  import Pick from "./Pick.svelte";
  import type { PerformancePage } from "../lib/api";
  import { daySays, macDays, macDrawing } from "../lib/mactimes";
  import { ofTheMac } from "../lib/performance";
  import { shows } from "../lib/shows";

  let { page, day, onpick, onopen }: { page: PerformancePage; day: string; onpick: (day: string) => void; onopen: (run: string) => void } = $props();

  const days = $derived(macDays(page.starts));
  const open = $derived(days.find((d) => d.day === day) ?? days[0]);
  const drawing = $derived(open && macDrawing(open, page.runs));
  const measures = $derived(page.measures.filter((m) => ofTheMac.includes(m.key)));
  $effect(() => {
    if (open) shows("day on Mac", open.day);
  });

  let over = $state("");
  // The stretches are many, so the drawing hears the pointer, not each.
  const saysAt = (e: Event) => (e.target as HTMLElement).closest<HTMLElement>("[data-says]")?.dataset.says ?? "";
</script>

{#if !open || !drawing}
  <Empty head="The memory was not read yet" line="It is read as Collect, Research, Write, Polish, Find sources and Dictate begin and end, and shows here after the first one." />
{:else}
  <div class="mac">
    <section class="card" aria-label="Memory over a day">
      <div class="title">
        <h2>
          Memory<Info label="What the memory is">
            What Activity Monitor calls Memory, of the app itself with the speech model it keeps, and of the page in its window. The language model runs beside the app and is not in it. It is read as a run begins and ends and between its steps, so what changes in between shows at the next of them. Each time the app is opened it starts anew. Left behind is what it held more after a run than before it for the rest of that start, five minutes at least, where no other run was beside it. A Mac asleep does not count as at rest.
          </Info>
        </h2>
        <Pick label="The day shown" fit value={open.day} options={days.map((d) => ({ value: d.day, label: d.day }))} onpick={(v) => onpick(v)} />
      </div>
      <p class="says num" aria-live="polite">{over || daySays(open)}</p>
      <!-- svelte-ignore a11y_no_static_element_interactions -->
      <div class="drawing" onpointermove={(e) => (over = saysAt(e))} onpointerleave={() => (over = "")}>
        <div class="grid" aria-hidden="true">
          {#each drawing.hours as h (h.at)}<i style:--at={h.at}></i>{/each}
        </div>
        <div class="row-of">
          <div class="levels num muted" aria-hidden="true">
            {#each drawing.levels as l (l.at)}<span style:--at={l.at}>{l.says}</span>{/each}
          </div>
          <div class="memory" role="img" aria-label="{open.day}: {daySays(open)}">
            {#each drawing.levels as l (l.at)}<i class="level" style:--at={l.at}></i>{/each}
            {#each drawing.stretches as s (s.key)}
              <div class="stretch" data-says={s.says} style:--from={s.from} style:--to={s.to}>
                <i class="page" style:--part={s.page}></i><i class="kept" style:--part={s.kept}></i><i class="app" style:--part={s.app}></i>
              </div>
            {/each}
          </div>
        </div>
        {#each drawing.lanes as l (l.name)}
          <div class="row-of lane">
            <span class="name">{l.name}</span>
            <div class="runs">
              {#each l.bars as b (b.key)}
                <button class="item bar-of" class:kept={b.kept} data-says={b.says} data-log="Run of {l.name}" aria-label={b.says} style:--from={b.from} style:--to={b.to} onclick={() => onopen(b.key)}></button>
              {/each}
            </div>
          </div>
        {/each}
        <div class="row-of lane">
          <span class="name">Processor at rest</span>
          <div class="runs">
            {#each drawing.rests as r (r.key)}<div class="rest" data-says={r.says} style:--from={r.from} style:--to={r.to}><i style:--part={r.share}></i></div>{/each}
          </div>
        </div>
        <div class="row-of">
          <div class="hours num muted" aria-hidden="true">
            {#each drawing.hours as h (h.at)}<span class:end={h.at > 0.95} style:--at={h.at}>{h.says}</span>{/each}
          </div>
        </div>
      </div>
      <div class="key muted">
        <span><i class="app"></i>The app</span><span><i class="page"></i>Its page</span>{#if drawing.stretches.some((s) => s.kept > 0)}<span><i class="kept"></i>Left behind by a run</span>{/if}
      </div>
    </section>
    <div class="cards"><Measures label="The Mac" {measures} columns={1} {onopen} /></div>
  </div>
{/if}

<style>
  .mac {
    --app: color-mix(in srgb, var(--text) 45%, var(--ink-2));
    --page: color-mix(in srgb, var(--text) 20%, var(--ink-2));
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(280px, 340px);
    gap: var(--gap);
    align-items: start;
  }

  .card {
    display: block;
    background: var(--ink-2);
    border-radius: 10px;
    padding: 14px 18px 12px;
    overflow: visible;
  }

  .title {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--gap);
  }

  h2 {
    display: flex;
    align-items: center;
    gap: 4px;
    font-size: var(--size-m);
    font-weight: 600;
  }

  .says {
    height: 20px;
    margin: 4px 0 10px;
    line-height: 20px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .drawing {
    --names: 12.5em;
    position: relative;
  }

  .row-of {
    display: grid;
    grid-template-columns: var(--names) minmax(0, 1fr);
    column-gap: var(--gap);
  }

  /* The hours stand behind everything, from the head to the foot. */
  .grid {
    position: absolute;
    inset: 0 0 20px calc(var(--names) + var(--gap));
  }

  .grid i {
    position: absolute;
    inset-block: 0;
    left: round(calc(var(--at) * 100%), 1px);
    width: var(--line-w);
    background: var(--line);
  }

  .levels,
  .memory {
    position: relative;
    height: max(180px, round(34dvh, 1px));
  }

  .levels span {
    position: absolute;
    right: 0;
    bottom: round(calc(var(--at) * 100% - 8px), 1px);
    font-size: var(--size-s);
    line-height: 16px;
  }

  .levels span:last-child {
    bottom: calc(100% - 16px);
  }

  .level {
    position: absolute;
    inset-inline: 0;
    bottom: round(calc(var(--at) * 100%), 1px);
    height: var(--line-w);
    background: var(--line);
  }

  .stretch,
  .bar-of,
  .rest {
    --least: 1px;
    position: absolute;
    left: min(round(calc(var(--from) * 100%), 1px), calc(100% - var(--least)));
    width: max(var(--least), calc(round(calc(var(--to) * 100%), 1px) - round(calc(var(--from) * 100%), 1px)));
  }

  .stretch {
    inset-block: 0;
    display: flex;
    flex-direction: column;
    justify-content: flex-end;
  }

  .stretch i {
    flex: none;
    height: round(calc(var(--part) * 100%), 1px);
  }

  .app {
    background: var(--app);
  }

  .page {
    background: var(--page);
  }

  .kept {
    background: color-mix(in srgb, var(--warn) 70%, var(--ink-2));
  }

  .stretch:hover .app {
    background: color-mix(in srgb, var(--text) 70%, var(--ink-2));
  }

  .stretch:hover .page {
    background: color-mix(in srgb, var(--text) 32%, var(--ink-2));
  }

  .stretch:hover .kept {
    background: var(--warn);
  }

  .lane {
    align-items: center;
    height: 24px;
    border-top: var(--line-w) solid var(--line);
  }

  .name {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .runs {
    position: relative;
    height: 14px;
  }

  .runs .bar-of {
    top: 0;
    --least: 3px;
    min-height: 0;
    height: 14px;
    padding: 0;
    border: none;
    border-radius: 2px;
    background: var(--app);
  }

  .runs .bar-of:hover {
    background: var(--text);
  }

  .runs .bar-of.kept {
    background: color-mix(in srgb, var(--warn) 70%, var(--ink-2));
  }

  .runs .bar-of.kept:hover {
    background: var(--warn);
  }

  /* A rest is filled as far as it used a core, so one that did rest is a
     line along its foot. */
  .rest {
    height: 14px;
    display: flex;
    align-items: flex-end;
    background: color-mix(in srgb, var(--text) 6%, transparent);
  }

  .rest i {
    width: 100%;
    height: max(1px, round(calc(var(--part) * 100%), 1px));
    background: var(--app);
  }

  .rest:hover {
    background: color-mix(in srgb, var(--text) 14%, transparent);
  }

  .rest:hover i {
    background: var(--text);
  }

  .hours {
    grid-column: 2;
    position: relative;
    height: 20px;
    font-size: var(--size-s);
    line-height: 20px;
  }

  .hours span {
    position: absolute;
    left: round(calc(var(--at) * 100%), 1px);
    translate: round(-50%, 1px);
  }

  .hours span.end {
    translate: -100%;
  }

  .key {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 16px;
    margin-top: 8px;
    font-size: var(--size-s);
    line-height: 16px;
  }

  .key span {
    display: flex;
    align-items: center;
    gap: 6px;
  }

  .key i {
    width: 12px;
    height: 10px;
    border-radius: 2px;
  }

  @container page (width < 900px) {
    .mac {
      grid-template-columns: minmax(0, 1fr);
    }
  }

  @container page (width < 620px) {
    .drawing {
      --names: 6em;
    }
  }
</style>
